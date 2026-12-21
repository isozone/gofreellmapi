package decision

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func qmap() map[string]Question {
	crit := map[string]*string{"yes": nil, "no": nil}
	return map[string]Question{"q1": {Type: "choice", Instructions: json.RawMessage(`"is it ok?"`), Criteria: crit}}
}
func areq() *Request {
	return &Request{Model: "auto", State: json.RawMessage(`"the state text"`), Questions: qmap()}
}

func TestHalxChoice(t *testing.T) {
	var got map[string]any
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		io.WriteString(w, `{"model":"THX-01","answers":{"q1":{"type":"choice","choice":"yes"}},"usage":{"input_tokens":2,"output_tokens":1}}`)
	}))
	defer up.Close()
	old := halxURL
	halxURL = up.URL
	defer func() { halxURL = old }()

	resp, err := NewClient().Run(context.Background(), areq(), []Engine{{Platform: "halx", ModelID: "THX-01"}})
	if err != nil {
		t.Fatal(err)
	}
	if got["model"] != "THX-01" {
		t.Fatalf("model forwarded wrong: %v", got["model"])
	}
	if (*resp.Answers["q1"].Choice) != "yes" {
		t.Fatalf("answer: %+v", resp.Answers["q1"])
	}
}

func TestValidateRejectsWrongModel(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"model":"WRONG","answers":{"q1":{"type":"choice","choice":"yes"}}}`)
	}))
	defer up.Close()
	old := halxURL
	halxURL = up.URL
	defer func() { halxURL = old }()

	_, err := NewClient().Run(context.Background(), areq(), []Engine{{Platform: "halx", ModelID: "THX-01"}})
	if err == nil {
		t.Fatal("expected validation error on wrong model")
	}
}

func TestValidateRejectsChoiceNotInCriteria(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"model":"THX-01","answers":{"q1":{"type":"choice","choice":"maybe"}}}`)
	}))
	defer up.Close()
	old := halxURL
	halxURL = up.URL
	defer func() { halxURL = old }()

	_, err := NewClient().Run(context.Background(), areq(), []Engine{{Platform: "halx", ModelID: "THX-01"}})
	if err == nil {
		t.Fatal("expected error: choice not in criteria")
	}
}

func TestAisenseFallsBack(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/decide" { // aisense fails
			w.WriteHeader(500)
			return
		}
		io.WriteString(w, `{"model":"THX-01","answers":{"q1":{"type":"choice","choice":"no"}}}`)
	}))
	defer up.Close()
	oA, oH := aisenseURL, halxURL
	aisenseURL, halxURL = up.URL+"/decide", up.URL+"/halx"
	defer func() { aisenseURL, halxURL = oA, oH }()

	resp, err := NewClient().Run(context.Background(), areq(), []Engine{{Platform: "aisense", ModelID: "clef"}, {Platform: "halx", ModelID: "THX-01"}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Model != "THX-01" {
		t.Fatalf("should fall back to halx: %+v", resp)
	}
}

func TestCloudflareExtract(t *testing.T) {
	var gotPath, gotAuth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		io.WriteString(w, `{"success":true,"result":{"model":"clairic","answers":{"sentiment":{"type":"text","value":"positive"},"score":{"type":"number","value":0.8}},"usage":{"input_tokens":5,"output_tokens":2}}}`)
	}))
	defer up.Close()
	old := cloudflareRunBase
	cloudflareRunBase = up.URL + "/accounts/"
	defer func() { cloudflareRunBase = old }()

	req := &Request{
		State:  json.RawMessage(`"great product"`),
		Fields: map[string]Field{"sentiment": {Type: "text"}, "score": {Type: "number"}},
	}
	resp, err := NewClient().Extract(context.Background(), req, []Engine{{Platform: "cloudflare", ModelID: "@cf/cloudflare/clairic", Key: "acctX:tokY"}})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/accounts/acctX/ai/run/@cf/cloudflare/clairic" {
		t.Fatalf("path=%q", gotPath)
	}
	if gotAuth != "Bearer tokY" {
		t.Fatalf("auth=%q", gotAuth)
	}
	if resp.Answers["sentiment"].Type != "text" || resp.Answers["score"].Type != "number" {
		t.Fatalf("answers: %+v", resp.Answers)
	}
}
