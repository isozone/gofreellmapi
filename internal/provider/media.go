package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"time"
)

// Embedder produces vectors for text (OpenAI /embeddings).
type Embedder interface {
	Embeddings(ctx context.Context, model string, input []string) (*EmbeddingsResponse, error)
}

// ImageGenerator produces images (OpenAI /images/generations).
type ImageGenerator interface {
	GenerateImage(ctx context.Context, req *ImageRequest) (*ImageResponse, error)
}

// VideoGenerator produces video asynchronously: create then poll by id.
type VideoGenerator interface {
	CreateVideo(ctx context.Context, req *VideoRequest) (*VideoJob, error)
	PollVideo(ctx context.Context, id string) (*VideoJob, error)
}

// Speaker synthesizes audio (OpenAI /audio/speech -> raw audio bytes).
type Speaker interface {
	Speech(ctx context.Context, req *SpeechRequest) (audio []byte, contentType string, err error)
}

// Transcriber performs STT on an uploaded audio file (OpenAI /audio/transcriptions).
type Transcriber interface {
	Transcribe(ctx context.Context, req *TranscribeRequest) (*TranscribeResponse, error)
}

type SpeechRequest struct {
	Model  string   `json:"model"`
	Voice  string   `json:"voice"`
	Input  string   `json:"input"`
	Format string   `json:"response_format,omitempty"`
	Speed  *float64 `json:"speed,omitempty"`
}
type TranscribeRequest struct {
	Model       string
	File        []byte
	Filename    string
	ContentType string
	Language    string
	Prompt      string
}
type TranscribeResponse struct {
	Text string `json:"text"`
}

type EmbeddingsResponse struct {
	Object string            `json:"object"`
	Data   []EmbeddingVector `json:"data"`
	Model  string            `json:"model"`
	Usage  *Usage            `json:"usage,omitempty"`
}
type EmbeddingVector struct {
	Object    string    `json:"object"`
	Index     int       `json:"index"`
	Embedding []float64 `json:"embedding"`
}

type ImageRequest struct {
	Model          string                 `json:"model,omitempty"`
	Prompt         string                 `json:"prompt"`
	N              int                    `json:"n,omitempty"`
	Size           string                 `json:"size,omitempty"`
	ResponseFormat string                 `json:"response_format,omitempty"`
	Extra          map[string]interface{} `json:"-"`
}

type ImageResponse struct {
	Created int64           `json:"created"`
	Data    []ImageDataItem `json:"data"`
}
type ImageDataItem struct {
	URL           string `json:"url,omitempty"`
	B64JSON       string `json:"b64_json,omitempty"`
	RevisedPrompt string `json:"revised_prompt,omitempty"`
}

type VideoRequest struct {
	Model   string                 `json:"model"`
	Prompt  string                 `json:"prompt,omitempty"`
	Mode    string                 `json:"mode,omitempty"`
	Seconds *int                   `json:"seconds,omitempty"`
	Size    string                 `json:"size,omitempty"`
	Extra   map[string]interface{} `json:"-"`
}

type VideoJob struct {
	ID         string `json:"id"`     // gateway-side id when tracked
	UpstreamID string `json:"-"`      // provider job id
	Status     string `json:"status"` // queued|processing|completed|failed
	Model      string `json:"model,omitempty"`
	URL        string `json:"url,omitempty"`
	Error      string `json:"error,omitempty"`
	CreatedAt  int64  `json:"created_at,omitempty"`
}

func (p *OpenAICompat) postJSON(ctx context.Context, path string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	r, err := http.NewRequest(http.MethodPost, p.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	r = r.WithContext(cctx)
	if p.apiKey != "" {
		r.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s upstream %d: %s", p.platform, path, resp.StatusCode, snippet(raw))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("%s %s decode: %w", p.platform, path, err)
		}
	}
	return nil
}

func (p *OpenAICompat) Embeddings(ctx context.Context, model string, input []string) (*EmbeddingsResponse, error) {
	if model == "" {
		model = p.modelID
	}
	payload := map[string]any{"model": model, "input": input}
	var out EmbeddingsResponse
	if err := p.postJSON(ctx, "/embeddings", payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (p *OpenAICompat) GenerateImage(ctx context.Context, req *ImageRequest) (*ImageResponse, error) {
	m := req.Model
	if m == "" {
		m = p.modelID
	}
	payload := map[string]any{"model": m, "prompt": req.Prompt}
	if req.N > 0 {
		payload["n"] = req.N
	}
	if req.Size != "" {
		payload["size"] = req.Size
	}
	if req.ResponseFormat != "" {
		payload["response_format"] = req.ResponseFormat
	}
	for k, v := range req.Extra {
		payload[k] = v
	}
	var out ImageResponse
	if err := p.postJSON(ctx, "/images/generations", payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateVideo posts to {base}/videos and parses a flexible job response.
// Handles OpenAI-shape {id} and Agnes-shape {id|task_id, status, metadata.url}.
func (p *OpenAICompat) CreateVideo(ctx context.Context, req *VideoRequest) (*VideoJob, error) {
	m := req.Model
	if m == "" {
		m = p.modelID
	}
	payload := map[string]any{"model": m}
	if req.Prompt != "" {
		payload["prompt"] = req.Prompt
	}
	if req.Mode != "" {
		payload["mode"] = req.Mode
	}
	if req.Seconds != nil {
		payload["seconds"] = *req.Seconds
	}
	if req.Size != "" {
		payload["size"] = req.Size
	}
	for k, v := range req.Extra {
		payload[k] = v
	}
	var raw map[string]any
	if err := p.postJSON(ctx, "/videos", payload, &raw); err != nil {
		return nil, err
	}
	return parseVideoJob(raw, p.platform), nil
}

func (p *OpenAICompat) PollVideo(ctx context.Context, id string) (*VideoJob, error) {
	cctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	r, err := http.NewRequest(http.MethodGet, p.baseURL+"/videos/"+id, nil)
	if err != nil {
		return nil, err
	}
	r = r.WithContext(cctx)
	if p.apiKey != "" {
		r.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s videos poll %d: %s", p.platform, resp.StatusCode, snippet(body))
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	return parseVideoJob(raw, p.platform), nil
}

func (p *OpenAICompat) Speech(ctx context.Context, req *SpeechRequest) ([]byte, string, error) {
	if req.Model == "" {
		req.Model = p.modelID
	}
	var raw map[string]any
	b, _ := json.Marshal(req)
	_ = json.Unmarshal(b, &raw)
	cctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	body, _ := json.Marshal(raw)
	r, err := http.NewRequest(http.MethodPost, p.baseURL+"/audio/speech", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	r.Header.Set("Content-Type", "application/json")
	r = r.WithContext(cctx)
	if p.apiKey != "" {
		r.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(r)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	audio, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%s speech upstream %d: %s", p.platform, resp.StatusCode, snippet(audio))
	}
	ct := resp.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	return audio, ct, nil
}

func (p *OpenAICompat) Transcribe(ctx context.Context, req *TranscribeRequest) (*TranscribeResponse, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if w, err := mw.CreateFormFile("file", req.Filename); err == nil {
		_, _ = w.Write(req.File)
	}
	_ = mw.WriteField("model", firstOf(req.Model, p.modelID))
	if req.Language != "" {
		_ = mw.WriteField("language", req.Language)
	}
	if req.Prompt != "" {
		_ = mw.WriteField("prompt", req.Prompt)
	}
	if ct := req.ContentType; ct != "" {
		_ = mw.WriteField("filetype", ct)
	}
	_ = mw.Close()

	cctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	r, err := http.NewRequest(http.MethodPost, p.baseURL+"/audio/transcriptions", &buf)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r = r.WithContext(cctx)
	if p.apiKey != "" {
		r.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(r)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s transcribe upstream %d: %s", p.platform, resp.StatusCode, snippet(body))
	}
	var out TranscribeResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func firstOf(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func parseVideoJob(raw map[string]any, platform string) *VideoJob {
	j := &VideoJob{CreatedAt: time.Now().Unix()}
	for _, key := range []string{"id", "task_id", "video_id"} {
		if s, ok := raw[key].(string); ok && s != "" {
			j.UpstreamID = s
			break
		}
	}
	if s, ok := raw["status"].(string); ok {
		j.Status = normalizeVideoStatus(s)
	} else {
		j.Status = "processing"
	}
	if e, ok := raw["error"].(string); ok {
		j.Error = e
	}
	// URL may be top-level, in metadata.url (Agnes), or in output[].url.
	if s, ok := raw["url"].(string); ok && s != "" {
		j.URL = s
	} else if md, ok := raw["metadata"].(map[string]any); ok {
		if s, ok := md["url"].(string); ok {
			j.URL = s
		}
	}
	if j.URL == "" {
		if outs, ok := raw["output"].([]any); ok && len(outs) > 0 {
			if om, ok := outs[0].(map[string]any); ok {
				if s, ok := om["url"].(string); ok {
					j.URL = s
				}
			}
		}
	}
	return j
}

func normalizeVideoStatus(s string) string {
	switch s {
	case "completed", "succeeded", "success", "done":
		return "completed"
	case "failed", "error", "cancelled":
		return "failed"
	case "queued", "pending", "waiting":
		return "queued"
	default:
		return "processing"
	}
}
