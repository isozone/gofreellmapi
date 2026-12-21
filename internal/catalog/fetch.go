package catalog

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Fetcher retrieves and verifies signed catalog documents from a source.
type Fetcher struct {
	HTTP *http.Client
}

// NewFetcher returns a Fetcher with sane timeouts.
func NewFetcher() *Fetcher {
	return &Fetcher{HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// Fetch pulls {base}/v1/latest, verifies the x-catalog-signature header against
// the source public key, and decodes the document. Returns the raw (verified)
// bytes alongside the parsed doc so the caller can re-sign them locally.
func (f *Fetcher) Fetch(baseURL, publicKey string) (raw []byte, sig string, doc *Document, err error) {
	u := strings.TrimRight(baseURL, "/") + "/v1/latest"
	resp, err := f.HTTP.Get(u)
	if err != nil {
		return nil, "", nil, fmt.Errorf("fetch %s: %w", u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", nil, fmt.Errorf("fetch %s: status %d", u, resp.StatusCode)
	}
	raw, err = io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, "", nil, err
	}
	sig = resp.Header.Get("x-catalog-signature")
	if sig == "" {
		return nil, "", nil, fmt.Errorf("catalog response missing signature")
	}
	if publicKey != "" {
		ok, verr := VerifySigned(raw, sig, publicKey)
		if verr != nil {
			return nil, sig, nil, verr
		}
		if !ok {
			return nil, sig, nil, fmt.Errorf("catalog signature verification FAILED — discarding response")
		}
	}
	doc = &Document{}
	if err := json.Unmarshal(raw, doc); err != nil {
		return nil, sig, nil, fmt.Errorf("decode catalog: %w", err)
	}
	if err := doc.Validate(); err != nil {
		return nil, sig, nil, err
	}
	return raw, sig, doc, nil
}

// Validate mirrors the minimal structural checks of catalogShapeProblems — the
// fields the merge depends on. Rejects a garbled body loudly before it can
// corrupt the store.
func (d *Document) Validate() error {
	if d.Version == "" {
		return fmt.Errorf("version is not a string")
	}
	if d.Tier != "live" && d.Tier != "monthly" {
		return fmt.Errorf("tier is %q (expected \"live\" or \"monthly\")", d.Tier)
	}
	if d.Models == nil {
		return fmt.Errorf("models is not an array")
	}
	if d.Quirks == nil {
		return fmt.Errorf("quirks is not an array")
	}
	for i, m := range d.Models {
		if m.Platform == "" || m.ModelID == "" {
			return fmt.Errorf("models[%d] missing platform/modelId", i)
		}
	}
	return nil
}
