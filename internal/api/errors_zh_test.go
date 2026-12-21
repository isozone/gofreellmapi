package api

import (
	"strings"
	"testing"
)

func TestZHErrorText(t *testing.T) {
	cases := map[string]string{
		"Invalid email or password":                                 "邮箱或密码错误",
		"invalid or missing bearer token":                           "鉴权令牌无效或缺失",
		"no providers available for model (all benched or unknown)": "没有可用的模型提供方（可能已被屏蔽、停用、超额、下架，或该模型名未知）",
		"platform and api_key are required":                         "platform 与 api_key 为必填项",
		"password must be at least 8 characters":                    "密码至少需 8 位",
	}
	for in, want := range cases {
		if got := zhErrorText(in); got != want {
			t.Fatalf("zhErrorText(%q)=%q want %q", in, got, want)
		}
	}
	// dynamic: Chinese headline + kept detail
	dyn := zhErrorText(`all providers failed: Post "https://api.openai.com/v1/chat/completions": context deadline exceeded`)
	if !strings.HasPrefix(dyn, "所有模型提供方均调用失败") || !strings.Contains(dyn, "上游详情") {
		t.Fatalf("dynamic all-providers mapping wrong: %q", dyn)
	}
	// upstream status error keeps a Chinese lead + tail
	up := zhErrorText("agnes chat upstream 404: {\"error\":{\"code\":\"model_not_found\"}}")
	if !strings.HasPrefix(up, "模型不可用或不存在") {
		t.Fatalf("model_not_found mapping wrong: %q", up)
	}
	// unknown passthrough unchanged (admin dynamic errors)
	if zhErrorText("totally unknown xyz") != "totally unknown xyz" {
		t.Fatal("unknown should pass through")
	}
}
