package search

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParallelSearch(t *testing.T) {
	var gotKey string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-api-key")
		io.WriteString(w, `{"results":[{"title":"T1","url":"u1","excerpts":["a","b"]},{"title":"","url":"u2"}]}`)
	}))
	defer up.Close()
	old := parallelBase
	parallelBase = up.URL + "/v1"
	defer func() { parallelBase = old }()

	cl := NewClient()
	resp, err := cl.Run(context.Background(), "q", 5, []Engine{{Platform: "parallel", Key: "pk"}})
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "pk" {
		t.Fatalf("x-api-key=%q", gotKey)
	}
	if len(resp.Results) != 2 || resp.Results[0].Content != "a … b" || resp.Results[1].Title != "u2" {
		t.Fatalf("hits: %+v", resp.Results)
	}
}

func TestKeenableSearchAnonUsesPublic(t *testing.T) {
	var gotPath string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		io.WriteString(w, `{"results":[{"title":"K","url":"ku","snippet":"s","score":3}]}`)
	}))
	defer up.Close()
	old := keenableBase
	keenableBase = up.URL + "/v1"
	defer func() { keenableBase = old }()

	cl := NewClient()
	resp, err := cl.Run(context.Background(), "q", 5, []Engine{{Platform: "keenable", Key: ""}})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/search/public" {
		t.Fatalf("anonymous path=%q want /v1/search/public", gotPath)
	}
	if len(resp.Results) != 1 || resp.Results[0].Content != "s" || resp.Results[0].Score == nil || *resp.Results[0].Score != 3 {
		t.Fatalf("hits: %+v", resp.Results)
	}
	b, _ := json.Marshal(resp)
	if len(b) == 0 {
		t.Fatal("no json")
	}
}

func TestRunTriesNextOnFailure(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Api-Key") == "k" { // keenable engine fails
			w.WriteHeader(500)
			return
		}
		io.WriteString(w, `{"results":[{"title":"from-parallel","url":"u","excerpts":["x"]}]}`)
	}))
	defer up.Close()
	oK, oP := keenableBase, parallelBase
	keenableBase, parallelBase = up.URL+"/v1", up.URL+"/v1"
	defer func() { keenableBase, parallelBase = oK, oP }()

	cl := NewClient()
	resp, err := cl.Run(context.Background(), "q", 5, []Engine{{Platform: "keenable", Key: "k"}, {Platform: "parallel", Key: "p"}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Engine != "parallel" || resp.Results[0].Title != "from-parallel" {
		t.Fatalf("should have fallen over to parallel: %+v", resp)
	}
}

func TestParallelMCPAnonymous(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inner := `{"results":[{"title":"MCP hit","url":"mu","excerpts":["z"]}]}`
		// escape as JSON string inside result.content[0].text
		_ = inner
		io.WriteString(w, `{"result":{"content":[{"type":"text","text":"{\"results\":[{\"title\":\"MCP hit\",\"url\":\"mu\",\"excerpts\":[\"z\"]}]}"}],"isError":false}}`)
	}))
	defer up.Close()
	old := parallelMCPURL
	parallelMCPURL = up.URL
	defer func() { parallelMCPURL = old }()

	cl := NewClient()
	resp, err := cl.Run(context.Background(), "q", 5, []Engine{{Platform: "parallel", Key: "no-key"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 1 || resp.Results[0].Title != "MCP hit" || resp.Results[0].Content != "z" {
		t.Fatalf("mcp hits: %+v", resp.Results)
	}
}

func TestTavilyAndBrave(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/search": // tavily
			if r.Header.Get("Authorization") != "Bearer tvk" {
				t.Fatalf("tavily auth %q", r.Header.Get("Authorization"))
			}
			io.WriteString(w, `{"results":[{"title":"TT","url":"tu","content":"tc","score":1}]}`)
		case r.URL.Path == "/web/search": // brave
			if r.Header.Get("X-Subscription-Token") != "bk" {
				t.Fatalf("brave token %q", r.Header.Get("X-Subscription-Token"))
			}
			io.WriteString(w, `{"web":{"results":[{"title":"BT","url":"bu","description":"bd"}]}}`)
		}
	}))
	defer up.Close()
	otv, obr := tavilyBase, braveBase
	tavilyBase, braveBase = up.URL, up.URL
	defer func() { tavilyBase, braveBase = otv, obr }()

	cl := NewClient()
	r1, err := cl.Run(context.Background(), "q", 5, []Engine{{Platform: "tavily", Key: "tvk"}})
	if err != nil || r1.Results[0].Title != "TT" || r1.Results[0].Content != "tc" {
		t.Fatalf("tavily: %+v err=%v", r1, err)
	}
	r2, err := cl.Run(context.Background(), "q", 5, []Engine{{Platform: "brave", Key: "bk"}})
	if err != nil || r2.Results[0].Title != "BT" || r2.Results[0].Content != "bd" {
		t.Fatalf("brave: %+v err=%v", r2, err)
	}
}
