package graph

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

// A $batch call is the envelope. Its parts are the calls: they need the permissions of their own routes, and each costs RU on its own.
func TestBatch_ThePartsAreWhatNeedsAndCostSee(t *testing.T) {
	w := Generate(Options{Users: 10, Seed: 1})
	h := New(w, ServerOptions{}).Handler()
	app := w.ListServicePrincipals()[0]["appId"].(string)
	tok := jwt(map[string]any{"appid": app, "roles": []string{"x"}})
	body := `{"requests":[{"id":"1","method":"GET","url":"/users"},{"id":"2","method":"GET","url":"/users"},{"id":"3","method":"GET","url":"/groups"}]}`
	req := httptest.NewRequest("POST", "http://127.0.0.1/v1.0/$batch", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct {
		Responses []struct {
			ID      string
			Headers map[string]string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Responses) != 3 {
		t.Fatalf("%v %s", err, rec.Body)
	}
	for _, r := range out.Responses {
		if r.Headers["x-ms-resource-unit"] == "" {
			t.Errorf("part %s has no cost", r.ID)
		}
	}
	k := kindOf(needsOf(t, h, app), "application")
	if k == nil {
		t.Fatal("no needs")
	}
	if r := rowOf(k, "GET", "/v1.0/users"); r == nil || r.Calls != 2 || r.Status != "missing" {
		t.Errorf("users: %+v", r)
	}
	if r := rowOf(k, "GET", "/v1.0/groups"); r == nil || r.Calls != 1 {
		t.Errorf("groups: %+v", r)
	}
	for _, r := range k.Rows {
		if strings.Contains(r.Path, "$batch") {
			t.Errorf("the envelope is a row: %+v", r)
		}
	}
	if k.Calls != 3 {
		t.Errorf("calls %d, want 3 (the parts)", k.Calls)
	}
}
