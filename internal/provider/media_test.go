package provider

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func mediaCompat(t *testing.T, handler http.HandlerFunc) (*OpenAICompat, *fakeUpstream) {
	f := newFakeUpstream(t, handler)
	defer t.Cleanup(f.Close)
	p := NewOpenAICompat("test", "m", f.URL, "k", 5*time.Second, 4)
	return p, f
}

func TestMedia_Embeddings(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{
			"object": "list",
			"model":  "m",
			"data": []map[string]any{
				{"object": "embedding", "index": 0, "embedding": []float64{0.1, 0.2}},
			},
		})
	})
	defer f.Close()
	out, err := p.Embeddings(context.Background(), "", []string{"hi"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Data) != 1 || len(out.Data[0].Embedding) != 2 {
		t.Errorf("data = %+v", out.Data)
	}
}

func TestMedia_EmbeddingsHTTPError(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 500, map[string]any{"error": "boom"})
	})
	defer f.Close()
	_, err := p.Embeddings(context.Background(), "m", []string{"hi"})
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("want 500: %v", err)
	}
}

func TestMedia_GenerateImage(t *testing.T) {
	sec := 7
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/generations" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{
			"created": 123,
			"data":    []map[string]any{{"url": "https://x/1.png"}},
		})
	})
	defer f.Close()
	out, err := p.GenerateImage(context.Background(), &ImageRequest{
		Model: "img", Prompt: "cat", N: 2, Size: "512x512",
		ResponseFormat: "url",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Data) != 1 || out.Data[0].URL != "https://x/1.png" {
		t.Errorf("out = %+v", out)
	}
	_ = sec
}

func TestMedia_CreateVideoOpenAIShape(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/videos" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{"id": "v-123"})
	})
	defer f.Close()
	job, err := p.CreateVideo(context.Background(), &VideoRequest{Model: "vid"})
	if err != nil {
		t.Fatal(err)
	}
	if job.UpstreamID != "v-123" {
		t.Errorf("upstream = %q", job.UpstreamID)
	}
}

func TestMedia_CreateVideoAgnesShape(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 200, map[string]any{
			"task_id":  "t-9",
			"status":   "processing",
			"metadata": map[string]any{"url": "https://y/1.mp4"},
		})
	})
	defer f.Close()
	job, err := p.CreateVideo(context.Background(), &VideoRequest{Model: "vid", Prompt: "dog"})
	if err != nil {
		t.Fatal(err)
	}
	if job.UpstreamID != "t-9" {
		t.Errorf("upstream = %q", job.UpstreamID)
	}
	if job.Status != "processing" {
		t.Errorf("status = %q", job.Status)
	}
}

func TestMedia_PollVideo(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/videos/v1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{
			"id": "v1", "status": "completed", "url": "https://z/1.mp4",
		})
	})
	defer f.Close()
	job, err := p.PollVideo(context.Background(), "v1")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "completed" || job.URL != "https://z/1.mp4" {
		t.Errorf("job = %+v", job)
	}
}

func TestMedia_PollVideoHTTPError(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 404, map[string]any{"error": "nope"})
	})
	defer f.Close()
	_, err := p.PollVideo(context.Background(), "missing")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("want 404: %v", err)
	}
}

func TestMedia_Speech(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/audio/speech" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Write([]byte("AUDIO"))
	})
	defer f.Close()
	audio, ct, err := p.Speech(context.Background(), &SpeechRequest{Input: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if string(audio) != "AUDIO" || ct != "audio/wav" {
		t.Errorf("audio=%q ct=%q", audio, ct)
	}
}

func TestMedia_SpeechError(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("oops"))
	})
	defer f.Close()
	_, _, err := p.Speech(context.Background(), &SpeechRequest{Input: "hi"})
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("want 500: %v", err)
	}
}

func TestMedia_Transcribe(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/audio/transcriptions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		writeJSONResponse(w, 200, map[string]any{"text": "hello world"})
	})
	defer f.Close()
	out, err := p.Transcribe(context.Background(), &TranscribeRequest{
		File:     []byte("wav"),
		Filename: "a.wav",
		Language: "en",
		Prompt:   "p",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != "hello world" {
		t.Errorf("text = %q", out.Text)
	}
}

func TestMedia_TranscribeError(t *testing.T) {
	p, f := mediaCompat(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSONResponse(w, 500, map[string]any{"error": "x"})
	})
	defer f.Close()
	_, err := p.Transcribe(context.Background(), &TranscribeRequest{File: []byte("x")})
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Errorf("want 500: %v", err)
	}
}
