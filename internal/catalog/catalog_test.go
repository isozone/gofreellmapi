package catalog

import (
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gofreellmapi/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	k, _ := hex.DecodeString("0102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f20")
	st, err := store.Open(t.TempDir()+"/c.db", k)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.DB.Close() })
	return st
}

func TestSignVerify(t *testing.T) {
	priv, pubPEM, pubB64, err := GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	doc := []byte(`{"version":"1","tier":"live","models":[],"quirks":[]}`)
	sig := SignWith(priv, doc)
	ok, err := VerifySigned(doc, sig, pubPEM)
	if err != nil || !ok {
		t.Fatalf("verify PEM: ok=%v err=%v", ok, err)
	}
	ok, _ = VerifySigned(doc, sig, pubB64)
	if !ok {
		t.Fatal("verify base64 raw failed")
	}
	// Tampered bytes must fail.
	if ok, _ := VerifySigned(append(doc[:len(doc)-1], 'X'), sig, pubPEM); ok {
		t.Fatal("tampered document still verified")
	}
}

func TestMergeFirstWriterWins(t *testing.T) {
	st := newStore(t)
	a := &Document{Version: "1", Tier: "live",
		Models: []Model{{Platform: "openai", ModelID: "x", DisplayName: "FROM_A", Enabled: true, IntelligenceRank: 1},
			{Platform: "shared", ModelID: "only_a", DisplayName: "A-only", Enabled: true}},
		Quirks: []Quirk{}}
	b := &Document{Version: "1", Tier: "live",
		Models: []Model{{Platform: "openai", ModelID: "x", DisplayName: "FROM_B", Enabled: true, IntelligenceRank: 9},
			{Platform: "shared", ModelID: "only_b", DisplayName: "B-only", Enabled: true}},
		Quirks: []Quirk{}}
	c, err := Merge(st, []SourceDoc{{SourceID: 1, Priority: 1, Doc: a}, {SourceID: 2, Priority: 2, Doc: b}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Inserted != 3 {
		t.Fatalf("inserted=%d want 3 (x, only_a, only_b)", c.Inserted)
	}
	rows, _ := st.ListEnabledModels()
	names := map[string]string{}
	for _, r := range rows {
		names[r.Platform+":"+r.ModelID] = r.DisplayName
	}
	if names["openai:x"] != "FROM_A" {
		t.Fatalf("higher-priority source should win: got %q", names["openai:x"])
	}
	if _, ok := names["shared:only_a"]; !ok {
		t.Fatal("only_a missing")
	}
	if _, ok := names["shared:only_b"]; !ok {
		t.Fatal("only_b missing (union)")
	}
}

func TestMergePreservesUserAndPrunes(t *testing.T) {
	st := newStore(t)
	// operator-created row that collides with a catalog key.
	if _, err := st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,source) VALUES('openai','x','USER_ROW','user')`); err != nil {
		t.Fatal(err)
	}
	// a stale catalog row not present in the new union.
	if _, err := st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,source) VALUES('gone','model','STALE','catalog')`); err != nil {
		t.Fatal(err)
	}
	doc := &Document{Version: "1", Tier: "live",
		Models: []Model{{Platform: "openai", ModelID: "x", DisplayName: "CAT", Enabled: true}},
		Quirks: []Quirk{}}
	c, err := Merge(st, []SourceDoc{{SourceID: 1, Priority: 1, Doc: doc}})
	if err != nil {
		t.Fatal(err)
	}
	if c.SkippedUser != 1 {
		t.Fatalf("skipped_user=%d want 1", c.SkippedUser)
	}
	if c.Removed != 1 {
		t.Fatalf("removed=%d want 1 (stale pruned)", c.Removed)
	}
	var dn, src string
	st.DB.QueryRow(`SELECT display_name, source FROM models WHERE platform='openai' AND model_id='x'`).Scan(&dn, &src)
	if dn != "USER_ROW" || src != "user" {
		t.Fatalf("user row altered: name=%q source=%q", dn, src)
	}
	var gone int
	st.DB.QueryRow(`SELECT count(*) FROM models WHERE platform='gone'`).Scan(&gone)
	if gone != 0 {
		t.Fatal("stale catalog row not pruned")
	}
}

func TestMergeTombstone(t *testing.T) {
	st := newStore(t)
	if err := st.AddTombstone("chat", "openai", "x"); err != nil {
		t.Fatal(err)
	}
	doc := &Document{Version: "1", Tier: "live",
		Models: []Model{{Platform: "openai", ModelID: "x", DisplayName: "CAT", Enabled: true}},
		Quirks: []Quirk{}}
	if _, err := Merge(st, []SourceDoc{{SourceID: 1, Priority: 1, Doc: doc}}); err != nil {
		t.Fatal(err)
	}
	var n int
	st.DB.QueryRow(`SELECT count(*) FROM models WHERE platform='openai' AND model_id='x'`).Scan(&n)
	if n != 0 {
		t.Fatal("tombstoned model was resurrected")
	}
}

// A source serving its own signed /v1/latest, round-tripped through Fetch.
func TestFetchVerifies(t *testing.T) {
	priv, pubPEM, _, _ := GenerateKeypair()
	doc := Document{Version: "9", Tier: "monthly",
		Models: []Model{{Platform: "p", ModelID: "m", DisplayName: "M", Enabled: true}},
		Quirks: []Quirk{}}
	raw, _ := json.Marshal(doc)
	sig := SignWith(priv, raw)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/latest" {
			w.WriteHeader(404)
			return
		}
		w.Header().Set("x-catalog-signature", sig)
		_, _ = w.Write(raw)
	}))
	defer ts.Close()
	f := NewFetcher()
	gotRaw, _, got, err := f.Fetch(ts.URL, pubPEM)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "9" || len(got.Models) != 1 || string(gotRaw) != string(raw) {
		t.Fatalf("bad fetch: %+v", got)
	}
	// Wrong pubkey => verification error.
	_, wrongPEM, _, _ := GenerateKeypair()
	if _, _, _, err := f.Fetch(ts.URL, wrongPEM); err == nil {
		t.Fatal("fetch accepted a document signed by a different key")
	}
}

func TestMergeLiftsUpstreamRetirement(t *testing.T) {
	st := newStore(t)
	// a chat model previously retired by upstream (disabled + retirement tombstone)
	if _, err := st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,enabled,source,disabled_by_retirement) VALUES('openai','gpt-x','X',0,'catalog',1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB.Exec(`INSERT INTO catalog_model_tombstones(kind,platform,model_id,source,reason,created_at) VALUES('chat','openai','gpt-x','upstream_eol','410 gone',datetime('now'))`); err != nil {
		t.Fatal(err)
	}
	doc := &Document{Version: "1", Tier: "live",
		Models: []Model{{Platform: "openai", ModelID: "gpt-x", DisplayName: "X", Enabled: true}},
		Quirks: []Quirk{}}
	c, err := Merge(st, []SourceDoc{{SourceID: 1, Priority: 1, Doc: doc}})
	if err != nil {
		t.Fatal(err)
	}
	if c.Lifted != 1 {
		t.Fatalf("lifted=%d want 1", c.Lifted)
	}
	var en, dbr, tomb int
	st.DB.QueryRow(`SELECT enabled,disabled_by_retirement FROM models WHERE platform='openai' AND model_id='gpt-x'`).Scan(&en, &dbr)
	if en != 1 || dbr != 0 {
		t.Fatalf("after lift en=%d dbr=%d", en, dbr)
	}
	st.DB.QueryRow(`SELECT COUNT(*) FROM catalog_model_tombstones WHERE platform='openai' AND model_id='gpt-x'`).Scan(&tomb)
	if tomb != 0 {
		t.Fatal("retirement tombstone not cleared")
	}
}
