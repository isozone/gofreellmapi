package provider

import (
	"bufio"
	"io"
	"strings"
)

// sseScan reads a Server-Sent-Events body and invokes onChunk for each
// `data:` payload (already unwrapped, `[DONE]` terminators skipped). Shared by
// the hand-rolled adapters that cannot reuse OpenAICompat.Stream.
func sseScan(body io.Reader, onChunk func(data string) error) error {
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "")
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			return nil
		}
		if err := onChunk(data); err != nil {
			return err
		}
	}
	return sc.Err()
}

