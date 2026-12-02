package graph_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type modelDoc struct {
	Name, Base, Resource string
	Required             []string
	Properties           []struct {
		Name, Type, Filter, Create string
		ReadOnly, Default, Update  bool
		NotKept                    bool
	}
	Relations []struct {
		Name, Type string
		Many       bool
		Calls      []string
	}
	Other []string
}

func readModels(t *testing.T) map[string]modelDoc {
	t.Helper()
	rec := send(defaultServer(), "GET", "/_dolly/api", "")
	var d struct{ Models []modelDoc }
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	out := map[string]modelDoc{}
	for _, m := range d.Models {
		out[m.Name] = m
	}
	return out
}

// The model explorer says what each property is for. This is the part that comes from Microsoft's description:
// the type, the links, and the kind that a model is.
func TestModels_TheUserModelHasItsPropertiesAndLinks(t *testing.T) {
	ms := readModels(t)
	u, ok := ms["user"]
	if !ok {
		t.Fatalf("models: %v", ms)
	}
	if u.Base != "directoryObject" || u.Resource != "users" {
		t.Errorf("user is a %q on %q", u.Base, u.Resource)
	}
	prop := func(name string) (p struct {
		Name, Type, Filter, Create string
		ReadOnly, Default, Update  bool
		NotKept                    bool
	}) {
		for _, p := range u.Properties {
			if p.Name == name {
				return p
			}
		}
		t.Fatalf("the user has no property %q", name)
		return
	}
	if p := prop("displayName"); p.Create != "required" || !p.Update || !p.Default || p.Filter == "" {
		t.Errorf("displayName: %+v", p)
	}
	if p := prop("id"); p.Update || p.Create != "" || !p.ReadOnly {
		t.Errorf("id is read-only: %+v", p)
	}
	if p := prop("passwordProfile"); p.Create != "required" || !p.NotKept {
		t.Errorf("passwordProfile is needed, and not kept: %+v", p)
	}
	if p := prop("jobTitle"); p.Create != "accepted" || !p.Update {
		t.Errorf("jobTitle: %+v", p)
	}
	if p := prop("createdDateTime"); p.Update || p.Create != "" {
		t.Errorf("createdDateTime is set by dollycli: %+v", p)
	}
	// a link is not a property
	for _, p := range u.Properties {
		if p.Name == "manager" || p.Name == "memberOf" {
			t.Errorf("%s is a link, not a property", p.Name)
		}
	}
	links := map[string]string{}
	for _, r := range u.Relations {
		links[r.Name] = r.Type
		if r.Name == "memberOf" && (!r.Many || !slices.Contains(r.Calls, "GET /v1.0/users/{id}/memberOf")) {
			t.Errorf("memberOf: %+v", r)
		}
		if r.Name == "manager" && (r.Many || r.Type != "directoryObject" || !slices.Contains(r.Calls, "GET /v1.0/users/{id}/manager")) {
			t.Errorf("manager: %+v", r)
		}
	}
	if links["directReports"] != "directoryObject" || links["appRoleAssignments"] != "appRoleAssignment" {
		t.Errorf("links: %v", links)
	}
	if !slices.Contains(u.Other, "calendar") {
		t.Errorf("Graph has a calendar link and dollycli does not serve it: other %v", u.Other)
	}
	for _, name := range []string{"user", "group", "servicePrincipal", "application", "directoryObject", "appRoleAssignment", "oAuth2PermissionGrant"} {
		if len(ms[name].Properties) == 0 {
			t.Errorf("the model %s has no properties", name)
		}
	}
}

// The explorer says what a create call needs and what a change call takes. This test sends the same properties
// to the calls, so the page cannot say what the code does not do.
func TestModels_WhatTheExplorerSaysIsWhatTheCallsDo(t *testing.T) {
	h := defaultServer()
	ms := readModels(t)
	valid := map[string]map[string]any{
		"user":        {"accountEnabled": true, "displayName": "Test", "mailNickname": "test.one", "passwordProfile": map[string]any{"password": "x"}, "userPrincipalName": "test.one@contoso.com"},
		"group":       {"displayName": "Test", "mailEnabled": false, "mailNickname": "testone", "securityEnabled": true},
		"application": {"displayName": "Test"},
	}
	post := func(path string, body map[string]any) (int, string) {
		b, _ := json.Marshal(body)
		rec := send(h, "POST", "/v1.0/"+path, string(b))
		return rec.Code, rec.Body.String()
	}
	for schema, body := range valid {
		m := ms[schema]
		for _, missing := range m.Required {
			if _, ok := body[missing]; !ok {
				t.Fatalf("%s: the model needs %s, and the test body does not have it", schema, missing)
			}
			cut := map[string]any{}
			for k, v := range body {
				if k != missing {
					cut[k] = v
				}
			}
			if code, text := post(m.Resource, cut); code != 400 || !strings.Contains(text, "'"+missing+"'") {
				t.Errorf("%s without %s: %d %s, want 400 that names it", schema, missing, code, text)
			}
		}
	}

	// a change call takes the properties that the model says, and refuses the others
	idOf := func(path string) string {
		rec := send(h, "GET", "/v1.0/"+path+"?$top=1&$select=id", "")
		var l struct{ Value []struct{ ID string } }
		_ = json.Unmarshal(rec.Body.Bytes(), &l)
		if len(l.Value) == 0 {
			return "00000000-0000-0000-0000-000000000000"
		}
		return l.Value[0].ID
	}
	for _, schema := range []string{"user", "group", "servicePrincipal", "application"} {
		m := ms[schema]
		id := idOf(m.Resource)
		for _, p := range m.Properties {
			body := fmt.Sprintf(`{%q: null}`, p.Name)
			rec := send(h, "PATCH", "/v1.0/"+m.Resource+"/"+id, body)
			text := rec.Body.String()
			refused := rec.Code == 400 && (strings.Contains(text, "does not exist as declared property") || strings.Contains(text, "is read-only") || strings.Contains(text, "cannot be changed"))
			if p.Update && refused {
				t.Errorf("%s.%s: the model says a change takes it, and the call says %d %s", schema, p.Name, rec.Code, rec.Body)
			}
			if !p.Update && !refused {
				t.Errorf("%s.%s: the model says a change does not take it, and the call says %d %s", schema, p.Name, rec.Code, text)
			}
		}
	}
}

// The reference says what a call answers: a list is {"@odata.context", "value": [model]}, and one object is the
// model itself, with a link to the model. This test sends each such call, and checks the shape of the answer.
func TestModels_WhatACallReturnsIsTheShapeOfItsAnswer(t *testing.T) {
	h := defaultServer()
	models := readModels(t)
	rec := send(h, "GET", "/_dolly/api", "")
	var d struct {
		Endpoints []struct {
			Method, Path string
			Returns      *struct {
				Model      string
				Many, Delta bool
			}
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	firstID := func(seg string) string {
		rec := send(h, "GET", "/v1.0/"+seg+"?$top=1&$select=id", "")
		var l struct{ Value []struct{ ID string } }
		_ = json.Unmarshal(rec.Body.Bytes(), &l)
		if len(l.Value) == 0 {
			return "" // the seed has none of this kind (the grants)
		}
		return l.Value[0].ID
	}
	ids := map[string]string{}
	checked := map[string]bool{}
	for _, e := range d.Endpoints {
		if e.Returns == nil || e.Method != "GET" {
			continue
		}
		if _, modeled := models[e.Returns.Model]; !modeled {
			continue // a drive or a site: the real Graph was not asked for its shape (the sample user has no drive)
		}
		seg, _, _ := strings.Cut(strings.TrimPrefix(e.Path, "/v1.0/"), "/")
		if _, done := ids[seg]; !done {
			ids[seg] = firstID(seg)
		}
		if strings.Contains(e.Path, "{id}") && ids[seg] == "" {
			continue
		}
		path := strings.ReplaceAll(e.Path, "{id}", ids[seg])
		rec := send(h, "GET", path, "")
		if rec.Code == 404 && !e.Returns.Many { // a link to one object: this one has none (a user with no manager)
			continue
		}
		if rec.Code != 200 {
			t.Errorf("GET %s: %d %s", path, rec.Code, rec.Body)
			continue
		}
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Errorf("GET %s: %v", path, err)
			continue
		}
		_, hasValue := body["value"]
		if hasValue != e.Returns.Many {
			t.Errorf("GET %s: the reference says many=%v, and the answer has value=%v", e.Path, e.Returns.Many, hasValue)
		}
		// the real Graph has @odata.context on every one of these calls, a link too (checked)
		if _, ok := body["@odata.context"]; !ok {
			t.Errorf("GET %s: the answer has no @odata.context", e.Path)
		}
		checked[e.Path] = true
	}
	for _, want := range []string{"/v1.0/users", "/v1.0/users/{id}", "/v1.0/users/{id}/memberOf", "/v1.0/groups/{id}/members", "/v1.0/users/delta"} {
		if !checked[want] {
			t.Errorf("%s was not checked: it has no returns, or the call failed", want)
		}
	}
}

// The real Graph names the same set in @odata.context for every link to a directory object, and another for
// the role assignments (checked with the real Graph: manager, directReports, memberOf, members, owners,
// transitiveMembers, appRoleAssignments, appRoleAssignedTo).
func TestLinks_TheContextIsTheOneOfGraph(t *testing.T) {
	h := defaultServer()
	idOf := func(seg string) string {
		var l struct{ Value []struct{ ID string } }
		_ = json.Unmarshal(send(h, "GET", "/v1.0/"+seg+"?$select=id", "").Body.Bytes(), &l)
		if len(l.Value) == 0 {
			t.Fatalf("no %s", seg)
		}
		return l.Value[0].ID
	}
	const meta = "https://graph.microsoft.com/v1.0/$metadata#"
	user, group, sp := idOf("users"), idOf("groups"), idOf("servicePrincipals")
	for path, want := range map[string]string{
		"/v1.0/users/" + user + "/directReports":        meta + "directoryObjects",
		"/v1.0/groups/" + group + "/members":            meta + "directoryObjects",
		"/v1.0/groups/" + group + "/transitiveMembers":  meta + "directoryObjects",
		"/v1.0/groups/" + group + "/owners":             meta + "directoryObjects",
		"/v1.0/groups/" + group + "/appRoleAssignments": meta + "appRoleAssignments",
		"/v1.0/servicePrincipals/" + sp + "/appRoleAssignedTo": meta + "appRoleAssignments",
		"/v1.0/servicePrincipals/" + sp + "/appRoleAssignments": meta + "appRoleAssignments",
	} {
		rec := send(h, "GET", path, "")
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != 200 || body["@odata.context"] != want {
			t.Errorf("GET %s: %d, @odata.context %v, want %s", path, rec.Code, body["@odata.context"], want)
		}
	}
	// the manager is one object: the set, and /$entity
	var l struct{ Value []struct{ ID string } }
	_ = json.Unmarshal(send(h, "GET", "/v1.0/users?$select=id", "").Body.Bytes(), &l)
	for _, u := range l.Value {
		rec := send(h, "GET", "/v1.0/users/"+u.ID+"/manager", "")
		if rec.Code != 200 {
			continue
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["@odata.context"] != meta+"directoryObjects/$entity" || body["@odata.type"] != "#microsoft.graph.user" {
			t.Errorf("manager: %v", body)
		}
		return
	}
	t.Error("no user in the data has a manager")
}

// A call that makes or changes an object says which model its body takes, and for which job, so the reference can link to it.
func TestModels_ACallThatWritesSaysWhichModelItsBodyTakes(t *testing.T) {
	var d struct {
		Endpoints []struct {
			Method, Path string
			Takes        *struct{ Model, Use string }
			Returns      *struct{ Model string }
		}
	}
	if err := json.Unmarshal(send(defaultServer(), "GET", "/_dolly/api", "").Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range d.Endpoints {
		if e.Takes != nil {
			got[e.Method+" "+e.Path] = e.Takes.Model + "/" + e.Takes.Use
		}
	}
	for call, want := range map[string]string{
		"POST /v1.0/users":                  "user/post",
		"PATCH /v1.0/users/{id}":            "user/patch",
		"POST /v1.0/groups":                 "group/post",
		"PATCH /v1.0/servicePrincipals/{id}": "servicePrincipal/patch",
		"POST /v1.0/applications":           "application/post",
	} {
		if got[call] != want {
			t.Errorf("%s takes %q, want %q", call, got[call], want)
		}
	}
	for call := range got {
		if strings.HasPrefix(call, "GET ") || strings.HasPrefix(call, "DELETE ") {
			t.Errorf("%s has no body, and it says it takes %s", call, got[call])
		}
	}
}

// A property that is made of a type with parts of its own (passwordProfile, assignedLicense) names the type,
// and the reference has the type, so the page can open it.
func TestModels_APropertyOfAComplexTypeNamesItsType(t *testing.T) {
	var d struct {
		Models []struct {
			Name       string
			Properties []struct{ Name, Type, Ref, Note string }
		}
		Types []struct {
			Name, Kind string
			Values     []string
			Properties []struct{ Name, Type, Ref string }
		}
	}
	if err := json.Unmarshal(send(defaultServer(), "GET", "/_dolly/api", "").Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	types := map[string]int{}
	for i, ty := range d.Types {
		types[ty.Name] = i
	}
	prop := func(model, name string) (p struct{ Name, Type, Ref, Note string }) {
		for _, m := range d.Models {
			if m.Name == model {
				for _, p := range m.Properties {
					if p.Name == name {
						return p
					}
				}
			}
		}
		t.Fatalf("%s has no property %s", model, name)
		return
	}
	ext := prop("user", "onPremisesExtensionAttributes")
	if ext.Ref != "onPremisesExtensionAttributes" || ext.Type != "onPremisesExtensionAttributes" || !strings.Contains(ext.Note, "merges") {
		t.Errorf("onPremisesExtensionAttributes: %+v", ext)
	}
	lic := prop("user", "assignedLicenses")
	if lic.Ref != "assignedLicense" || lic.Type != "assignedLicense[]" {
		t.Errorf("assignedLicenses: %+v", lic)
	}
	if p := prop("user", "displayName"); p.Ref != "" || p.Type != "string" {
		t.Errorf("displayName: %+v", p)
	}
	if p := prop("user", "passwordProfile"); p.Ref != "passwordProfile" || !strings.Contains(p.Note, "no password") {
		t.Errorf("passwordProfile: %+v", p)
	}
	// the type has its own properties: the 15 extension attributes
	i, ok := types["onPremisesExtensionAttributes"]
	if !ok || d.Types[i].Kind != "complex" || len(d.Types[i].Properties) != 15 {
		t.Errorf("the type onPremisesExtensionAttributes: %+v", d.Types)
	}
	// a name that a property or a type points to is in the list of types
	for _, m := range d.Models {
		for _, p := range m.Properties {
			if _, ok := types[p.Ref]; p.Ref != "" && !ok {
				t.Errorf("%s.%s is of the type %s, and the list of types does not have it", m.Name, p.Name, p.Ref)
			}
		}
	}
	for _, ty := range d.Types {
		for _, p := range ty.Properties {
			if _, ok := types[p.Ref]; p.Ref != "" && !ok {
				t.Errorf("%s.%s is of the type %s, and the list of types does not have it", ty.Name, p.Name, p.Ref)
			}
		}
		if ty.Kind == "enum" && len(ty.Values) == 0 {
			t.Errorf("the enum %s has no values", ty.Name)
		}
	}
}
