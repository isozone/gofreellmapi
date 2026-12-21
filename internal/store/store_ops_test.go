package store

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	k, _ := hex.DecodeString("0000000000000000000000000000000000000000000000000000000000000002")
	st, err := Open(t.TempDir()+"/o.db", k)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.DB.Close() })
	return st
}

func TestOpsLogStatsAndModels(t *testing.T) {
	st := openTestStore(t)
	// key + provider + user model round-trips.
	if err := st.AddProvider("agnes", "Agnes", "https://x/v1", 30000); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddKey("agnes", "k1", "secret-key", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddUserModel("agnes", "agnes-3.0-flash", "Agnes 3.0", 128000, 0); err != nil {
		t.Fatal(err)
	}
	keys, _ := st.ListAllKeys()
	if len(keys) != 1 {
		t.Fatalf("keys=%d want 1", len(keys))
	}
	// logging + stats
	if err := st.LogRequest(RequestLog{Platform: "agnes", ModelID: "agnes-3.0-flash", Status: "ok", Input: 10, Output: 20, LatencyMS: 120}); err != nil {
		t.Fatal(err)
	}
	if err := st.LogRequest(RequestLog{Platform: "agnes", Status: "error", Error: "boom"}); err != nil {
		t.Fatal(err)
	}
	reqs, _ := st.ListRequests(10)
	if len(reqs) != 2 || reqs[0].Status != "error" {
		t.Fatalf("ListRequests wrong: %+v", reqs)
	}
	stt, _ := st.Stats()
	if stt["requests_total"].(int) != 2 || stt["requests_ok"].(int) != 1 || stt["requests_fail"].(int) != 1 {
		t.Fatalf("stats wrong: %+v", stt)
	}
	if stt["tokens_input"].(int64) != 10 || stt["tokens_output"].(int64) != 20 {
		t.Fatalf("token totals wrong: %+v", stt)
	}
	// delete a user model => NOT tombstoned; a catalog row => tombstoned.
	ms, _ := st.ListAllAdminModels()
	for _, m := range ms {
		if m.Source == "user" {
			if err := st.DeleteModel(int64(m.ID)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if st.IsTombstoned("chat", "agnes", "agnes-3.0-flash") {
		t.Fatal("user model deletion should not tombstone")
	}
}

func TestAnalytics(t *testing.T) {
	st := openTestStore(t)
	for i := 0; i < 3; i++ {
		st.LogRequest(RequestLog{Platform: "agnes", ModelID: "agnes-3.0-flash", Status: "ok", Input: 10, Output: 20, LatencyMS: 100})
	}
	st.LogRequest(RequestLog{Platform: "openrouter", ModelID: "x", Status: "error", Error: "boom"})
	a, err := st.Analytics(7)
	if err != nil {
		t.Fatal(err)
	}
	total := a["total"].(map[string]any)
	if total["requests"].(int64) != 4 || total["ok"].(int64) != 3 || total["fail"].(int64) != 1 {
		t.Fatalf("analytics total: %+v", total)
	}
	if len(a["daily"].([]map[string]any)) < 1 {
		t.Fatal("expected daily series")
	}
	if len(a["top_models"].([]map[string]any)) < 1 {
		t.Fatal("expected top models")
	}
}

func TestInventoryAndTombstones(t *testing.T) {
	st := openTestStore(t)
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,source,catalog_source_id) VALUES('a','m1','A','catalog',7)`)
	st.DB.Exec(`INSERT INTO media_models(platform,model_id,display_name,modality,source,catalog_source_id) VALUES('a','i1','I','image','catalog',7)`)
	if err := st.AddTombstone("chat", "gone", "model"); err != nil {
		t.Fatal(err)
	}
	inv, _ := st.InventoryBySource()
	var found bool
	for _, c := range inv {
		if c.SourceID == 7 && c.Models == 1 && c.Media == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("inventory: %+v", inv)
	}
	tb, _ := st.ListTombstonesAll()
	if len(tb) != 1 || tb[0].Kind != "chat" || tb[0].Platform != "gone" {
		t.Fatalf("tombstones: %+v", tb)
	}
	if err := st.ClearTombstone("chat", "gone", "model"); err != nil {
		t.Fatal(err)
	}
	tb2, _ := st.ListTombstonesAll()
	if len(tb2) != 0 {
		t.Fatalf("tombstone not cleared: %+v", tb2)
	}
}

func TestBackupSnapshot(t *testing.T) {
	st := openTestStore(t)
	st.AddProvider("agnes", "A", "https://x/v1", 30000)
	bi, err := st.BackupNow()
	if err != nil {
		t.Fatal(err)
	}
	if bi.Name == "" || bi.Size == 0 {
		t.Fatalf("bad backup info: %+v", bi)
	}
	list, _ := st.ListBackups()
	if len(list) != 1 || list[0].Name != bi.Name {
		t.Fatalf("list: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(st.BackupsDir(), bi.Name)); err != nil {
		t.Fatalf("backup file missing: %v", err)
	}
	if err := st.DeleteBackup(bi.Name); err != nil {
		t.Fatal(err)
	}
	list2, _ := st.ListBackups()
	if len(list2) != 0 {
		t.Fatalf("backup not deleted: %+v", list2)
	}
	if err := st.DeleteBackup("../evil"); err == nil {
		t.Fatal("invalid name accepted")
	}
}

func TestModelRankOrder(t *testing.T) {
	st := openTestStore(t)
	// same model_id across platforms with explicit fallback priorities
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,intelligence_rank,priority,enabled,source) VALUES('p','m','A',10,5,1,'catalog')`)
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,intelligence_rank,priority,enabled,source) VALUES('q','m','B',20,1,1,'catalog')`)
	ms, _ := st.ListEnabledModels()
	if len(ms) != 2 || ms[0].Platform != "q" || ms[1].Platform != "p" {
		t.Fatalf("priority order wrong: %+v", ms)
	}
	// ListChatChains returns rows ordered by model_id, priority
	chains, _ := st.ListChatChains()
	if len(chains) != 2 || chains[0].Platform != "q" {
		t.Fatalf("chain order wrong: %+v", chains)
	}
}

func TestKeysAdminMaskCapsUsage(t *testing.T) {
	st := openTestStore(t)
	defer st.DB.Close()
	id, err := st.AddKey("agnes", "k", "sk-supersecretabcdef1234", "")
	if err != nil {
		t.Fatal(err)
	}
	// record a request this month for usage
	st.DB.Exec(`INSERT INTO requests(platform,key_id,status,input_tokens,output_tokens,created_at) VALUES('agnes',?,'ok',100,50,?)`, id, now())
	rc := 50
	if err := st.UpdateKey(id, nil, nil, nil, &rc, nil); err != nil {
		t.Fatal(err)
	}
	admin, err := st.ListKeysAdmin()
	if err != nil {
		t.Fatal(err)
	}
	if len(admin) != 1 {
		t.Fatalf("want 1 key, got %d", len(admin))
	}
	k := admin[0]
	if k.MaskedKey != "sk-sup…1234" {
		t.Fatalf("mask: %q", k.MaskedKey)
	}
	if k.MonthlyRequestCap != 50 || k.MonthlyTokenCap != 0 {
		t.Fatalf("caps: %d/%d", k.MonthlyRequestCap, k.MonthlyTokenCap)
	}
	if k.MonthlyUsage.Requests != 1 || k.MonthlyUsage.Tokens != 150 {
		t.Fatalf("usage: %+v", k.MonthlyUsage)
	}
	// rename only (secret preserved)
	nl := "renamed"
	if err := st.UpdateKey(id, &nl, nil, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if pt, _ := st.DecryptKey(id); pt != "sk-supersecretabcdef1234" {
		t.Fatalf("secret changed on rename: %q", pt)
	}
	admin2, _ := st.ListKeysAdmin()
	if admin2[0].Label != "renamed" {
		t.Fatalf("label not renamed: %q", admin2[0].Label)
	}
}

func TestOverCap(t *testing.T) {
	st := openTestStore(t)
	defer st.DB.Close()
	id, _ := st.AddKey("agnes", "k", "secret-abcdef123", "")
	rc := 2
	if err := st.UpdateKey(id, nil, nil, nil, &rc, nil); err != nil {
		t.Fatal(err)
	}
	if st.OverCap(id) {
		t.Fatal("should not be over cap with 0 requests")
	}
	ins := `INSERT INTO requests(platform,key_id,status,input_tokens,output_tokens,created_at) VALUES('agnes',?,'ok',10,10,?)`
	st.DB.Exec(ins, id, now())
	st.DB.Exec(ins, id, now())
	if !st.OverCap(id) {
		t.Fatal("should be over cap at 2 requests (cap=2)")
	}
	if st.OverCap(0) {
		t.Fatal("keyID 0 (keyless) must never be over cap")
	}
}

func TestRetireLiftAndUserOnlyTombstones(t *testing.T) {
	st := openTestStore(t)
	defer st.DB.Close()
	// two chat models same platform/model across two providers (chain)
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,enabled,source,priority) VALUES('agnes','m','A',1,'catalog',1)`)
	st.DB.Exec(`INSERT INTO models(platform,model_id,display_name,enabled,source,priority) VALUES('openrouter','m','A',1,'catalog',2)`)

	rows, err := st.RetireModel("agnes", "m", "gone upstream 410")
	if err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("retire rows=%d want 1", rows)
	}
	// disabled + flagged
	var en, dbr int
	st.DB.QueryRow(`SELECT enabled,disabled_by_retirement FROM models WHERE platform='agnes' AND model_id='m'`).Scan(&en, &dbr)
	if en != 0 || dbr != 1 {
		t.Fatalf("after retire en=%d dbr=%d", en, dbr)
	}
	// other platform untouched
	st.DB.QueryRow(`SELECT enabled FROM models WHERE platform='openrouter'`).Scan(&en)
	if en != 1 {
		t.Fatal("retire leaked to other platform")
	}
	// admin list marks retired
	am, _ := st.ListAllAdminModels()
	found := false
	for _, m := range am {
		if m.Platform == "agnes" && m.Retired && !m.Enabled {
			found = true
		}
	}
	if !found {
		t.Fatal("admin list missing retired agnes row")
	}
	// TombstoneSet is user-only -> upstream_eol must NOT appear (so re-list can lift)
	tb, _ := st.TombstoneSet()
	if tb["chat:agnes:m"] {
		t.Fatal("TombstoneSet wrongly includes upstream_eol tombstone")
	}
	// user-disabled row stays off after lift
	st.DB.Exec(`UPDATE models SET enabled=0, disabled_by_retirement=0 WHERE platform='openrouter'`) // user disable, not retirement
	lifted, err := st.LiftRetirement("agnes", "m")
	if err != nil || !lifted {
		t.Fatalf("lift: lifted=%v err=%v", lifted, err)
	}
	st.DB.QueryRow(`SELECT enabled,disabled_by_retirement FROM models WHERE platform='agnes' AND model_id='m'`).Scan(&en, &dbr)
	if en != 1 || dbr != 0 {
		t.Fatalf("after lift en=%d dbr=%d", en, dbr)
	}
	// user-disabled (non-retirement) row still off
	st.DB.QueryRow(`SELECT enabled FROM models WHERE platform='openrouter'`).Scan(&en)
	if en != 0 {
		t.Fatal("lift enabled a user-disabled row")
	}
	// lifting again is a no-op (no tombstone)
	if l2, _ := st.LiftRetirement("agnes", "m"); l2 {
		t.Fatal("second lift should be no-op")
	}
}

func TestKeyRoutableSkipsInvalidAndDisabled(t *testing.T) {
	st := openTestStore(t)
	defer st.DB.Close()
	id, _ := st.AddKey("agnes", "k", "secret", "")
	st.DB.Exec(`UPDATE api_keys SET status='invalid' WHERE id=?`, id)
	if st.KeyRoutable(id) {
		t.Fatal("invalid key must not be routable")
	}
	st.DB.Exec(`UPDATE api_keys SET status='healthy', enabled=0 WHERE id=?`, id)
	if st.KeyRoutable(id) {
		t.Fatal("disabled key must not be routable")
	}
	st.DB.Exec(`UPDATE api_keys SET enabled=1 WHERE id=?`, id)
	if !st.KeyRoutable(id) {
		t.Fatal("healthy enabled key should be routable")
	}
}

func TestKeyProxyRoundtrip(t *testing.T) {
	st := openTestStore(t)
	defer st.DB.Close()
	id, _ := st.AddKey("agnes", "k", "secret", "")
	if p, _ := st.GetKeyProxy(id); p != "" {
		t.Fatal("expected no proxy initially")
	}
	if err := st.SetKeyProxy(id, "http://user:pass@127.0.0.1:8888"); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.GetKeyProxy(id); p != "http://user:pass@127.0.0.1:8888" {
		t.Fatalf("proxy roundtrip: %q", p)
	}
	admin, _ := st.ListKeysAdmin()
	if !admin[0].ProxySet {
		t.Fatal("admin list should show proxySet")
	}
	if err := st.SetKeyProxy(id, ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.GetKeyProxy(id); p != "" {
		t.Fatal("clear proxy failed")
	}
	admin, _ = st.ListKeysAdmin()
	if admin[0].ProxySet {
		t.Fatal("proxySet should be false after clear")
	}
}
