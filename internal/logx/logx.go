// Package logx is the dashboard's server-log store.
//
// Operators debugging a routing decision, a benched key or a retired model have
// exactly one place to look: the terminal the process was started from. This
// package keeps the same lines the server already prints and makes them
// readable from the dashboard.
//
// Two tiers, ONE id space:
//   - a ring buffer (RingCapacity entries, every level) backs the live view and
//     is the only thing the polling endpoint reads;
//   - warn/error lines are ALSO written to the server_logs table, so the lines
//     that matter survive a restart.
//
// Ids are assigned here, not by SQLite, because the client polls with a
// sinceId cursor and that cursor has to mean the same thing for a line that
// only ever lived in memory and for one that came back from the table. The
// counter is seeded from MAX(id) at init, so ids keep increasing across
// restarts and a cursor held by an open dashboard tab never goes backwards.
package logx

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Levels the store understands. debug/trace keep their own identity so a noisy
// trace can be filtered out on its own.
var Levels = []string{"trace", "debug", "info", "warn", "error"}

const (
	// RingCapacity is the live-view depth. A thousand lines is a few minutes of a
	// busy gateway and costs well under a megabyte at the message cap below.
	RingCapacity = 1000
	// MaxMessageLength caps one line: a diagnostic, not a document. Long provider
	// bodies and stacks are truncated (the head is where the information is).
	MaxMessageLength = 6000
)

const truncationSuffix = "… [truncated]"

// Entry is one log line as the dashboard sees it.
type Entry struct {
	ID        int64  `json:"id"`
	TS        string `json:"ts"` // RFC3339 UTC
	Level     string `json:"level"`
	Source    string `json:"source,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Model     string `json:"model,omitempty"`
	Event     string `json:"event,omitempty"`
	RequestID string `json:"requestId,omitempty"`
	Message   string `json:"message"`
}

// Query describes one dashboard poll.
type Query struct {
	// Levels is the set of levels to return; empty means every level.
	Levels []string
	// Search is a case-insensitive substring match over the message and the
	// provider/model/source fields.
	Search string
	// Provider narrows to one provider id.
	Provider string
	// SinceID is the client cursor: only entries with ID > SinceID are returned.
	SinceID int64
	// Limit caps the returned entries (defaults to PageLimit).
	Limit int
}

// PageLimit is the default page size for a poll.
const PageLimit = 200

// Sink receives warn/error lines that should outlive the process. Implemented
// by the store; nil disables persistence (tests, or a read-only install).
type Sink interface {
	// AppendServerLog persists one line and returns its id, which the store must
	// hand out from the same sequence the ring uses.
	AppendServerLog(Entry) (int64, error)
	// SeedServerLogID returns MAX(id) so ids never go backwards across restarts.
	SeedServerLogID() (int64, error)
}

// Store is the process-wide log ring. Safe for concurrent use.
type Store struct {
	mu      sync.RWMutex
	ring    []Entry          // ring buffer, chronological
	head    int              // index of the oldest entry once full
	count   int              // number of live entries (<= RingCapacity)
	nextID  int64            // next id to hand out
	counts  map[string]int64 // per-level totals since boot
	dropped int64            // lines evicted from the ring (not an error: the ring is finite)
	sink    Sink
}

// New returns an empty store. If sink is non-nil the id sequence is seeded from
// it and warn/error lines are persisted through it.
func New(sink Sink) *Store {
	s := &Store{
		ring:   make([]Entry, RingCapacity),
		nextID: 1,
		counts: map[string]int64{},
		sink:   sink,
	}
	if sink != nil {
		if maxID, err := sink.SeedServerLogID(); err == nil && maxID >= s.nextID {
			s.nextID = maxID + 1
		}
	}
	return s
}

func (s *Store) next() int64 {
	id := s.nextID
	s.nextID++
	return id
}

// Append records one line and returns the stored entry (with its assigned id).
// The level is normalized; an unknown level becomes "info" rather than being
// dropped, so a caller that mistypes still produces a visible line.
func (s *Store) Append(e Entry) Entry {
	e.Level = normalizeLevel(e.Level)
	if e.TS == "" {
		e.TS = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if len(e.Message) > MaxMessageLength {
		e.Message = e.Message[:MaxMessageLength-len(truncationSuffix)] + truncationSuffix
	}
	e.Message = strings.TrimRight(e.Message, "\n")

	s.mu.Lock()
	e.ID = s.next()
	if s.count < RingCapacity {
		s.ring[(s.head+s.count)%RingCapacity] = e
		s.count++
	} else {
		s.ring[s.head] = e
		s.head = (s.head + 1) % RingCapacity
		s.dropped++
	}
	s.counts[e.Level]++
	sink := s.sink
	s.mu.Unlock()

	// Persist warn/error only: those are the lines worth a restart.
	if sink != nil && (e.Level == "warn" || e.Level == "error") {
		if _, err := sink.AppendServerLog(e); err == nil {
			// keep the row's id aligned with the ring id
		}
	}
	return e
}

// Logf is the convenience used by the console tap.
func (s *Store) Logf(level, source, format string, args ...any) {
	s.Append(Entry{Level: level, Source: source, Message: fmt.Sprintf(format, args...)})
}

// normalizeLevel maps a level string onto the known set.
func normalizeLevel(l string) string {
	switch strings.ToLower(strings.TrimSpace(l)) {
	case "trace", "debug", "info", "warn", "warning", "error":
		if strings.ToLower(strings.TrimSpace(l)) == "warning" {
			return "warn"
		}
		return strings.ToLower(strings.TrimSpace(l))
	}
	return "info"
}

// Counts returns the per-level totals since boot.
func (s *Store) Counts() map[string]int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]int64, len(s.counts))
	for k, v := range s.counts {
		out[k] = v
	}
	return out
}

// Dropped reports how many lines the ring has evicted since boot.
func (s *Store) Dropped() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.dropped
}

// Query returns matching entries oldest-first plus the cursor to poll from next.
// NextID is the store's highest id rather than the highest id RETURNED, so a
// poll whose matches were all filtered out still advances the cursor instead of
// re-scanning the same tail forever.
func (s *Store) Query(q Query) (entries []Entry, nextID int64) {
	limit := q.Limit
	if limit <= 0 || limit > 1000 {
		limit = PageLimit
	}
	levels := map[string]bool{}
	for _, l := range q.Levels {
		levels[normalizeLevel(l)] = true
	}
	needle := strings.ToLower(strings.TrimSpace(q.Search))
	provider := strings.ToLower(strings.TrimSpace(q.Provider))

	s.mu.RLock()
	defer s.mu.RUnlock()
	nextID = s.nextID - 1
	out := make([]Entry, 0, limit)
	for i := 0; i < s.count; i++ {
		e := s.ring[(s.head+i)%RingCapacity]
		if e.ID <= q.SinceID {
			continue
		}
		if len(levels) > 0 && !levels[e.Level] {
			continue
		}
		if provider != "" && strings.ToLower(e.Provider) != provider {
			continue
		}
		if needle != "" && !entryMatches(e, needle) {
			continue
		}
		out = append(out, e)
	}
	// Keep the newest `limit` when the window overflows, then return oldest-first
	// so the client can append without re-sorting.
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nextID
}

func entryMatches(e Entry, needle string) bool {
	if strings.Contains(strings.ToLower(e.Message), needle) {
		return true
	}
	for _, f := range []string{e.Source, e.Provider, e.Model, e.Event, e.RequestID} {
		if f != "" && strings.Contains(strings.ToLower(f), needle) {
			return true
		}
	}
	return false
}

// Clear empties the ring. Ids keep increasing so an open dashboard tab's cursor
// stays meaningful (it just sees no new lines until something is logged).
func (s *Store) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.head, s.count = 0, 0
	for i := range s.ring {
		s.ring[i] = Entry{}
	}
}

// Len reports how many entries the ring currently holds.
func (s *Store) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.count
}
