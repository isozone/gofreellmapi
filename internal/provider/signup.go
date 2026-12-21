package provider

// signupURLs maps a platform to where an operator registers / creates an API key.
// Only well-known, stable console URLs are listed; unknown platforms return "" so
// the UI shows no link rather than a guessed (possibly wrong) one.
var signupURLs = map[string]string{
	"openrouter":  "https://openrouter.ai/settings/keys",
	"groq":        "https://console.groq.com/keys",
	"cloudflare":  "https://dash.cloudflare.com/",
	"aihorde":     "https://aihorde.net/register",
	"zhipu":       "https://open.bigmodel.cn/usercenter/apikeys",
	"modelscope":  "https://modelscope.cn/my/myaccesstoken",
	"deepseek":    "https://platform.deepseek.com/api_keys",
	"siliconflow": "https://cloud.siliconflow.cn/account/ak",
	"together":    "https://api.together.xyz/settings/api-keys",
	"fireworks":   "https://app.fireworks.ai/settings/users/api-keys",
	"xai":         "https://console.x.ai/",
	"moonshot":    "https://platform.moonshot.cn/console/api-keys",
	"minimax":     "https://platform.minimaxi.com/",
	"cohere":      "https://dashboard.cohere.com/api-keys",
	"mistral":     "https://console.mistral.ai/api-keys",
	"google":      "https://aistudio.google.com/apikey",
	"gemini":      "https://aistudio.google.com/apikey",
	"anthropic":   "https://console.anthropic.com/settings/keys",
	"openai":      "https://platform.openai.com/api-keys",
	"nvidia":      "https://build.nvidia.com/",
	"parallel":    "https://parallel.ai/",
	"kilo":        "https://kilo.ai/",
	"ovh":         "https://cloud.ovh.com/",
	"perplexity":  "https://www.perplexity.ai/settings/api",
	"gitee":       "https://ai.gitee.com/dashboard/settings/openapi/key",
	"longcat":     "https://longcat.chat/platform/api_keys",
	"stepfun":     "https://platform.stepfun.com/interface-key",
	"volcengine":  "https://console.volcengine.com/ark/region:ark+cn-beijing/apiKey",
	"baichuan":    "https://platform.baichuan-ai.com/apiKey",
	"senseaudio":  "https://platform.sensenova.cn/api-key",
	"spark":       "https://console.xfyun.cn/services/bm3",
	"tavily":      "https://app.tavily.com/home",
	"exa":         "https://dashboard.exa.ai/api-keys",
	"firecrawl":   "https://www.firecrawl.dev/app/api-keys",
	"brave":       "https://api-dashboard.search.brave.com/app/keys",
	"linkup":      "https://app.linkup.so/api-keys", "moondream": "https://moondream.ai/c/cloud/api-keys", "typhoon": "https://opentyphoon.ai", "requesty": "https://app.requesty.ai/api-keys", "agnes": "https://agnes-ai.com",
}

// SignupURL returns the console/registration page for a platform, if known.
func SignupURL(platform string) string { return signupURLs[platform] }

// Homepage derives a best-effort official site from a platform's known API base
// (strips api/router/app/apihub subdomains + path). Used as a "go register" link
// fallback when no curated console URL exists — it points at the domain, not a
// guessed deep path, so it is safe rather than wrong.
func Homepage(platform string) string {
	if h, ok := siteHome[platform]; ok {
		return h
	}
	e, ok := Known[platform]
	if !ok || e.URL == "" {
		return ""
	}
	host := e.URL
	if i := indexAny(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	if i := indexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	// strip common api subdomain prefixes
	for _, pre := range []string{"api.", "apihub.", "router.", "app.", "open.", "gateway.", "developers.", "developer."} {
		if len(host) > len(pre) && host[:len(pre)] == pre {
			host = host[len(pre):]
			break
		}
	}
	if host == "" {
		return ""
	}
	return "https://" + host
}

func indexAny(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// siteHome maps platforms (mostly bespoke gateways not in Known) to their official
// homepage for the "go register" link. Derived from the providers' documented API hosts.
var siteHome = map[string]string{
	"aclide":         "https://aclide.com",
	"blaze":          "https://blazeapi.org",
	"blockrun":       "https://blockrun.ai",
	"clod":           "https://clod.io",
	"dreamprompting": "https://dreamprompting.com",
	"freeinference":  "https://freeinference.org",
	"freemodel":      "https://freemodel.in",
	"gizmo":          "https://gizmoplatforms.com",
	"jamai":          "https://jamaibase.com",
	"kenari":         "https://kenari.id",
	"kiosapi":        "https://kiosapi.id",
	"llmtr":          "https://llmtr.com",
	"logfare":        "https://logfare.ai",
	"meldport":       "https://meldport.com",
	"nabh":           "https://nabh.cloud",
	"router9":        "https://router9.com",
	"septor":         "https://septorlabs.com",
	"silvr":          "https://silvrai.net",
	"simplellm":      "https://simplellm.eu",
	"waterfall":      "https://getwaterfall.org",
	"zro":            "https://moonmath.ai",
	"novai":          "https://aiapi-pro.com",
}
