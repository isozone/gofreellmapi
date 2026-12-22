package provider

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// — Google Gemini wire test —

func TestGoogle_SignatureCache(t *testing.T) {
	// thoughtSigCache is a package-level var, verify it is initialized
	if thoughtSigCache == nil {
		t.Error("thoughtSigCache should be initialized")
	}
}

func TestGoogle_FinishReasonMapping(t *testing.T) {
	if got := mapGeminiFinishReason("STOP"); got != "stop" {
		t.Errorf("mapGeminiFinishReason(STOP) = %q, want stop", got)
	}
	if got := mapGeminiFinishReason("MAX_TOKENS"); got != "length" {
		t.Errorf("mapGeminiFinishReason(MAX_TOKENS) = %q, want length", got)
	}
	if got := mapGeminiFinishReason("SAFETY"); got != "content_filter" {
		t.Errorf("mapGeminiFinishReason(SAFETY) = %q, want content_filter", got)
	}
}

// — Aclide test —

func TestAclide_BasicStructure(t *testing.T) {
	a := NewAclide("aclide", "test-model", "test-key", 30*time.Second)
	if a.Platform() != "aclide" {
		t.Errorf("Platform() = %q, want aclide", a.Platform())
	}
	if a.ModelID() != "test-model" {
		t.Errorf("ModelID() = %q, want test-model", a.ModelID())
	}
}

func TestAclide_WithKeyID(t *testing.T) {
	a := NewAclide("aclide", "test-model", "test-key", 30*time.Second).WithKeyID(42)
	if a.KeyID() != 42 {
		t.Errorf("KeyID() = %d, want 42", a.KeyID())
	}
}

// — Puter test —

func TestPuter_BasicStructure(t *testing.T) {
	p := NewPuter("puter", "test-model", "test-key", 30*time.Second)
	if p.Platform() != "puter" {
		t.Errorf("Platform() = %q, want puter", p.Platform())
	}
	if p.ModelID() != "test-model" {
		t.Errorf("ModelID() = %q, want test-model", p.ModelID())
	}
}

// — Sail test —

func TestSail_BasicStructure(t *testing.T) {
	s := NewSail("sail", "test-model", "test-key", 30*time.Second)
	if s.Platform() != "sail" {
		t.Errorf("Platform() = %q, want sail", s.Platform())
	}
}

func TestSail_InputItems(t *testing.T) {
	msgs := []ChatMessage{
		{Role: "system", Content: "You are helpful."},
		{Role: "user", Content: "Hello"},
		{Role: "assistant", Content: "Hi there!"},
	}
	items := sailInputItems(msgs)
	if len(items) != 3 {
		t.Fatalf("len(items) = %d, want 3", len(items))
	}
	for i, m := range msgs {
		if items[i]["role"] != m.Role {
			t.Errorf("items[%d][role] = %v, want %q", i, items[i]["role"], m.Role)
		}
	}
}

func TestSail_ToolMessage(t *testing.T) {
	msgs := []ChatMessage{
		{Role: "tool", Content: "result data"},
	}
	items := sailInputItems(msgs)
	if len(items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(items))
	}
	if items[0]["type"] != "function_call_output" {
		t.Errorf("items[0][type] = %v, want function_call_output", items[0]["type"])
	}
}

// — HFSpaces test —

func TestHFSpaces_ChatNotSupported(t *testing.T) {
	h := NewHFSpaces("hfspaces", "test", "https://space.hf.space", "test-key", 30*time.Second)
	_, err := h.Chat(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}})
	if err == nil {
		t.Error("Chat should return error for hfspaces")
	}
	err2 := h.Stream(context.Background(), &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}}, nil)
	if err2 == nil {
		t.Error("Stream should return error for hfspaces")
	}
}

// — Verify all adapters implement Provider interface —

func TestAllAdapters_ImplementProvider(t *testing.T) {
	var _ Provider = NewGoogle("google", "gemini", "key", 30*time.Second)
	var _ Provider = NewSail("sail", "model", "key", 30*time.Second)
	var _ Provider = NewPuter("puter", "model", "key", 30*time.Second)
	var _ Provider = NewAclide("aclide", "model", "key", 30*time.Second)
	var _ Provider = NewHFSpaces("hfspaces", "model", "https://x.hf.space", "key", 30*time.Second)
}

// — Verify JSON round-trip for new response types —

func TestSailJSON_Marshal(t *testing.T) {
	sr := sailResponse{
		ID:     "test-id",
		Status: "completed",
	}
	b, err := json.Marshal(sr)
	if err != nil {
		t.Fatal(err)
	}
	var back sailResponse
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back.ID != "test-id" {
		t.Errorf("back.ID = %q, want test-id", back.ID)
	}
}


// — Jamai test —

func TestJamai_CredentialParsing(t *testing.T) {
	j, err := NewJamai("jamai", "test-model", "proj_abc123:jamai_pat_xyz789", 30*time.Second)
	if err != nil {
		t.Fatalf("NewJamai valid cred: %v", err)
	}
	if j.projectID != "proj_abc123" {
		t.Errorf("projectID = %q, want proj_abc123", j.projectID)
	}
	if j.apiKey != "jamai_pat_xyz789" {
		t.Errorf("apiKey = %q, want jamai_pat_xyz789", j.apiKey)
	}
	// Invalid credential form
	if _, err := NewJamai("jamai", "m", "just-a-plain-key", 30*time.Second); err == nil {
		t.Error("NewJamai should reject a non proj:pat credential")
	}
}

func TestJamai_Headers(t *testing.T) {
	j, _ := NewJamai("jamai", "m", "proj_p1:jamai_pat_k2", 30*time.Second)
	h := j.headers()
	if h["Authorization"] != "Bearer jamai_pat_k2" {
		t.Errorf("Authorization = %q", h["Authorization"])
	}
	if h["X-PROJECT-ID"] != "proj_p1" {
		t.Errorf("X-PROJECT-ID = %q", h["X-PROJECT-ID"])
	}
}

// — Media stub adapters: chat/stream must be unsupported —

func TestMediaStubs_ChatNotSupported(t *testing.T) {
	ctx := context.Background()
	req := &ChatRequest{Messages: []ChatMessage{{Role: "user", Content: "hi"}}}
	stubs := map[string]Provider{
		"apify":      NewApify("apify", "m", "k", 30*time.Second),
		"roboflow":   NewRoboflow("roboflow", "m", "k", 30*time.Second),
		"freeai":     NewFreeAi("freeai", "m", "k", 30*time.Second),
		"varosity":   NewVarosity("varosity", "m", "k", 30*time.Second),
		"rime":       NewRime("rime", "m", "k", 30*time.Second),
		"speechflow": NewSpeechFlow("speechflow", "m", "k", 30*time.Second),
		"sttai":      NewSttAi("sttai", "m", "", 30*time.Second),
		"speechify":  NewSpeechify("speechify", "m", "k", 30*time.Second),
	}
	for name, p := range stubs {
		if _, err := p.Chat(ctx, req); err == nil {
			t.Errorf("%s: Chat should return error", name)
		}
		if err := p.Stream(ctx, req, nil); err == nil {
			t.Errorf("%s: Stream should return error", name)
		}
	}
}

// — speechify known endpoint —

func TestKnown_Speechify(t *testing.T) {
	e, ok := Known["speechify"]
	if !ok || e.URL != "https://api.speechify.ai/v1" {
		t.Errorf("Known[speechify] = %+v", e)
	}
}
