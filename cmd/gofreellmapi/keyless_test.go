package main

import (
	"context"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gofreellmapi/internal/config"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// A keyless Known platform (ovh) with a catalog model but NO api key must still
// register, and its request must carry no Authorization header.
func TestKeylessRegistrationAndHeader(t *testing.T) {
	var sawAuth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		w.Write([]byte(`{"id":"1","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer up.Close()
	// Override ovh's endpoint to the local mock for the test.
	provider.Known["ovh"] = provider.Endpoint{URL: up.URL + "/v1", Keyless: true}

	k, _ := hex.DecodeString("0800000000000000000000000000000000000000000000000000000000000008")
	st, err := store.Open(t.TempDir()+"/k.db", k)
	if err != nil {
		t.Fatal(err)
	}
	defer st.DB.Close()
	// catalog model on a keyless platform, no keys/providers rows at all
	if _, err := st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,enabled,source) VALUES('ovh','llama-ovh','Llama',1,'catalog')`); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	n, err := buildRegistry(st, reg, config.Config{UpstreamTimeout: 10 * time.Second, MaxIdleConns: 8})
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("keyless model not registered: n=%d", n)
	}
	cands := reg.Candidates("llama-ovh")
	if len(cands) != 1 {
		t.Fatalf("candidates=%d want 1", len(cands))
	}
	// actually call it and assert no Authorization header was sent
	_, err = cands[0].Chat(context.Background(), &provider.ChatRequest{Model: "llama-ovh", Messages: []provider.ChatMessage{{Role: "user", Content: "x"}}})
	if err != nil && !strings.Contains(err.Error(), "nil") {
		t.Fatalf("chat err: %v", err)
	}
	if sawAuth != "" {
		t.Fatalf("keyless request must not send Authorization, got %q", sawAuth)
	}
}

// A non-keyless Known platform with no keys must NOT register.
func TestKeyedWithoutKeysSkips(t *testing.T) {
	k, _ := hex.DecodeString("0900000000000000000000000000000000000000000000000000000000000009")
	st, _ := store.Open(t.TempDir()+"/k2.db", k)
	defer st.DB.Close()
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,enabled,source) VALUES('groq','llama-groq','Llama',1,'catalog')`)
	reg := provider.NewRegistry()
	n, _ := buildRegistry(st, reg, config.Config{UpstreamTimeout: 5 * time.Second})
	if n != 0 {
		t.Fatalf("groq has no key -> n=%d want 0", n)
	}
}

func TestAihordeSentinelPassthrough(t *testing.T) {
	// aihorde is not special-cased anymore; the sentinel is left as-is and
	// buildRegistry skips it (see TestSentinelKeyNotRoutable).
	_, c := resolveOpenAIEndpoint("aihorde", "https://oai.aihorde.net/v1", "no-key")
	if c != "no-key" {
		t.Fatalf("sentinel should pass through unchanged: %q", c)
	}
}

func TestSentinelKeyNotRoutable(t *testing.T) {
	k, _ := hex.DecodeString("0c00000000000000000000000000000000000000000000000000000000000000c")
	st, _ := store.Open(t.TempDir()+"/s.db", k)
	defer st.DB.Close()
	// openrouter requires a key; only a sentinel is stored -> must NOT register
	if err := st.AddProvider("openrouter", "OR", "https://openrouter.ai/api/v1", 60000); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKey("openrouter", "k", "no-key", ""); err != nil {
		t.Fatal(err)
	}
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,intelligence_rank,enabled,source) VALUES('openrouter','m-or','M',90,1,'catalog')`)
	// plus a real-keyed agnes so auto has a valid candidate
	st.AddProvider("agnes", "AG", "", 60000)
	st.AddKey("agnes", "k", "real-agnes-key", "https://agnes/v1")
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,intelligence_rank,enabled,source) VALUES('agnes','a-1','A',10,1,'catalog')`)
	reg := provider.NewRegistry()
	n, err := buildRegistry(st, reg, config.Config{UpstreamTimeout: 5 * time.Second, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Candidates("m-or")) != 0 {
		t.Fatalf("openrouter with sentinel key must not be routable")
	}
	if len(reg.Candidates("a-1")) == 0 {
		t.Fatal("agnes real key should be routable")
	}
	if n != 1 {
		t.Fatalf("n=%d want 1 (only agnes)", n)
	}
}

func TestFallbackChainOrder(t *testing.T) {
	k, _ := hex.DecodeString("0e00000000000000000000000000000000000000000000000000000000000000e")
	st, _ := store.Open(t.TempDir()+"/f.db", k)
	defer st.DB.Close()
	for _, p := range []struct{ plat, base string }{{"openrouter", "https://openrouter.ai/api/v1"}, {"groq", "https://api.groq.com/openai/v1"}} {
		st.AddProvider(p.plat, p.plat, p.base, 60000)
		st.AddKey(p.plat, "k", "realkey", "")
	}
	// same model_id, groq priority 1, openrouter priority 5 -> groq first
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,intelligence_rank,priority,enabled,source) VALUES('openrouter','shared','OR',90,5,1,'catalog')`)
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,intelligence_rank,priority,enabled,source) VALUES('groq','shared','GQ',10,1,1,'catalog')`)
	reg := provider.NewRegistry()
	buildRegistry(st, reg, config.Config{UpstreamTimeout: 5 * time.Second, MaxIdleConns: 4})
	cands := reg.Candidates("shared")
	if len(cands) != 2 {
		t.Fatalf("want 2 candidates, got %d", len(cands))
	}
	if cands[0].Platform() != "groq" || cands[1].Platform() != "openrouter" {
		t.Fatalf("fallback order wrong: %s, %s", cands[0].Platform(), cands[1].Platform())
	}
}
