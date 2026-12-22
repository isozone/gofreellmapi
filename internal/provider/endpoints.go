package provider

// Known is the curated table of OpenAI-compatible platforms the upstream
// llmfree catalog ships with a fixed public base URL. Keyless=true means the
// endpoint serves free models without an API key, so buildRegistry can route a
// catalog model on that platform with an empty credential.
//
// Seeded from the live Node registry (openai-compat providers). Bespoke providers
// (google, aihorde, electronhub, inferbase, aclide, daily-gateways, ...) are NOT
// here — each needs a dedicated adapter (tracked in ROADMAP P5).
type Endpoint struct {
	URL     string
	Keyless bool
}

// Known maps platform -> endpoint. The URL already includes the API version
// prefix (…/v1), matching how the adapter appends /chat/completions.
var Known = map[string]Endpoint{
	"groq":        {"https://api.groq.com/openai/v1", false},
	"cerebras":    {"https://api.cerebras.ai/v1", false},
	"bai":         {"https://api.b.ai/v1", false},
	"anyapi":      {"https://api.anyapi.ai/v1", false},
	"powertokens": {"https://api.powertokens.ai/v1", false},
	"cheapllm":    {"https://cheapllm.shop/v1", false},
	"tokenreply":  {"https://api.tokenreply.com/v1", false},
	"radeon":      {"https://developer.amd.com.cn/radeon/api/v1", false},
	"nvidia":      {"https://integrate.api.nvidia.com/v1", false},
	"mistral":     {"https://api.mistral.ai/v1", false},
	"openrouter":  {"https://openrouter.ai/api/v1", false},
	"huggingface": {"https://router.huggingface.co/v1", false},
	"ollama":      {"https://ollama.com/v1", false},
	"kilo":        {"https://api.kilo.ai/api/gateway/v1", true},
	"llm7":        {"https://api.llm7.io/v1", false},
	"opencode":    {"https://opencode.ai/zen/v1", false},
	"ovh":         {"https://oai.endpoints.kepler.ai.cloud.ovh.net/v1", false},
	"agnes":       {"https://apihub.agnes-ai.com/v1", false},
	"reka":        {"https://api.reka.ai/v1", false},
	"siliconflow": {"https://api.siliconflow.com/v1", false},
	"routeway":    {"https://api.routeway.ai/v1", false},
	"bazaarlink":  {"https://bazaarlink.ai/api/v1", false},
	"ainative":    {"https://api.ainative.studio/api/v1", false},
	"aion":        {"https://api.aionlabs.ai/v1", false},
	"requesty":    {"https://router.requesty.ai/v1", false},
	"navy":        {"https://api.navy/v1", false},
	"nara":        {"https://router.bynara.id/v1", false},
	"sealion":     {"https://api.sea-lion.ai/v1", false},
	"orcarouter":  {"https://api.orcarouter.ai/v1", false},
	"unorouter":   {"https://api.unorouter.com/v1", false},
	"xkiro":       {"https://api.xkiro.com/v1", false},
	"qianfan":     {"https://qianfan.baidubce.com/v2", false},
	"volcengine":  {"https://ark.cn-beijing.volces.com/api/v3", false},
	"longcat":     {"https://api.longcat.chat/openai/v1", false},
	"xfyun":       {"https://spark-api-open.xf-yun.com/v1", false},
	// AI Horde exposes an OpenAI-compatible LLM proxy; the registered key is
	// forwarded verbatim as bearer (anonymous would use a sentinel key). Minor
	// proxy quirks (floor max_tokens, no upstream streaming) are not enforced
	// here; core non-stream chat works.
	"aihorde": {"https://oai.aihorde.net/v1", false},
	// OpenAI-compat free-tier platforms that the Node build models as subclasses
	// of OpenAICompatProvider with a fixed base + Bearer key. They require the
	// user's own (free) account key, so keyless=false; adding a key makes their
	// catalog models route through the generic adapter.
	"electronhub":  {"https://api.electronhub.ai/v1", false},
	"inferbase":    {"https://api.inferbase.ai/v1", false},
	"pollinations": {"https://gen.pollinations.ai/v1", false},
	"meganova":     {"https://api.meganova.ai/v1", false},
	"voidai":       {"https://api.voidai.app/v1", false},
	"munito":       {"https://api.munito.ai/inference/v1", false},
	// Additional plain-Bearer OpenAI-compat providers from the Node registry
	// (their adapters only override validateKey / quirks, not the chat request),
	// so they route through the generic adapter once the operator adds a key.
	"beatapi":        {"https://api.beatapi.io/v1", false},
	"experiential":   {"https://api.experientiallabs.ai/v1", false},
	"iteracompute":   {"https://api.iteracompute.com/v1", false},
	"llmkiwi":        {"https://api.llm.kiwi/v1", false},
	"plugsky":        {"https://plugsky.com/v1", false},
	"modelscope":     {"https://api-inference.modelscope.cn/v1", false},
	"zhipu":          {"https://open.bigmodel.cn/api/paas/v4", false},
	"airforce":       {"https://api.airforce/v1", false},
	"apinex":         {"https://api.apinex.bond/v1", false},
	"blaze":          {"https://api.blazeapi.org/paid/v1", false},
	"blockrun":       {"https://api.blockrun.ai/v1", false},
	"clod":           {"https://api.clod.io/v1", false},
	"dreamprompting": {"https://dreamprompting.com/api/v1", false},
	"freeinference":  {"https://freeinference.org/v1", false},
	"freemodel":      {"https://freemodel.in/v1", false},
	"gizmo":          {"https://api.gizmoplatforms.com/api/v1", false},
	"kenari":         {"https://kenari.id/v1", false},
	"kiosapi":        {"https://api.kiosapi.id/v1", false},
	"llmtr":          {"https://llmtr.com/v1", false},
	"logfare":        {"https://logfare.ai/v1", false},
	"lucidity":       {"https://composite.lucidity.sh/v1", false},
	"meldport":       {"https://api.meldport.com/v1", false},
	"nabh":           {"https://api.nabh.cloud/v1", false},
	"novai":          {"https://aiapi-pro.com/v1", false},
	"nutrient":       {"https://api.nutrient.io/ai/v1", false},
	"onomeo":         {"https://onomeo.com/v1", false},
	"router9":        {"https://api.router9.com/v1", false},
	"septor":         {"https://api.septorlabs.com/v1", false},
	"silvr":          {"https://api.silvrai.net/v1", false},
	"simplellm":      {"https://api.simplellm.eu/v1", false},
	"speka":          {"https://speka.me/v1", false},
	"typhoon":        {"https://api.opentyphoon.ai/v1", false},
	"waterfall":      {"https://api.getwaterfall.org/v1", false},
	"zro":            {"https://zro.moonmath.ai/v1", false},
	"cohere":         {"https://api.cohere.ai/compatibility/v1", false},
	"moondream":      {"https://api.moondream.ai/v1", false},
	"freetts":        {"https://freetts.com/v1", false},
	"speechify":      {"https://api.speechify.ai/v1", false},
}

// IsKeyless reports whether a platform has a known no-key endpoint.
func IsKeyless(platform string) bool {
	e, ok := Known[platform]
	return ok && e.Keyless
}

// ResolveEndpoint computes the effective base URL + bearer credential for a
// platform given the stored provider/key base and key. Handles cloudflare's
// account-scoped OpenAI-compat endpoint. Returns base=="" when unroutable.
func ResolveEndpoint(platform, providerBase, keyBase, key string) (base, cred string) {
	base = keyBase
	if base == "" {
		base = providerBase
	}
	if base == "" {
		if e, ok := Known[platform]; ok {
			base = e.URL
		}
	}
	cred = key
	if platform == "cloudflare" {
		for i := 0; i < len(key); i++ {
			if key[i] == ':' {
				acc, tok := key[:i], key[i+1:]
				if acc != "" {
					return "https://api.cloudflare.com/client/v4/accounts/" + acc + "/ai/v1", tok
				}
				break
			}
		}
	}
	return base, cred
}
