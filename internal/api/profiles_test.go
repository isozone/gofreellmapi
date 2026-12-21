package api

import (
	"encoding/json"
	"strings"
	"testing"

	"gofreellmapi/internal/auth"
)

func TestProfilesCRUD(t *testing.T) {
	ts, st, _ := newMediaServer(t)
	const pw = "pwxyz12345"
	h, _ := auth.HashPassword(pw)
	st.AddUser("a@b.c", h)
	_, b := sessDo(t, "POST", ts.URL+"/api/login", "", `{"email":"a@b.c","password":"`+pw+`"}`)
	var lr struct{ Token string }
	json.Unmarshal(b, &lr)
	sess := lr.Token
	// add two user models to reference
	sessDo(t, "POST", ts.URL+"/api/admin/models", sess, `{"platform":"p1","model_id":"m1"}`)
	sessDo(t, "POST", ts.URL+"/api/admin/models", sess, `{"platform":"p1","model_id":"m2"}`)
	_, ab := sessDo(t, "GET", ts.URL+"/api/admin/models", sess, "")
	var am struct {
		Models []struct {
			ID      int    `json:"ID"`
			ModelID string `json:"ModelID"`
		} `json:"models"`
	}
	json.Unmarshal(ab, &am)
	if len(am.Models) < 2 {
		t.Fatalf("need 2 models: %s", ab)
	}
	ids := []int{am.Models[1].ID, am.Models[0].ID} // order m2,m1

	// create profile
	_, cb := sessDo(t, "POST", ts.URL+"/api/profiles", sess, `{"name":"team","emoji":"x"}`)
	var cr struct{ ID int64 }
	json.Unmarshal(cb, &cr)
	if cr.ID == 0 {
		t.Fatalf("profile create: %s", cb)
	}
	// set models
	idJSON, _ := json.Marshal(map[string]any{"model_ids": ids})
	_, sb := sessDo(t, "PUT", ts.URL+"/api/profiles/1/models", sess, string(idJSON))
	if !strings.Contains(string(sb), `"count":2`) {
		t.Fatalf("set models: %s", sb)
	}
	// get models -> ordered
	_, gm := sessDo(t, "GET", ts.URL+"/api/profiles/1/models", sess, "")
	var pm struct {
		Models []struct {
			ModelID  string `json:"ModelID"`
			Priority int    `json:"Priority"`
		} `json:"models"`
	}
	json.Unmarshal(gm, &pm)
	if len(pm.Models) != 2 || pm.Models[0].Priority != 0 {
		t.Fatalf("profile models order: %s", gm)
	}
	// list shows count
	_, lb := sessDo(t, "GET", ts.URL+"/api/profiles", sess, "")
	if !strings.Contains(string(lb), `"ModelCount":2`) {
		t.Fatalf("profile count: %s", lb)
	}
	// delete
	code, _ := sessDo(t, "DELETE", ts.URL+"/api/profiles/1", sess, "")
	if code != 200 {
		t.Fatalf("delete %d", code)
	}
}
