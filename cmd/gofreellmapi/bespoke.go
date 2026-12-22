package main

import (
	"time"

	"gofreellmapi/internal/provider"
)

// bespokePlatforms is the set of platforms that MUST route through a
// dedicated adapter, never through the generic OpenAI-compat path. They are
// media/voice/embedding-only gateways whose chat/stream is intentionally
// unsupported; the registry still needs a concrete adapter instance so the
// media capability interfaces (Speaker/Transcriber/Embedder/...) dispatch
// correctly.
var bespokePlatforms = map[string]bool{
	"jamai": true, "apify": true, "roboflow": true, "freeai": true,
	"varosity": true, "rime": true, "speechflow": true, "sttai": true,
}

// newBespoke returns a dedicated adapter for a bespoke platform. The bool
// result reports whether the platform is bespoke (caller routes it).
func newBespoke(platform, modelID, base, cred string, to time.Duration, keyID int64) (provider.Provider, bool) {
	if !bespokePlatforms[platform] {
		return nil, false
	}
	switch platform {
	case "jamai":
		if p, err := provider.NewJamai(platform, modelID, cred, to); err == nil {
			return p.WithKeyID(keyID), true
		}
		return nil, true // bespoke but credential is not proj_xxx:jamai_pat_xxx; still not OAI-compat
	case "apify":
		return provider.NewApify(platform, modelID, cred, to).WithKeyID(keyID), true
	case "roboflow":
		return provider.NewRoboflow(platform, modelID, cred, to).WithKeyID(keyID), true
	case "freeai":
		return provider.NewFreeAi(platform, modelID, cred, to).WithKeyID(keyID), true
	case "varosity":
		return provider.NewVarosity(platform, modelID, cred, to).WithKeyID(keyID), true
	case "rime":
		return provider.NewRime(platform, modelID, cred, to).WithKeyID(keyID), true
	case "speechflow":
		return provider.NewSpeechFlow(platform, modelID, cred, to).WithKeyID(keyID), true
	case "sttai":
		return provider.NewSttAi(platform, modelID, cred, to).WithKeyID(keyID), true
	}
	return nil, false
}

