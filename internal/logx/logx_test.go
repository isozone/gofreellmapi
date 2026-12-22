package logx

import (
	"strings"
	"testing"
)

// fakeSink implements Sink to assert warn/error persistence and seeding.
type fakeSink struct {
	rows map[int64]Entry
	seed int64
}

func (f *fakeSink) AppendServerLog(e Entry) (int64, error) {
	if f.rows == nil {
		f.rows = map[int64]Entry{}
	}
	f.rows[e.ID] = e
	return e.ID, nil
}
func (f *fakeSink) SeedServerLogID() (int64, error) { return f.seed, nil }

func TestStoreRingAndQuery(t *testing.T) {
	s := New(nil)
	for i := 0; i < 5; i++ {
		s.Append(Entry{Level: "info", Source: "test", Message: "msg" + strings.Repeat("x", i)})
	}
	entries, next := s.Query(Query{SinceID: 0, Limit: 100})
	if len(entries) != 5 {
		t.Fatalf("len=%d", len(entries))
	}
	// oldest-first
	if entries[0].ID != 1 || entries[4].ID != 5 {
		t.Fatalf("order %+v", entries[0:2])
	}
	// cursor advances to the highest id, not the last returned match.
	if next != 5 {
		t.Fatalf("next=%d", next)
	}
	// a sinceId cursor returns nothing new.
	e2, _ := s.Query(Query{SinceID: 5})
	if len(e2) != 0 {
		t.Fatalf("expected 0 got %d", len(e2))
	}
}

func TestStoreQueryFilters(t *testing.T) {
	s := New(nil)
	s.Append(Entry{Level: "debug", Message: "a"})
	s.Append(Entry{Level: "warn", Message: "cache miss on provider-x"})
	s.Append(Entry{Level: "error", Source: "routing", Message: "fallback exhausted"})
	entries, _ := s.Query(Query{Levels: []string{"warn", "error"}})
	if len(entries) != 2 {
		t.Fatalf("level filter len=%d", len(entries))
	}
	// provider search (only the line carrying that provider is returned)
	s.Append(Entry{Level: "info", Provider: "provider-x", Message: "ok"})
	p, _ := s.Query(Query{Provider: "PROVIDER-X"})
	if len(p) != 1 || p[0].Provider != "provider-x" {
		t.Fatalf("provider filter %+v", p)
	}
	// search substring across fields
	f, _ := s.Query(Query{Search: "fallback"})
	if len(f) != 1 || f[0].Level != "error" {
		t.Fatalf("search filter %+v", f)
	}
}

func TestStorePersistsWarnError(t *testing.T) {
	f := &fakeSink{}
	s := New(f)
	s.Append(Entry{Level: "info", Message: "quiet"})
	s.Append(Entry{Level: "warn", Message: "loud"})
	s.Append(Entry{Level: "error", Message: "loudest"})
	if len(f.rows) != 2 {
		t.Fatalf("persisted %d want 2", len(f.rows))
	}
	for id, e := range f.rows {
		if e.Level != "warn" && e.Level != "error" {
			t.Fatalf("row %d level %s", id, e.Level)
		}
	}
}

func TestStoreSeedAdvancesIDs(t *testing.T) {
	f := &fakeSink{seed: 100}
	s := New(f)
	e := s.Append(Entry{Level: "info", Message: "first"})
	if e.ID != 101 {
		t.Fatalf("id=%d want 101", e.ID)
	}
}

func TestStoreCountsAndDropped(t *testing.T) {
	s := New(nil)
	s.Append(Entry{Level: "info", Message: "a"})  // id1
	s.Append(Entry{Level: "error", Message: "b"}) // id2
	c := s.Counts()
	if c["info"] != 1 || c["error"] != 1 {
		t.Fatalf("counts %v", c)
	}
	s.Clear()
	if s.Len() != 0 {
		t.Fatalf("len after clear %d", s.Len())
	}
	// ids keep increasing after Clear.
	e := s.Append(Entry{Level: "debug", Message: "c"})
	if e.ID != 3 {
		t.Fatalf("id after clear=%d", e.ID)
	}
}

func TestTapIngest(t *testing.T) {
	s := New(nil)
	tap := NewTap(s, "[gofreellmapi] ")
	tap.Write([]byte("[gofreellmapi] 2025/01/01 00:00:00 [routing] error: fallback exhausted\n"))
	tap.Write([]byte("[gofreellmapi] 2025/01/01 00:00:01 just an info line\n"))
	e, _ := s.Query(Query{})
	if len(e) != 2 {
		t.Fatalf("tap ingested %d", len(e))
	}
	if e[0].Source != "routing" || e[0].Level != "error" {
		t.Fatalf("first %+v", e[0])
	}
	if e[1].Level != "info" {
		t.Fatalf("second level %s", e[1].Level)
	}
}

func TestTapMultiWriteLine(t *testing.T) {
	s := New(nil)
	tap := NewTap(s, "")
	// a single line split across two Writes must become one entry.
	tap.Write([]byte("hello "))
	tap.Write([]byte("world\n"))
	e, _ := s.Query(Query{})
	if len(e) != 1 {
		t.Fatalf("split writes => %d entries", len(e))
	}
	if e[0].Message != "hello world" {
		t.Fatalf("msg %q", e[0].Message)
	}
}
