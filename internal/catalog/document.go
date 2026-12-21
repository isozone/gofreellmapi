// Package catalog models the signed catalog document format and the
// multi-source union/verify machinery. The document shape mirrors the upstream
// FreeLLMAPI catalog feed so any published feed (including a GOFREELLMAPI node
// acting as a source) verifies and merges unchanged.
package catalog

// Limits is the nested rate-limit window for a chat model row.
type Limits struct {
	RPM *int `json:"rpm"`
	RPD *int `json:"rpd"`
	TPM *int `json:"tpm"`
	TPD *int `json:"tpd"`
}

// Model is a chat (or media, via Modality) catalog entry.
type Model struct {
	Platform           string  `json:"platform"`
	ModelID            string  `json:"modelId"`
	DisplayName        string  `json:"displayName"`
	IntelligenceRank   int     `json:"intelligenceRank"`
	SpeedRank          int     `json:"speedRank"`
	SizeLabel          string  `json:"sizeLabel"`
	Limits             *Limits `json:"limits"`
	MonthlyTokenBudget *string `json:"monthlyTokenBudget"`
	ContextWindow      *int    `json:"contextWindow"`
	Enabled            bool    `json:"enabled"`
	SupportsVision     *bool   `json:"supportsVision"`
	SupportsTools      *bool   `json:"supportsTools"`
	Modality           string  `json:"modality"` // "", "text", "image", "audio"
	MediaNote          string  `json:"mediaNote"`
	RequestStyle       *string `json:"requestStyle"`
}

// Embedding is the embeddings registry entry (lands in embedding_models).
type Embedding struct {
	Family         string `json:"family"`
	Platform       string `json:"platform"`
	ModelID        string `json:"modelId"`
	DisplayName    string `json:"displayName"`
	Dimensions     int    `json:"dimensions"`
	MaxInputTokens *int   `json:"maxInputTokens"`
	Priority       int    `json:"priority"`
	Enabled        bool   `json:"enabled"`
	QuotaLabel     string `json:"quotaLabel"`
	RPM            *int   `json:"rpm"`
	RPD            *int   `json:"rpd"`
	TPM            *int   `json:"tpm"`
	TPD            *int   `json:"tpd"`
}

// TranscriptionModel is the speech-to-text registry (media_models modality=transcription).
type TranscriptionModel struct {
	Platform        string   `json:"platform"`
	ModelID         string   `json:"modelId"`
	DisplayName     string   `json:"displayName"`
	Priority        int      `json:"priority"`
	Enabled         bool     `json:"enabled"`
	SubtitleFormats []string `json:"subtitleFormats"`
	MaxBytes        *int     `json:"maxBytes"`
	RequestStyle    *string  `json:"requestStyle"`
	QuotaLabel      string   `json:"quotaLabel"`
}

// VideoModel is the text-to-video registry (media_models modality=video).
type VideoModel struct {
	Platform        string `json:"platform"`
	ModelID         string `json:"modelId"`
	DisplayName     string `json:"displayName"`
	Priority        int    `json:"priority"`
	Enabled         bool   `json:"enabled"`
	QuotaLabel      string `json:"quotaLabel"`
	ProviderModelID string `json:"providerModelId"`
}

// SearchEngine is the web-search registry (media_models modality=search).
type SearchEngine struct {
	Platform        string   `json:"platform"`
	EngineID        string   `json:"engineId"`
	DisplayName     string   `json:"displayName"`
	Priority        int      `json:"priority"`
	Enabled         bool     `json:"enabled"`
	QuotaLabel      string   `json:"quotaLabel"`
	CreditsPerQuery *float64 `json:"creditsPerQuery"`
	Features        *struct {
		News        *bool `json:"news"`
		Answer      *bool `json:"answer"`
		FullContent *bool `json:"fullContent"`
	} `json:"features"`
	PremiumSince string `json:"premiumSince"`
}

// DecisionModel is the decision-model registry (media_models modality=decision).
type DecisionModel struct {
	Platform      string `json:"platform"`
	ModelID       string `json:"modelId"`
	DisplayName   string `json:"displayName"`
	Priority      int    `json:"priority"`
	Enabled       bool   `json:"enabled"`
	QuotaLabel    string `json:"quotaLabel"`
	ContextWindow *int   `json:"contextWindow"`
	PremiumSince  string `json:"premiumSince"`
}

// Quirk is a reusable behavioural note applied by selector.
type Quirk struct {
	Slug     string          `json:"slug"`
	Title    string          `json:"title"`
	Body     string          `json:"body"`
	Severity string          `json:"severity"` // blocker | warning | info
	Targets  []QuirkSelector `json:"targets"`
}

// QuirkSelector is one selector; a nil/empty field is a wildcard.
type QuirkSelector struct {
	Platform  *string `json:"platform"`
	ModelGlob *string `json:"modelGlob"`
}

// Document is a full signed catalog document.
type Document struct {
	Version             string               `json:"version"`
	GeneratedAt         string               `json:"generatedAt"`
	Tier                string               `json:"tier"` // live | monthly
	Models              []Model              `json:"models"`
	Embeddings          []Embedding          `json:"embeddings"`
	TranscriptionModels []TranscriptionModel `json:"transcriptionModels"`
	VideoModels         []VideoModel         `json:"videoModels"`
	SearchEngines       []SearchEngine       `json:"searchEngines"`
	DecisionModels      []DecisionModel      `json:"decisionModels"`
	ManagedPlatforms    []string             `json:"managedPlatforms"`
	Quirks              []Quirk              `json:"quirks"`
}

// IsChat reports whether a Model routes to the chat `models` table.
func (m Model) IsChat() bool {
	mod := m.Modality
	return mod == "" || mod == "text"
}

// MediaModality returns the media_models modality for a routed Model, or "" when
// it is not a media row.
func (m Model) MediaModality() string {
	switch m.Modality {
	case "image", "audio":
		return m.Modality
	default:
		return ""
	}
}
