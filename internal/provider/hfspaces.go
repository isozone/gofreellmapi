package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// HFSpaces is a stub adapter for Hugging Face Spaces (publisher-operated
// public inference endpoints). It supports image and video generation only
// (no chat), matching the Node adapter which throws on chatCompletion.
//
// The base URL is per-space: "https://<space-slug>.hf.space".
// A key is a fine-grained HF token with inference.serverless.write only.
type HFSpaces struct {
	platform string
	modelID  string
	baseURL  string // per-space base, e.g. https://org-space.hf.space
	apiKey   string
	keyID    int64
	timeout  time.Duration
	http     *http.Client
}

func NewHFSpaces(platform, modelID, baseURL, apiKey string, timeout time.Duration) *HFSpaces {
	return &HFSpaces{
		platform: platform, modelID: modelID, baseURL: strings.TrimRight(baseURL, "/"),
		apiKey: apiKey, timeout: timeout,
		http: &http.Client{},
	}
}

func (h *HFSpaces) Platform() string { return h.platform }
func (h *HFSpaces) ModelID() string  { return h.modelID }
func (h *HFSpaces) KeyID() int64     { return h.keyID }
func (h *HFSpaces) WithKeyID(id int64) *HFSpaces { h.keyID = id; return h }

// Chat and Stream are not supported by HF Spaces.
func (h *HFSpaces) Chat(ctx context.Context, req *ChatRequest) (*ChatResponse, error) {
	return nil, fmt.Errorf("hfspaces: chat not supported (image/video generation only)")
}

func (h *HFSpaces) Stream(ctx context.Context, req *ChatRequest, onChunk func(data string) error) error {
	return fmt.Errorf("hfspaces: stream not supported (image/video generation only)")
}

// — Image generation —

func (h *HFSpaces) GenerateImage(ctx context.Context, req *ImageRequest) (*ImageResponse, error) {
	body := map[string]any{"prompt": req.Prompt}
	if req.N > 0 {
		body["n"] = req.N
	}
	if req.Size != "" {
		body["size"] = req.Size
	}
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, h.baseURL+"/image", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if h.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+h.apiKey)
	}
	client := &http.Client{Timeout: h.timeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("hfspaces: HTTP %d: %s", resp.StatusCode, snippet(rb))
	}
	var ir map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ir); err != nil {
		return nil, fmt.Errorf("hfspaces: decode: %w", err)
	}
	images := &ImageResponse{}
	if arr, ok := ir["images"].([]any); ok {
		for _, raw := range arr {
			if url, ok := raw.(string); ok {
				images.Data = append(images.Data, ImageDataItem{URL: url})
			}
		}
	}
	return images, nil
}

// — Video generation —

func (h *HFSpaces) CreateVideo(ctx context.Context, req *VideoRequest) (*VideoJob, error) {
	body := map[string]any{"prompt": req.Prompt}
	if req.Seconds != nil {
		body["duration"] = *req.Seconds
	}
	if req.Size != "" {
		body["size"] = req.Size
	}
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, h.baseURL+"/video", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if h.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+h.apiKey)
	}
	client := &http.Client{Timeout: h.timeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("hfspaces: HTTP %d: %s", resp.StatusCode, snippet(rb))
	}
	var vr map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&vr); err != nil {
		return nil, fmt.Errorf("hfspaces: decode: %w", err)
	}
	return parseVideoJob(vr, h.platform), nil
}

func (h *HFSpaces) PollVideo(ctx context.Context, id string) (*VideoJob, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, h.baseURL+"/video/"+id, nil)
	if err != nil {
		return nil, err
	}
	if h.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+h.apiKey)
	}
	client := &http.Client{Timeout: h.timeout}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("hfspaces: HTTP %d: %s", resp.StatusCode, snippet(rb))
	}
	var vr map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&vr); err != nil {
		return nil, fmt.Errorf("hfspaces: decode: %w", err)
	}
	return parseVideoJob(vr, h.platform), nil
}

func (h *HFSpaces) WithKeyID0() *HFSpaces { h.keyID = 0; return h }
