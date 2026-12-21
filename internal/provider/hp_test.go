package provider

import "testing"

func TestHomepageDerive(t *testing.T) {
	cases := map[string]string{
		"agnes":       "https://agnes-ai.com", // curated now
		"electronhub": "https://electronhub.ai",
		"inferbase":   "https://inferbase.ai",
		"unorouter":   "https://unorouter.com",
		"plugsky":     "https://plugsky.com",
	}
	for p, want := range cases {
		got := SignupURL(p)
		if got == "" {
			got = Homepage(p)
		}
		if got != want {
			t.Errorf("%s: got %q want %q", p, got, want)
		}
	}
}
