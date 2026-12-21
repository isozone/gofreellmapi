package main

import (
	"encoding/hex"
	"testing"
	"time"

	"gofreellmapi/internal/config"
	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

func TestResolveOpenAIEndpointCloudflare(t *testing.T) {
	base, cred := resolveOpenAIEndpoint("cloudflare", "", "acct123:tokABC")
	if base != "https://api.cloudflare.com/client/v4/accounts/acct123/ai/v1" || cred != "tokABC" {
		t.Fatalf("got base=%q cred=%q", base, cred)
	}
	b2, c2 := resolveOpenAIEndpoint("groq", "https://x/v1", "plainkey")
	if b2 != "https://x/v1" || c2 != "plainkey" {
		t.Fatalf("passthrough wrong: %q %q", b2, c2)
	}
}

func TestBuildRegistryCloudflareRegisters(t *testing.T) {
	k, _ := hex.DecodeString("0a00000000000000000000000000000000000000000000000000000000000000a")
	st, err := store.Open(t.TempDir()+"/cf.db", k)
	if err != nil {
		t.Fatal(err)
	}
	defer st.DB.Close()
	// provider row + account:token key + a catalog model on cloudflare
	if err := st.AddProvider("cloudflare", "Cloudflare", "", 60000); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKey("cloudflare", "cf", "acct9:secrettok", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,enabled,source) VALUES('cloudflare','@cf/meta/llama-3.1-8b','Llama',1,'catalog')`); err != nil {
		t.Fatal(err)
	}
	reg := provider.NewRegistry()
	n, err := buildRegistry(st, reg, config.Config{UpstreamTimeout: 5 * time.Second, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("cloudflare not registered: n=%d", n)
	}
	cands := reg.Candidates("@cf/meta/llama-3.1-8b")
	if len(cands) != 1 {
		t.Fatalf("candidates=%d want 1", len(cands))
	}
	if cands[0].Platform() != "cloudflare" {
		t.Fatalf("platform=%q", cands[0].Platform())
	}
}
