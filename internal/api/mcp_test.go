package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func mcpRPC(t *testing.T, url, tok string, body map[string]any) map[string]any {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", url, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("status %d: %s", resp.StatusCode, raw)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("bad json: %s", raw)
	}
	return out
}

func TestMCP(t *testing.T) {
	ts, _, tok := newChatServer(t)
	u := ts.URL + "/mcp"

	// initialize
	ini := mcpRPC(t, u, tok, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}}})
	res, _ := ini["result"].(map[string]any)
	if res["protocolVersion"] == nil || res["serverInfo"] == nil {
		t.Fatalf("initialize: %+v", ini)
	}
	// tools/list
	lst := mcpRPC(t, u, tok, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	tools := lst["result"].(map[string]any)["tools"].([]any)
	names := map[string]bool{}
	for _, x := range tools {
		names[x.(map[string]any)["name"].(string)] = true
	}
	for _, want := range []string{"web_search", "chat", "list_models"} {
		if !names[want] {
			t.Fatalf("missing tool %q", want)
		}
	}
	// tools/call list_models
	call := mcpRPC(t, u, tok, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{"name": "list_models", "arguments": map[string]any{}}})
	txt := call["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(txt, "gpt-x") {
		t.Fatalf("list_models text: %q", txt)
	}
	// tools/call chat
	cc := mcpRPC(t, u, tok, map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": map[string]any{"name": "chat", "arguments": map[string]any{"model": "gpt-x", "prompt": "hi"}}})
	chatTxt := cc["result"].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if chatTxt != "Hello world" {
		t.Fatalf("chat text: %q", chatTxt)
	}
	// notifications/initialized -> 202 (no body). Use raw here.
	req, _ := http.NewRequest("POST", u, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 202 {
		t.Fatalf("initialized notify = %d", resp.StatusCode)
	}
	// unknown method
	unk := mcpRPC(t, u, tok, map[string]any{"jsonrpc": "2.0", "id": 5, "method": "bogus"})
	if unk["error"] == nil {
		t.Fatalf("expected error for unknown method: %+v", unk)
	}
}

func TestMCPNoAuth(t *testing.T) {
	ts, _, _ := newChatServer(t)
	resp, _ := http.Post(ts.URL+"/mcp", "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	if resp != nil {
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("no-auth mcp = %d", resp.StatusCode)
		}
	}
}
