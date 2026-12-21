package api

import (
	"regexp"
	"strings"
)

// zhErrorText turns a user-facing error message into Chinese-first text. Known
// static phrases are replaced outright; dynamic upstream errors get a Chinese
// headline plus the raw reason as a labelled "（上游详情：…）" tail, so operators
// keep the technical signal without a bare English code being shown to users.
func zhErrorText(msg string) string {
	if strings.TrimSpace(msg) == "" {
		return msg
	}
	low := strings.ToLower(msg)

	// exact / prefix statics
	if zh, ok := staticErrors[low]; ok {
		return zh
	}
	for p, zh := range prefixErrors {
		if strings.HasPrefix(low, p) {
			return zh
		}
	}

	switch {
	case strings.Contains(low, "all providers failed"),
		strings.Contains(low, "all speech providers failed"),
		strings.Contains(low, "all transcription providers failed"),
		strings.Contains(low, "all embedding providers failed"),
		strings.Contains(low, "all image providers failed"),
		strings.Contains(low, "all video providers failed"):
		noun := "模型提供方"
		switch {
		case strings.Contains(low, "speech"):
			noun = "语音合成提供方"
		case strings.Contains(low, "transcription"):
			noun = "语音转写提供方"
		case strings.Contains(low, "embedding"):
			noun = "向量提供方"
		case strings.Contains(low, "image"):
			noun = "图像提供方"
		case strings.Contains(low, "video"):
			noun = "视频提供方"
		}
		return "所有" + noun + "均调用失败" + detailTail(msg, "all providers failed", "providers failed")
	case strings.Contains(low, "no providers available"):
		return "没有可用的模型提供方（可能已被屏蔽、停用、超额、下架，或该模型名未知）"
	case strings.Contains(low, "all benched"), strings.Contains(low, "over cap"), strings.Contains(low, "disabled"):
		return "该模型暂无可用路由（提供方处于冷却、超额、已下架或已停用）"
	case strings.Contains(low, "invalid or missing bearer"), strings.Contains(low, "invalid token"), strings.Contains(low, "unauthorized"):
		return "鉴权令牌无效或缺失"
	case strings.Contains(low, "invalid email or password"), strings.Contains(low, "invalid credentials"):
		return "邮箱或密码错误"
	case strings.Contains(low, "model_not_found"), strings.Contains(low, "is not available"),
		strings.Contains(low, "model not found"), strings.Contains(low, "does not exist"),
		strings.Contains(low, "not a valid model"):
		return "模型不可用或不存在" + detailTail(msg, "model", "error")
	case strings.Contains(low, "context deadline exceeded"), strings.Contains(low, "i/o timeout"), strings.Contains(low, "timeout"):
		return "上游响应超时" + detailTail(msg, "deadline", "timeout")
	case strings.Contains(low, "connection refused"):
		return "无法连接上游（连接被拒绝）"
	case strings.Contains(low, "no such host"):
		return "上游域名解析失败"
	case strings.Contains(low, "tls:") || strings.Contains(low, "x509"):
		return "与上游建立 TLS 连接失败" + detailTail(msg, "tls", "error")
	case strings.Contains(low, "unexpected eof") || strings.Contains(low, "connection reset"):
		return "与上游的连接中断"
	case strings.Contains(low, "upstream 429"), strings.Contains(low, "rate limit"), strings.Contains(low, "overloaded"):
		return "上游限流或过载，请稍后重试"
	case strings.Contains(low, "upstream 401"), strings.Contains(low, "upstream 403"), strings.Contains(low, "invalid api key"):
		return "上游拒绝了该密钥（鉴权失败）"
	case strings.Contains(low, "upstream 5"):
		return "上游服务异常" + detailTail(msg, "upstream")
	}
	return msg
}

var codeRe = regexp.MustCompile(`(upstream (\d{3})|status[ "]*\d{3}|\b\d{3}\b)`)

// detailTail extracts a short technical reason from the original message (after
// the first colon) and formats it as a Chinese-labelled suffix.
func detailTail(msg string, _ ...string) string {
	i := strings.Index(msg, ":")
	tail := strings.TrimSpace(msg)
	if i >= 0 {
		tail = strings.TrimSpace(msg[i+1:])
	}
	if tail == "" || strings.EqualFold(tail, msg) {
		return ""
	}
	if len(tail) > 160 {
		tail = tail[:160] + "…"
	}
	return "（上游详情：" + tail + "）"
}

var staticErrors = map[string]string{
	"invalid json":                      "请求 JSON 解析失败",
	"invalid json body":                 "请求 JSON 解析失败",
	"kind is required":                  "缺少参数 kind",
	"hash failed":                       "处理失败",
	"platform and api_key are required": "platform 与 api_key 为必填项",
	"platform is required":              "缺少参数 platform",
	"api_key is required":               "缺少参数 api_key",
	"model_id is required":              "缺少参数 model_id",
	"model is required":                 "缺少参数 model",
	"enabled is required":               "缺少参数 enabled",
	"query is required":                 "缺少参数 query",
	"prompt is required":                "缺少参数 prompt",
	"input is required":                 "缺少参数 input",
	"messages are required":             "缺少 messages",
	"email is required":                 "缺少邮箱",
	"file is required":                  "请上传文件",
	"model not found":                   "模型不存在",
	"key not found":                     "密钥不存在",
	"provider not found":                "提供方不存在",
	"source not found":                  "来源不存在",
	"not found":                         "资源不存在",
	"unauthorized":                      "未授权",
	"forbidden":                         "无权限",
	"method not allowed":                "请求方法不被允许",
	"internal error":                    "服务内部错误",
	"upstream not configured":           "上游未配置",
}

var prefixErrors = map[string]string{
	"valid email and a password of at least 8 characters are required": "请填写有效邮箱，且密码至少 8 位",
	"password must be at least 8 characters":                           "密码至少需 8 位",
	"invalid or expired reset code":                                    "重置码无效或已过期",
	"setup already complete":                                           "初始化已完成，无法重复进行",
	"no model provided":                                                "未指定模型",
}
