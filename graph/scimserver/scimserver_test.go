package scimserver

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func call(t *testing.T, ts *httptest.Server, method, path, body string) (int, Doc) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer any")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out Doc
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func newTS(t *testing.T) *httptest.Server {
	ts := httptest.NewServer(New("/scim/v2"))
	t.Cleanup(ts.Close)
	return ts
}

func TestFilters(t *testing.T) {
	d := Doc{"userName": "Ada@Acme.Example", "active": true, "age": 36.0, "name": Doc{"givenName": "Ada"},
		"emails": []any{Doc{"type": "work", "value": "ada@acme.example"}, Doc{"type": "home", "value": "ada@home.example"}}}
	for f, want := range map[string]bool{
		`userName eq "ada@acme.example"`:                     true, // the case does not matter
		`USERNAME sw "ada"`:                                  true,
		`userName co "nobody"`:                               false,
		`userName ew "example" and active eq true`:           true,
		`active eq false or name.givenName eq "Ada"`:         true,
		`not (userName eq "x")`:                              true,
		`emails.value eq "ada@home.example"`:                 true,
		`emails[type eq "work" and value co "acme"]`:         true, // a valuePath is a whole filter: it matches when it picks an element
		`emails[type eq "work" and value co "nobody"]`:       false,
		`emails[type eq "home"] and active eq true`:          true,
		`emails[type eq "work"].value eq "ada@home.example"`: false,
		`emails[type eq "home"].value ew "home.example"`:     true,
		`age gt 30 and age le 36`:                            true,
		`title pr`:                                           false,
		`name.givenName pr`:                                  true,
		`(userName eq "x" or active eq true) and age lt 5`:   false,
	} {
		p, err := ParseFilter(f)
		if want == false && err != nil {
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if got := p.Match(d); got != want {
			t.Errorf("%s = %v, want %v", f, got, want)
		}
	}
	for _, bad := range []string{``, `userName`, `userName eq`, `userName like "x"`, `userName eq "x`, `(userName eq "x"`, `userName eq x`} {
		if _, err := ParseFilter(bad); err == nil {
			t.Errorf("%q must not parse", bad)
		}
	}
}

func TestUsersCreateFindPatchDelete(t *testing.T) {
	ts := newTS(t)
	if s, out := call(t, ts, "POST", "/scim/v2/Users", `{"schemas":["`+SchemaUser+`"],"userName":"Ada","active":true,"name":{"givenName":"Ada","familyName":"L"},"emails":[{"type":"work","value":"a@x","primary":true}]}`); s != 201 || out["id"] == nil {
		t.Fatalf("create: %d %v", s, out)
	}
	if s, out := call(t, ts, "POST", "/scim/v2/Users", `{"userName":"ada"}`); s != 409 || out["scimType"] != "uniqueness" {
		t.Errorf("a second ada (the case does not matter): %d %v", s, out)
	}
	if s, out := call(t, ts, "POST", "/scim/v2/Users", `{"active":true}`); s != 400 || out["scimType"] != "invalidValue" {
		t.Errorf("no userName: %d %v", s, out)
	}
	s, list := call(t, ts, "GET", "/scim/v2/Users?filter="+url.QueryEscape(`userName eq "ADA"`), "")
	if s != 200 || list["totalResults"] != 1.0 {
		t.Fatalf("filter: %d %v", s, list)
	}
	user := list["Resources"].([]any)[0].(map[string]any)
	id := user["id"].(string)
	if meta := user["meta"].(map[string]any); meta["resourceType"] != "User" || !strings.HasSuffix(meta["location"].(string), "/scim/v2/Users/"+id) {
		t.Errorf("meta: %v", meta)
	}

	patch := `{"schemas":["` + schemaPatch + `"],"Operations":[
		{"op":"Replace","path":"active","value":false},
		{"op":"Replace","path":"title","value":"Dr"},
		{"op":"Remove","path":"name.familyName"},
		{"op":"Replace","path":"emails[type eq \"work\"].value","value":"new@x"},
		{"op":"Replace","path":"` + "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department" + `","value":"Sales"}]}`
	s, got := call(t, ts, "PATCH", "/scim/v2/Users/"+id, patch)
	if s != 200 || got["active"] != false || got["title"] != "Dr" {
		t.Fatalf("patch: %d %v", s, got)
	}
	if n := got["name"].(map[string]any); n["givenName"] != "Ada" || n["familyName"] != nil {
		t.Errorf("name: %v", n)
	}
	if e := got["emails"].([]any)[0].(map[string]any); e["value"] != "new@x" || e["type"] != "work" {
		t.Errorf("emails: %v", got["emails"])
	}
	ext := got["urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"].(map[string]any)
	if ext["department"] != "Sales" || !strings.Contains(toJSON(got["schemas"]), "enterprise") {
		t.Errorf("the extension: %v %v", ext, got["schemas"])
	}

	// no path: an object with the attributes
	if s, got = call(t, ts, "PATCH", "/scim/v2/Users/"+id, `{"Operations":[{"op":"add","value":{"displayName":"Ada L","name.givenName":"A"}}]}`); s != 200 || got["displayName"] != "Ada L" || got["name"].(map[string]any)["givenName"] != "A" {
		t.Errorf("patch without a path: %d %v", s, got)
	}
	// a failed operation keeps none of the others
	if s, _ = call(t, ts, "PATCH", "/scim/v2/Users/"+id, `{"Operations":[{"op":"Replace","path":"title","value":"X"},{"op":"Replace","path":"id","value":"y"}]}`); s != 400 {
		t.Errorf("id cannot change: %d", s)
	}
	if _, got = call(t, ts, "GET", "/scim/v2/Users/"+id, ""); got["title"] != "Dr" {
		t.Errorf("a failed patch changed the user: %v", got["title"])
	}
	if s, got = call(t, ts, "PATCH", "/scim/v2/Users/"+id, `{"Operations":[{"op":"Replace","path":"userName","value":""}]}`); s != 400 {
		t.Errorf("an empty userName: %d %v", s, got)
	}

	if s, _ := call(t, ts, "DELETE", "/scim/v2/Users/"+id, ""); s != 204 {
		t.Errorf("delete: %d", s)
	}
	if s, got := call(t, ts, "GET", "/scim/v2/Users/"+id, ""); s != 404 || got["schemas"].([]any)[0] != schemaError || got["status"] != "404" {
		t.Errorf("after delete: %d %v", s, got)
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestPatchSubAttributeOfAList_KeepsTheListAndTheOtherFields(t *testing.T) {
	d := Doc{"emails": []any{Doc{"type": "work", "value": "a@x", "primary": true}}}
	steps, err := parsePath("emails.value")
	if err != nil {
		t.Fatal(err)
	}
	if e := set(d, steps, "replace", "b@x"); e != nil {
		t.Fatal(e)
	}
	list, ok := d["emails"].([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("emails is still a list: %v", d["emails"])
	}
	if e := list[0].(Doc); e["value"] != "b@x" || e["type"] != "work" || e["primary"] != true {
		t.Errorf("element: %v", e)
	}
}

func TestGroupMembers(t *testing.T) {
	ts := newTS(t)
	_, g := call(t, ts, "POST", "/scim/v2/Groups", `{"displayName":"Team","members":[{"value":"u1"}]}`)
	id := g["id"].(string)
	call(t, ts, "PATCH", "/scim/v2/Groups/"+id, `{"Operations":[{"op":"Add","path":"members","value":[{"value":"u2"},{"value":"u1"}]}]}`)
	_, g = call(t, ts, "GET", "/scim/v2/Groups/"+id, "")
	if toJSON(g["members"]) != `[{"value":"u1"},{"value":"u2"}]` {
		t.Errorf("add keeps one of each: %v", toJSON(g["members"]))
	}
	call(t, ts, "PATCH", "/scim/v2/Groups/"+id, `{"Operations":[{"op":"Remove","path":"members[value eq \"u1\"]"}]}`)
	_, g = call(t, ts, "GET", "/scim/v2/Groups/"+id, "")
	if toJSON(g["members"]) != `[{"value":"u2"}]` {
		t.Errorf("remove of one member: %v", toJSON(g["members"]))
	}
	call(t, ts, "PATCH", "/scim/v2/Groups/"+id, `{"Operations":[{"op":"Remove","path":"members[value eq \"u2\"]"}]}`)
	if _, g = call(t, ts, "GET", "/scim/v2/Groups/"+id, ""); g["members"] != nil {
		t.Errorf("no members left: %v", g["members"])
	}
	// a group is found by its display name
	if _, l := call(t, ts, "GET", "/scim/v2/Groups?filter="+url.QueryEscape(`displayName eq "team"`), ""); l["totalResults"] != 1.0 {
		t.Errorf("find a group: %v", l)
	}
}

func TestPutPagingAndAttributes(t *testing.T) {
	ts := newTS(t)
	var first string
	for _, n := range []string{"a", "b", "c"} {
		_, u := call(t, ts, "POST", "/scim/v2/Users", `{"userName":"`+n+`","title":"t"}`)
		if first == "" {
			first = u["id"].(string)
		}
	}
	_, l := call(t, ts, "GET", "/scim/v2/Users?startIndex=2&count=1", "")
	if l["totalResults"] != 3.0 || l["itemsPerPage"] != 1.0 || l["startIndex"] != 2.0 || l["Resources"].([]any)[0].(map[string]any)["userName"] != "b" {
		t.Errorf("paging: %v", l)
	}
	if _, l = call(t, ts, "GET", "/scim/v2/Users?count=0", ""); l["totalResults"] != 3.0 || l["Resources"] != nil {
		t.Errorf("count 0 gives the total only: %v", l)
	}
	_, one := call(t, ts, "GET", "/scim/v2/Users/"+first+"?attributes=userName", "")
	if one["userName"] != "a" || one["title"] != nil || one["id"] != first {
		t.Errorf("attributes: %v", one)
	}
	s, put := call(t, ts, "PUT", "/scim/v2/Users/"+first, `{"userName":"a2"}`)
	if s != 200 || put["userName"] != "a2" || put["title"] != nil || put["id"] != first {
		t.Errorf("put replaces: %d %v", s, put)
	}
	if s, _ := call(t, ts, "PUT", "/scim/v2/Users/"+first, `{"userName":"B"}`); s != 409 {
		t.Errorf("put to a name that is used: %d", s)
	}
}

func TestAuthDiscoveryAndErrors(t *testing.T) {
	ts := newTS(t)
	for _, h := range []string{"", "Bearer", "Bearer  ", "Basic abc"} {
		req, _ := http.NewRequest("GET", ts.URL+"/scim/v2/Users", nil)
		if h != "" {
			req.Header.Set("Authorization", h)
		}
		res, _ := http.DefaultClient.Do(req)
		if res.StatusCode != 401 || res.Header.Get("WWW-Authenticate") == "" {
			t.Errorf("%q: %d", h, res.StatusCode)
		}
		res.Body.Close()
	}
	if s, c := call(t, ts, "GET", "/scim/v2/ServiceProviderConfig", ""); s != 200 || c["patch"].(map[string]any)["supported"] != true {
		t.Errorf("config: %d %v", s, c)
	}
	if s, r := call(t, ts, "GET", "/scim/v2/ResourceTypes", ""); s != 200 || r["totalResults"] != 2.0 {
		t.Errorf("types: %d %v", s, r)
	}
	if s, _ := call(t, ts, "GET", "/scim/v2/Schemas", ""); s != 200 {
		t.Errorf("schemas: %d", s)
	}
	if s, _ := call(t, ts, "GET", "/scim/v2/Widgets", ""); s != 404 {
		t.Errorf("unknown: %d", s)
	}
	if s, e := call(t, ts, "POST", "/scim/v2/Users", `not json`); s != 400 || e["scimType"] != "invalidSyntax" {
		t.Errorf("bad json: %d %v", s, e)
	}
	if s, e := call(t, ts, "GET", "/scim/v2/Users?filter="+url.QueryEscape(`userName like "x"`), ""); s != 400 || e["scimType"] != "invalidFilter" {
		t.Errorf("bad filter: %d %v", s, e)
	}
	if s, _ := call(t, ts, "DELETE", "/scim/v2/Users", ""); s != 405 {
		t.Errorf("delete of the collection: %d", s)
	}
}
