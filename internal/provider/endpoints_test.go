package provider

import "testing"

func TestKnownEndpointsSanity(t *testing.T) {
	want := []string{"agnes", "openrouter", "cloudflare" /* not present */, "groq", "zhipu", "modelscope", "electronhub", "kilo"}
	for _, p := range []string{"agnes", "openrouter", "groq", "zhipu", "modelscope", "electronhub", "beatapi"} {
		if _, ok := Known[p]; !ok {
			t.Fatalf("Known missing %q", p)
		}
	}
	_ = want
	if !IsKeyless("kilo") || IsKeyless("ovh") {
		t.Error("kilo should be keyless; ovh requires OAuth")
	}
	if IsKeyless("openrouter") {
		t.Error("openrouter should not be keyless")
	}
	if _, ok := Known["cloudflare"]; ok {
		t.Error("cloudflare must NOT be in Known (account-scoped base from key)")
	}
}
