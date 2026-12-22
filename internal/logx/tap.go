package logx

import (
	"regexp"
	"strings"
	"sync"
)

// Tap is an io.Writer that mirrors the process's log output into the ring, so
// the dashboard shows the same lines the terminal does.
//
// Go's stdlib log writes "<prefix><date> <time> <message>", where the prefix is
// whatever log.SetPrefix installed ("[gofreellmapi] " here). The tap strips the
// prefix and the timestamp, then reads an optional leading "[tag]" as the
// source and an optional leading "level:" as the level. Anything left over is
// classified by a light heuristic so an unannotated line still lands in the
// right severity bucket.
type Tap struct {
	store  *Store
	prefix string
	mu     sync.Mutex
	buf    []byte // partial line carried across writes
}

// NewTap returns a writer that feeds store from lines carrying the given log
// prefix (pass the same string given to log.SetPrefix).
func NewTap(store *Store, prefix string) *Tap {
	return &Tap{store: store, prefix: prefix}
}

var stampRe = regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(\.\d+)?\s*`)
var tagRe = regexp.MustCompile(`^\[([A-Za-z0-9_.\-]+)\]\s*`)
var levelRe = regexp.MustCompile(`^(?i)(trace|debug|info|warn|warning|error)\s*:\s*`)

// Write implements io.Writer. A write that does not end in a newline is buffered
// until the rest of the line arrives, so a multi-Write log call is not split into
// several dashboard entries.
func (t *Tap) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	for {
		i := strings.IndexByte(string(t.buf), '\n')
		if i < 0 {
			break
		}
		line := string(t.buf[:i])
		t.buf = t.buf[i+1:]
		t.ingest(line)
	}
	// Bound the partial buffer so a writer that never sends a newline cannot grow
	// it without limit.
	if len(t.buf) > MaxMessageLength {
		t.ingest(string(t.buf))
		t.buf = t.buf[:0]
	}
	return len(p), nil
}

// ingest classifies and stores one line.
func (t *Tap) ingest(line string) {
	line = strings.TrimRight(line, "\r")
	if strings.TrimSpace(line) == "" {
		return
	}
	if t.prefix != "" {
		line = strings.TrimPrefix(line, t.prefix)
	}
	line = stampRe.ReplaceAllString(line, "")

	e := Entry{}
	if m := tagRe.FindStringSubmatch(line); m != nil {
		e.Source = m[1]
		line = line[len(m[0]):]
	}
	if m := levelRe.FindStringSubmatch(line); m != nil {
		e.Level = strings.ToLower(m[1])
		line = line[len(m[0]):]
	} else {
		e.Level = classify(line)
	}
	e.Message = strings.TrimSpace(line)
	if e.Message == "" {
		return
	}
	t.store.Append(e)
}

// classify is the fallback severity for a line with no explicit level. It only
// looks at the head of the message: a body that merely quotes the word "error"
// should not turn an info line red.
func classify(msg string) string {
	head := strings.ToLower(msg)
	if len(head) > 160 {
		head = head[:160]
	}
	switch {
	case strings.HasPrefix(head, "fatal"), strings.Contains(head, " fatal:"):
		return "error"
	case strings.HasPrefix(head, "error"), strings.Contains(head, "failed"), strings.Contains(head, "failure"):
		return "error"
	case strings.HasPrefix(head, "warn"), strings.Contains(head, "warning"):
		return "warn"
	case strings.HasPrefix(head, "debug"):
		return "debug"
	case strings.HasPrefix(head, "trace"):
		return "trace"
	}
	return "info"
}
