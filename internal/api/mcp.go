package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"gofreellmapi/internal/provider"
	"gofreellmapi/internal/store"
)

// MCP (Model Context Protocol) server over Streamable HTTP. Exposes the
// gateway's web_search, chat and list_models as agent tools. Guarded by the
// same unified token. Mirrors the Node build's enable_mcp surface (subset).

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}
type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

const mcpProtocol = "2025-06-18"

func mcpJoin(xs []string) string {
	out := ""
	for i, x := range xs {
		if i > 0 {
			out += "\n"
		}
		out += x
	}
	return out
}

func (s *Server) mcp(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, rpcResp{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch req.Method {
	case "initialize":
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
			"protocolVersion": mcpProtocol,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "gofreellmapi", "version": "1.0"},
		}})
	case "notifications/initialized", "notifications/cancelled":
		w.WriteHeader(http.StatusAccepted)
	case "ping":
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}})
	case "tools/list":
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": mcpTools()}})
	case "tools/call":
		s.mcpCall(w, r, req)
	default:
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found: " + req.Method}})
	}
}

func mcpTools() []map[string]any {
	return []map[string]any{
		{"name": "web_search", "description": "Search the web; returns ranked result snippets.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{
				"query":       map[string]any{"type": "string"},
				"max_results": map[string]any{"type": "integer"},
			}, "required": []string{"query"}}},
		{"name": "chat", "description": "Run a chat completion through the gateway and return the assistant text.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{
				"model":  map[string]any{"type": "string", "description": "model id or 'auto'"},
				"prompt": map[string]any{"type": "string"},
			}, "required": []string{"prompt"}}},
		{"name": "list_models", "description": "List currently routable model ids.",
			"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
	}
}

func toolResult(text string, isError bool) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isError}
}

func (s *Server) mcpCall(w http.ResponseWriter, r *http.Request, req rpcRequest) {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	_ = json.Unmarshal(req.Params, &p)
	switch p.Name {
	case "web_search":
		s.mcpSearch(w, r, req, p.Arguments)
	case "chat":
		s.mcpChat(w, r, req, p.Arguments)
	case "list_models":
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult(mcpJoin(s.reg.Models()), false)})
	default:
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown tool " + p.Name}})
	}
}

func (s *Server) mcpSearch(w http.ResponseWriter, r *http.Request, req rpcRequest, args map[string]any) {
	q, _ := args["query"].(string)
	n := 5
	if v, ok := args["max_results"].(float64); ok {
		n = int(v)
	}
	if q == "" || s.searchCl == nil {
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult("missing query or search disabled", true)})
		return
	}
	engines := s.searchEngines("")
	if len(engines) == 0 {
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult("no search engines configured", true)})
		return
	}
	start := time.Now()
	resp, err := s.searchCl.Run(r.Context(), q, n, engines)
	if err != nil {
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult("search failed: "+err.Error(), true)})
		return
	}
	_ = s.st.LogRequest(store.RequestLog{Platform: resp.Engine, ModelID: "mcp:search", Status: "ok", LatencyMS: time.Since(start).Milliseconds()})
	var b []byte
	for _, h := range resp.Results {
		b = append(b, []byte("- "+h.Title+" ("+h.URL+")\n  "+h.Content+"\n")...)
	}
	writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult(string(b), false)})
}

func (s *Server) mcpChat(w http.ResponseWriter, r *http.Request, req rpcRequest, args map[string]any) {
	prompt, _ := args["prompt"].(string)
	model, _ := args["model"].(string)
	if prompt == "" {
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult("missing prompt", true)})
		return
	}
	if model == "" {
		model = "auto"
	}
	cands := s.rt.Pick(model)
	if len(cands) == 0 {
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult("no providers for model", true)})
		return
	}
	cr := &provider.ChatRequest{Model: model, Messages: []provider.ChatMessage{{Role: "user", Content: prompt}}}
	start := time.Now()
	for _, p := range cands {
		resp, err := p.Chat(r.Context(), withModel(cr, p.ModelID()))
		if err != nil {
			s.rt.Bench(p.Platform(), 15*time.Second)
			continue
		}
		text := ""
		if len(resp.Choices) > 0 {
			text = contentToText(resp.Choices[0].Message.Content)
		}
		_ = s.st.LogRequest(store.RequestLog{Platform: p.Platform(), KeyID: p.KeyID(), ModelID: model, Status: "ok", LatencyMS: time.Since(start).Milliseconds()})
		writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult(text, false)})
		return
	}
	writeJSON(w, http.StatusOK, rpcResp{JSONRPC: "2.0", ID: req.ID, Result: toolResult(zhErrorText("all providers failed"), true)})
}
