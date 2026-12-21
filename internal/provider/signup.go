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
	"linkup":      "https://app.linkup.so/api-keys",
}

// SignupURL returns the console/registration page for a platform, if known.
func SignupURL(platform string) string { return signupURLs[platform] }
