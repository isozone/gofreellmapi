package catalog

import (
	"encoding/json"
	"sort"
	"strings"

	"gofreellmapi/internal/store"
)

// SourceDoc binds a fetched document to the catalog source it came from.
type SourceDoc struct {
	SourceID int64
	Priority int
	Doc      *Document
	Raw      []byte
}

// MergeCounts reports what a union merge did.
type MergeCounts struct {
	Inserted, Updated, Removed, SkippedUser, Lifted, Quirks int
}

// key helper
func k(parts ...interface{}) string {
	b := ""
	for i, p := range parts {
		if i > 0 {
			b += ":"
		}
		switch v := p.(type) {
		case string:
			b += v
		case int:
			b += itoa(v)
		}
	}
	return b
}
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var d []byte
	for n > 0 {
		d = append([]byte{byte('0' + n%10)}, d...)
		n /= 10
	}
	if neg {
		return "-" + string(d)
	}
	return string(d)
}

// Merge applies the union of multiple verified sources in one transaction,
// higher priority (lower number) first: a (platform,model) claimed by a
// higher-priority source is not overwritten by a lower one, operator-created
// rows (source='user') always win, and tombstones suppress catalog rows.
// Catalog-owned rows absent from the whole union are pruned.
func Merge(st *store.Store, docs []SourceDoc) (*MergeCounts, error) {
	tb, tErr := st.TombstoneSet()
	if tErr != nil {
		return nil, tErr
	}
	isTB := func(kind, platform, modelID string) bool { return tb[kind+":"+platform+":"+modelID] }
	ordered := make([]SourceDoc, len(docs))
	copy(ordered, docs)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Priority < ordered[j].Priority })

	c := &MergeCounts{}
	tx, err := st.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	chatKeep := map[string]bool{}
	mediaKeep := map[string]bool{}
	embedKeep := map[string]bool{}
	claimedChat := map[string]bool{}
	claimedMedia := map[string]bool{}
	claimedEmbed := map[string]bool{}

	claim := func(claimed map[string]bool, key string) bool {
		if claimed[key] {
			return false // already claimed by a higher-priority source
		}
		claimed[key] = true
		return true
	}

	for _, sd := range ordered {
		d := sd.Doc
		// Chat + media models share the models list, routed by modality.
		for _, m := range d.Models {
			if mod := m.MediaModality(); mod != "" {
				key := k(m.Platform, m.ModelID, mod)
				if !isTB("media", m.Platform, m.ModelID) {
					mediaKeep[key] = true
				}
				if isTB("media", m.Platform, m.ModelID) || !claim(claimedMedia, key) {
					continue
				}
				meta := ""
				if m.RequestStyle != nil {
					meta = `{"requestStyle":` + jsonStr(*m.RequestStyle) + `}`
				}
				status, uerr := st.UpsertMedia(tx, store.MediaRow{
					Platform: m.Platform, ModelID: m.ModelID, DisplayName: m.DisplayName,
					Modality: mod, Priority: m.IntelligenceRank, Enabled: m.Enabled,
					QuotaLabel: m.MediaNote, MetaJSON: meta, CatalogSourceID: sd.SourceID,
				})
				if uerr != nil {
					err = uerr
					return nil, err
				}
				countStatus(c, status)
				continue
			}
			if !m.IsChat() {
				continue
			}
			key := k(m.Platform, m.ModelID)
			if !isTB("chat", m.Platform, m.ModelID) {
				chatKeep[key] = true
			}
			if isTB("chat", m.Platform, m.ModelID) || !claim(claimedChat, key) {
				continue
			}
			status, uerr := st.UpsertChatModel(tx, store.ChatModel{
				Platform: m.Platform, ModelID: m.ModelID, DisplayName: m.DisplayName,
				IntelligenceRank: m.IntelligenceRank, SpeedRank: m.SpeedRank, SizeLabel: m.SizeLabel,
				Enabled: m.Enabled, CatalogSourceID: sd.SourceID,
			})
			if uerr != nil {
				err = uerr
				return nil, err
			}
			countStatus(c, status)
		}
		// Embeddings.
		for _, e := range d.Embeddings {
			key := k(e.Platform, e.ModelID)
			if !isTB("embedding", e.Platform, e.ModelID) {
				embedKeep[key] = true
			}
			if isTB("embedding", e.Platform, e.ModelID) || !claim(claimedEmbed, key) {
				continue
			}
			status, uerr := st.UpsertEmbedding(tx, store.EmbeddingRow{
				Family: e.Family, Platform: e.Platform, ModelID: e.ModelID, DisplayName: e.DisplayName,
				Dimensions: e.Dimensions, MaxInputTokens: e.MaxInputTokens, Priority: e.Priority,
				Enabled: e.Enabled, QuotaLabel: e.QuotaLabel, CatalogSourceID: sd.SourceID,
			})
			if uerr != nil {
				err = uerr
				return nil, err
			}
			countStatus(c, status)
		}
		// Media registries that live outside the models list.
		for _, t := range d.TranscriptionModels {
			mk := k(t.Platform, t.ModelID, "transcription")
			mediaKeep[mk] = true
			if !claim(claimedMedia, mk) {
				continue
			}
			meta := ""
			if len(t.SubtitleFormats) > 0 {
				meta = `{"subtitleFormats":[` + joinJSON(t.SubtitleFormats) + `]}`
			}
			status, uerr := st.UpsertMedia(tx, store.MediaRow{
				Platform: t.Platform, ModelID: t.ModelID, DisplayName: t.DisplayName,
				Modality: "transcription", Priority: t.Priority, Enabled: t.Enabled,
				QuotaLabel: t.QuotaLabel, MetaJSON: meta, CatalogSourceID: sd.SourceID,
			})
			if uerr != nil {
				err = uerr
				return nil, err
			}
			countStatus(c, status)
		}
		for _, v := range d.VideoModels {
			mk := k(v.Platform, v.ModelID, "video")
			mediaKeep[mk] = true
			if !claim(claimedMedia, mk) {
				continue
			}
			meta := ""
			if v.ProviderModelID != "" {
				meta = `{"providerModelId":` + jsonStr(v.ProviderModelID) + `}`
			}
			status, uerr := st.UpsertMedia(tx, store.MediaRow{
				Platform: v.Platform, ModelID: v.ModelID, DisplayName: v.DisplayName,
				Modality: "video", Priority: v.Priority, Enabled: v.Enabled,
				QuotaLabel: v.QuotaLabel, MetaJSON: meta, CatalogSourceID: sd.SourceID,
			})
			if uerr != nil {
				err = uerr
				return nil, err
			}
			countStatus(c, status)
		}
		for _, se := range d.SearchEngines {
			mk := k(se.Platform, se.EngineID, "search")
			mediaKeep[mk] = true
			if !claim(claimedMedia, mk) {
				continue
			}
			meta := ""
			if se.Features != nil {
				b, _ := json.Marshal(se.Features)
				meta = string(b)
			}
			status, uerr := st.UpsertMedia(tx, store.MediaRow{
				Platform: se.Platform, ModelID: se.EngineID, DisplayName: se.DisplayName,
				Modality: "search", Priority: se.Priority, Enabled: se.Enabled,
				QuotaLabel: se.QuotaLabel, MetaJSON: meta, CatalogSourceID: sd.SourceID,
			})
			if uerr != nil {
				err = uerr
				return nil, err
			}
			countStatus(c, status)
		}
		for _, dm := range d.DecisionModels {
			mk := k(dm.Platform, dm.ModelID, "decision")
			mediaKeep[mk] = true
			if !claim(claimedMedia, mk) {
				continue
			}
			status, uerr := st.UpsertMedia(tx, store.MediaRow{
				Platform: dm.Platform, ModelID: dm.ModelID, DisplayName: dm.DisplayName,
				Modality: "decision", Priority: dm.Priority, Enabled: dm.Enabled,
				QuotaLabel: dm.QuotaLabel, MetaJSON: "", CatalogSourceID: sd.SourceID,
			})
			if uerr != nil {
				err = uerr
				return nil, err
			}
			countStatus(c, status)
		}
		// Quirks (catalog-owned; last source to define a slug wins its targets).
		for _, q := range d.Quirks {
			targets := make([][2]*string, len(q.Targets))
			for i, t := range q.Targets {
				targets[i] = [2]*string{t.Platform, t.ModelGlob}
			}
			if _, uerr := st.UpsertQuirk(tx, q.Slug, q.Title, q.Body, q.Severity, targets); uerr != nil {
				err = uerr
				return nil, err
			}
			c.Quirks++
		}
	}

	rem, err := st.PruneChat(tx, chatKeep)
	if err != nil {
		return nil, err
	}
	c.Removed += rem
	if rem, err := st.PruneMedia(tx, mediaKeep); err != nil {
		return nil, err
	} else {
		c.Removed += rem
	}
	if rem, err := st.PruneEmbedding(tx, embedKeep); err != nil {
		return nil, err
	} else {
		c.Removed += rem
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	// A catalog that still lists an upstream-retired model lifts the retirement.
	for key := range claimedChat {
		i := strings.IndexByte(key, ':')
		if i <= 0 {
			continue
		}
		if lifted, lerr := st.LiftRetirement(key[:i], key[i+1:]); lerr == nil && lifted {
			c.Lifted++
		}
	}
	return c, nil
}

func countStatus(c *MergeCounts, status string) {
	switch status {
	case "inserted":
		c.Inserted++
	case "updated":
		c.Updated++
	case "skipped_user":
		c.SkippedUser++
	}
}

func jsonStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
func joinJSON(xs []string) string {
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += ","
		}
		out += jsonStr(x)
	}
	return out
}
