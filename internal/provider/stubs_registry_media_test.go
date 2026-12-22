package provider

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStub_ChatNotSupported(t *testing.T) {
	stubs := []struct {
		name   string
		chat   func(context.Context, *ChatRequest) (*ChatResponse, error)
		stream func(context.Context, *ChatRequest, func(string) error) error
	}{
		{"apify", NewApify("apify", "m", "k", time.Second).Chat, NewApify("apify", "m", "k", time.Second).Stream},
		{"freeai", NewFreeAi("freeai", "m", "k", time.Second).Chat, NewFreeAi("freeai", "m", "k", time.Second).Stream},
		{"rime", NewRime("rime", "m", "k", time.Second).Chat, NewRime("rime", "m", "k", time.Second).Stream},
		{"roboflow", NewRoboflow("roboflow", "m", "k", time.Second).Chat, NewRoboflow("roboflow", "m", "k", time.Second).Stream},
		{"speechflow", NewSpeechFlow("speechflow", "m", "k", time.Second).Chat, NewSpeechFlow("speechflow", "m", "k", time.Second).Stream},
		{"speechify", NewSpeechify("speechify", "m", "k", time.Second).Chat, NewSpeechify("speechify", "m", "k", time.Second).Stream},
		{"sttai", NewSttAi("sttai", "m", "k", time.Second).Chat, NewSttAi("sttai", "m", "k", time.Second).Stream},
		{"varosity", NewVarosity("varosity", "m", "k", time.Second).Chat, NewVarosity("varosity", "m", "k", time.Second).Stream},
	}
	for _, s := range stubs {
		if _, err := s.chat(context.Background(), &ChatRequest{}); err == nil || !strings.Contains(err.Error(), "not supported") {
			t.Errorf("%s: chat err = %v", s.name, err)
		}
		if err := s.stream(context.Background(), &ChatRequest{}, nil); err == nil || !strings.Contains(err.Error(), "not supported") {
			t.Errorf("%s: stream err = %v", s.name, err)
		}
	}
}

type fakeProvider struct {
	platform, modelID string
}

func (f fakeProvider) Platform() string         { return f.platform }
func (f fakeProvider) ModelID() string          { return f.modelID }
func (f fakeProvider) KeyID() int64             { return 0 }
func (f fakeProvider) WithKeyID(int64) Provider { return f }
func (f fakeProvider) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return &ChatResponse{}, nil
}
func (f fakeProvider) Stream(ctx context.Context, req *ChatRequest, onChunk func(string) error) error {
	return nil
}

func TestRegistry_AddCandidates(t *testing.T) {
	r := NewRegistry()
	r.Add(fakeProvider{"p1", "m1"})
	r.Add(fakeProvider{"p2", "m1"})
	r.Add(fakeProvider{"p3", "m2"})
	if c := r.Candidates("m1"); len(c) != 2 {
		t.Errorf("m1 cands = %d", len(c))
	}
	if c := r.Candidates("m2"); len(c) != 1 {
		t.Errorf("m2 cands = %d", len(c))
	}
	if c := r.Candidates(""); len(c) != 3 {
		t.Errorf("auto cands = %d", len(c))
	}
	if c := r.Candidates("auto"); len(c) != 3 {
		t.Errorf("auto cands = %d", len(c))
	}
	if r.Count() != 3 {
		t.Errorf("Count = %d", r.Count())
	}
	if ms := r.Models(); len(ms) != 2 {
		t.Errorf("Models = %v", ms)
	}
	if all := r.All(); len(all) != 3 {
		t.Errorf("All = %d", len(all))
	}
	r.Clear()
	if r.Count() != 0 {
		t.Errorf("after clear = %d", r.Count())
	}
}

func TestResolveEndpoint_Known(t *testing.T) {
	base, cred := ResolveEndpoint("groq", "", "", "k")
	if base != "https://api.groq.com/openai/v1" {
		t.Errorf("base = %q", base)
	}
	if cred != "k" {
		t.Errorf("cred = %q", cred)
	}
}

func TestResolveEndpoint_Keyless(t *testing.T) {
	if !IsKeyless("kilo") {
		t.Error("kilo should be keyless")
	}
	if IsKeyless("groq") {
		t.Error("groq should not be keyless")
	}
}

func TestResolveEndpoint_Cloudflare(t *testing.T) {
	base, tok := ResolveEndpoint("cloudflare", "", "", "acc123:tok456")
	if !strings.Contains(base, "acc123") {
		t.Errorf("base = %q", base)
	}
	if tok != "tok456" {
		t.Errorf("tok = %q", tok)
	}
}

func TestResolveEndpoint_UnknownPlatform(t *testing.T) {
	base, _ := ResolveEndpoint("unknown", "", "", "")
	if base != "" {
		t.Errorf("base = %q, want empty", base)
	}
}

func TestHFSpaces_GenerateImage(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/image" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{"images": []string{"u1", "u2"}})
	})
	defer f.Close()
	h := NewHFSpaces("hf", "m", f.URL, "k", 5*time.Second)
	resp, err := h.GenerateImage(context.Background(), &ImageRequest{Prompt: "cat"})
	if err != nil {
		t.Fatalf("GenerateImage: %v", err)
	}
	if len(resp.Data) != 2 {
		t.Errorf("images = %d", len(resp.Data))
	}
	if resp.Data[0].URL != "u1" {
		t.Errorf("url[0] = %q", resp.Data[0].URL)
	}
}

func TestHFSpaces_GenerateImageHTTPError(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 429, map[string]any{"error": "no"})
	})
	defer f.Close()
	h := NewHFSpaces("hf", "m", f.URL, "k", 5*time.Second)
	_, err := h.GenerateImage(context.Background(), &ImageRequest{Prompt: "cat"})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Errorf("want 429: %v", err)
	}
}

func TestHFSpaces_CreateVideo(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/video" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{"id": "vid1", "status": "processing"})
	})
	defer f.Close()
	h := NewHFSpaces("hf", "m", f.URL, "k", 5*time.Second)
	job, err := h.CreateVideo(context.Background(), &VideoRequest{Prompt: "dog"})
	if err != nil {
		t.Fatalf("CreateVideo: %v", err)
	}
	if job.UpstreamID != "vid1" {
		t.Errorf("upstream = %q", job.UpstreamID)
	}
	if job.Status != "processing" {
		t.Errorf("status = %q", job.Status)
	}
}

func TestHFSpaces_PollVideo(t *testing.T) {
	f := newFakeUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/video/v1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{"id": "v1", "status": "completed", "url": "https://x/y.mp4"})
	})
	defer f.Close()
	h := NewHFSpaces("hf", "m", f.URL, "k", 5*time.Second)
	job, err := h.PollVideo(context.Background(), "v1")
	if err != nil {
		t.Fatalf("PollVideo: %v", err)
	}
	if job.URL != "https://x/y.mp4" {
		t.Errorf("url = %q", job.URL)
	}
	if job.Status != "completed" {
		t.Errorf("status = %q", job.Status)
	}
}
