package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/withholm/dolly-cli/graph"
)

// The site shows the same reference as the portal: the file is what GET /_dolly/api of a fresh server answers.
func TestData_IsWhatThePortalReads(t *testing.T) {
	srv := graph.New(graph.NewMemory(graph.Options{Users: 10, Seed: 1}), graph.ServerOptions{})
	rec := httptest.NewRecorder()
	srv.AdminHandler().ServeHTTP(rec, httptest.NewRequest("GET", "/api", nil)) // the routes of /_dolly/, with no host check
	if rec.Code != 200 {
		t.Fatalf("api: %d %s", rec.Code, rec.Body)
	}
	var fromRoute map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &fromRoute); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "site", "api.json")
	if err := write(path, "v9.9.9"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fromFile map[string]any
	if err := json.Unmarshal(b, &fromFile); err != nil {
		t.Fatal(err)
	}
	if fromFile["version"] != "v9.9.9" {
		t.Errorf("version: %v", fromFile["version"])
	}
	delete(fromFile, "version")
	// the examples differ on purpose: the portal fills them from its data, the site with values of the real Graph
	if forms, _ := json.Marshal(fromFile["filterForms"]); !strings.Contains(string(forms), "contoso.com") || strings.Contains(string(forms), "{department}") {
		t.Errorf("the examples of the site: %s", forms)
	}
	// and the text of a page ({domain} in the advanced query of the query options)
	if pages, _ := json.Marshal(fromFile["pages"]); !strings.Contains(string(pages), "@contoso.com") || strings.Contains(string(pages), "{domain}") {
		t.Errorf("the pages of the site: the domain is not filled")
	}
	for _, k := range []string{"filterForms", "searchForm", "pages"} {
		delete(fromFile, k)
		delete(fromRoute, k)
	}
	// so do the examples of the calls: the portal puts the ids of its objects in them, the site keeps {group-id}
	for _, m := range []map[string]any{fromFile, fromRoute} {
		for _, e := range m["endpoints"].([]any) {
			if notes, ok := e.(map[string]any)["notes"].(map[string]any); ok {
				delete(notes, "example")
			}
		}
	}
	if !reflect.DeepEqual(fromFile, fromRoute) {
		t.Error("the file is not what the portal reads from GET /_dolly/api")
	}
	if eps, _ := fromFile["endpoints"].([]any); len(eps) < 50 {
		t.Errorf("endpoints: %d", len(eps))
	}
	if u, _ := fromFile["unsupported"].([]any); u == nil || len(u) != 0 {
		t.Errorf("unsupported: %v", fromFile["unsupported"])
	}
}
