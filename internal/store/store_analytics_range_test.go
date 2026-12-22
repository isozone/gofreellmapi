package store

import (
	"testing"
)

// TestAnalyticsRange covers the range-aware analytics query (P6 dashboard
// parity): every range must return the full shape even with no traffic, and the
// totals must agree with what was logged.
func TestAnalyticsRange(t *testing.T) {
	st := openTestStore(t)
	keyID, err := st.AddKey("agnes", "k1", "secret-key", "")
	if err != nil {
		t.Fatal(err)
	}

	rows := []RequestLog{
		{Platform: "agnes", ModelID: "agnes-3.0-flash", KeyID: keyID, Status: "ok", Input: 10, Output: 20, LatencyMS: 100},
		{Platform: "agnes", ModelID: "agnes-3.0-flash", KeyID: keyID, Status: "ok", Input: 5, Output: 5, LatencyMS: 200},
		{Platform: "agnes", ModelID: "agnes-3.0-pro", KeyID: keyID, Status: "error", Error: "429 rate limited"},
	}
	for _, r := range rows {
		if err := st.LogRequest(r); err != nil {
			t.Fatal(err)
		}
	}

	for _, rng := range []string{"24h", "7d", "30d", "90d", "all"} {
		a, err := st.AnalyticsRange(rng)
		if err != nil {
			t.Fatalf("range %s: %v", rng, err)
		}
		if a["range"] != rng {
			t.Fatalf("range echo %v", a["range"])
		}
		for _, k := range []string{"daily", "by_platform", "top_models", "by_status", "by_key", "total"} {
			if _, ok := a[k]; !ok {
				t.Fatalf("range %s missing %s", rng, k)
			}
		}
		total := a["total"].(map[string]any)
		if total["requests"] != int64(3) {
			t.Fatalf("range %s requests=%v", rng, total["requests"])
		}
		if total["ok"] != int64(2) {
			t.Fatalf("range %s ok=%v", rng, total["ok"])
		}
		if total["fail"] != int64(1) {
			t.Fatalf("range %s fail=%v", rng, total["fail"])
		}
		if total["tokens"] != int64(40) {
			t.Fatalf("range %s tokens=%v", rng, total["tokens"])
		}
	}

	// breakdowns only exist for ranges that include today (all fixtures are `now`).
	a, _ := st.AnalyticsRange("7d")
	if bp := a["by_platform"].([]any); len(bp) != 1 {
		t.Fatalf("by_platform %+v", bp)
	}
	if tm := a["top_models"].([]any); len(tm) != 2 {
		t.Fatalf("top_models %+v", tm)
	}
	if bs := a["by_status"].([]any); len(bs) != 2 {
		t.Fatalf("by_status %+v", bs)
	}
	if bk := a["by_key"].([]any); len(bk) != 1 {
		t.Fatalf("by_key %+v", bk)
	}

	// an unknown range falls back to the 7d default instead of erroring.
	def, err := st.AnalyticsRange("nonsense")
	if err != nil {
		t.Fatalf("unknown range: %v", err)
	}
	if dt := def["total"].(map[string]any); dt["requests"] != int64(3) {
		t.Fatalf("fallback total %v", dt)
	}
}
