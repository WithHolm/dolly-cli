package graph_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/withholm/dolly-cli/graph"
	"github.com/withholm/dolly-cli/graph/api"
	"github.com/withholm/dolly-cli/shared/docs"
)

type apiDocs struct {
	Endpoints []struct {
		Method, Path, Area, Summary, Doc, Schema string
		Query, GraphQuery, GraphHeaders          []string
		Notes                                    *struct{ Example *docs.Example }
	}
	Pages       []struct{ Resource, Description string }
	FilterForms []struct {
		Name, Syntax, Example, Note, Resource string
		NeedsConsistency                      bool
	}
	SearchForm struct {
		Syntax, Example  string
		Fields           []string
		NeedsConsistency bool
	}
	FilterProperties map[string][]struct{ Name, Type, Filter string }
	Options          []struct{ Name, Text string }
}

func readAPIDocs(t *testing.T, h http.Handler) apiDocs {
	t.Helper()
	rec := send(h, "GET", "/_dolly/api", "")
	if rec.Code != 200 {
		t.Fatalf("api: %d %s", rec.Code, rec.Body)
	}
	var d apiDocs
	if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// The portal shows the forms of $filter, and this test sends the example of each one to the resource that it is
// for, so the help cannot say what the code does not do. A form that needs an advanced query must be refused
// without one, with the error of Graph, and a form that does not must work without one.
func TestAPIDocs_EveryFilterExampleWorks(t *testing.T) {
	h := defaultServer()
	d := readAPIDocs(t, h)
	if len(d.FilterForms) < 8 {
		t.Fatalf("filter forms: %+v", d.FilterForms)
	}
	advanced := map[string]string{"ConsistencyLevel": "eventual"}
	for _, f := range d.FilterForms {
		if f.Name == "" || f.Syntax == "" || f.Example == "" || f.Note == "" || f.Resource == "" {
			t.Errorf("a form with no text: %+v", f)
		}
		path := "/v1.0/" + map[string]string{"user": "users", "servicePrincipal": "servicePrincipals"}[f.Resource] + "?$filter=" + url.QueryEscape(f.Example)
		if rec := sendWith(h, "GET", path+"&$count=true", advanced); rec.Code != http.StatusOK {
			t.Errorf("the example of %q does not work: %d %s", f.Name, rec.Code, rec.Body)
		} else if countOf(t, rec) == 0 {
			t.Errorf("the example of %q finds nothing in the data of dolly serve", f.Name)
		}
		rec := send(h, "GET", path, "")
		// the error is the one of Graph: "Filter operator 'NotEqualsMatch'...", or a text about the header, or about the type
		if f.NeedsConsistency && (rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"innerError"`)) {
			t.Errorf("%q needs an advanced query, and a call with none got %d %s", f.Name, rec.Code, rec.Body)
		}
		if !f.NeedsConsistency && rec.Code != http.StatusOK {
			t.Errorf("%q works by default, and a call with no advanced query got %d %s", f.Name, rec.Code, rec.Body)
		}
	}
	if rec := send(h, "GET", "/v1.0/users?$filter="+url.QueryEscape("displayName frobnicate 'x'"), ""); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Invalid filter clause") {
		t.Errorf("a filter that cannot be read: %d %s", rec.Code, rec.Body)
	}

	s := d.SearchForm
	if s.Example == "" || !s.NeedsConsistency || !slices.Equal(s.Fields, []string{"displayName", "description"}) {
		t.Errorf("search form: %+v", s)
	}
	if rec := sendWith(h, "GET", "/v1.0/users?$search="+url.QueryEscape(s.Example)+"&$count=true", advanced); rec.Code != http.StatusOK {
		t.Errorf("the example of $search does not work: %d %s", rec.Code, rec.Body)
	} else if countOf(t, rec) == 0 {
		t.Errorf("the example of $search finds nothing in the data of dolly serve")
	}
	if rec := sendWith(h, "GET", "/v1.0/groups?$search="+url.QueryEscape(s.Example), advanced); rec.Code != http.StatusOK {
		t.Errorf("the example of $search on groups does not work: %d %s", rec.Code, rec.Body)
	}
	// the static reference fills the examples with values of the real Graph: none is left as a placeholder
	for _, f := range graph.FilterForms() {
		if ex := api.FilterFormsWith(graph.GraphExampleValues); strings.Contains(ex[slices.IndexFunc(ex, func(x api.FilterForm) bool { return x.Name == f.Name })].Example, "{") {
			t.Errorf("a placeholder with no value in %q", f.Name)
		}
	}
	for _, o := range d.Options {
		if o.Name == "$filter" && !strings.Contains(o.Text, "OData") {
			t.Errorf("the text of the $filter option: %q", o.Text)
		}
	}
}

// $select gives the fields that it names, and no more: not the id either. Checked against the real Graph:
// GET /groups?$select=displayName gives objects with displayName only. The help must say the same.
func TestAPIDocs_SelectSaysWhatItDoes(t *testing.T) {
	h := smallServer(false)
	for _, o := range readAPIDocs(t, h).Options {
		if o.Name == "$select" && o.Text != "Keeps the fields that you name." {
			t.Errorf("the text of $select: %q", o.Text)
		}
	}
	rec := send(h, "GET", "/v1.0/groups?$select=displayName&$top=1", "")
	var page struct{ Value []map[string]any }
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil || len(page.Value) != 1 {
		t.Fatalf("groups: %d %s", rec.Code, rec.Body)
	}
	if _, ok := page.Value[0]["id"]; ok || page.Value[0]["displayName"] == nil {
		t.Errorf("$select=displayName gives %v", page.Value[0])
	}
}

// Each call can have an example in graph/docs (### Example). The portal fills its placeholders with objects of its
// data, and this test sends each example, as the portal shows it, to a fresh server: it must get its status.
func TestAPIDocs_EveryExampleOfACallWorks(t *testing.T) {
	n := 0
	for _, e := range readAPIDocs(t, defaultServer()).Endpoints {
		if e.Notes == nil || e.Notes.Example == nil {
			continue
		}
		n++
		h := defaultServer() // a fresh one: an example can change the data
		var x *docs.Example
		for _, f := range readAPIDocs(t, h).Endpoints {
			if f.Method == e.Method && f.Path == e.Path {
				x = f.Notes.Example
			}
		}
		key := e.Method + " " + e.Path
		// the page puts its own address in {base}; in a body, the address of Graph works as well
		path := strings.Replace(x.Path, "{base}", "", 1)
		body := strings.ReplaceAll(x.Body, "{base}", "https://graph.microsoft.com")
		// the page puts a date two days from now in {future-date} (fillDates in ui/src/lib/markdown.ts)
		body = strings.ReplaceAll(body, "{future-date}", time.Now().UTC().Add(48*time.Hour).Truncate(time.Hour).Format(time.RFC3339))
		if left := placeholder.FindString(path + " " + body); left != "" {
			t.Errorf("%s: the placeholder %s has no value", key, left)
			continue
		}
		req := httptest.NewRequest(x.Method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer any")
		for _, hd := range x.Headers {
			req.Header.Set(hd.Name, hd.Value)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != x.Status {
			t.Errorf("%s: the example gets %d, and the page says %d: %s", key, rec.Code, x.Status, rec.Body)
		}
	}
	if n == 0 {
		t.Error("no call has an example")
	}
}

// placeholder finds a placeholder of an example, such as {group-id}: a name in braces, not JSON.
var placeholder = regexp.MustCompile(`\{[A-Za-z][A-Za-z-]*\}`)

// defaultServer has the data of 'dolly serve' with no flags: 500 users, seed 1, the default profile. The
// examples of the help must find something there, because that is what a person tries them on.
func defaultServer() http.Handler {
	return graph.New(graph.Generate(graph.Options{Users: 500, Seed: 1}), graph.ServerOptions{}).Handler()
}

// countOf reads @odata.count from an answer.
func countOf(t *testing.T, rec *httptest.ResponseRecorder) int {
	t.Helper()
	var page struct {
		Count int `json:"@odata.count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("answer: %s", rec.Body)
	}
	return page.Count
}

func TestAPIDocs_EachCallHasWhatGraphSays(t *testing.T) {
	d := readAPIDocs(t, smallServer(false))
	find := func(method, path string) int {
		for i, e := range d.Endpoints {
			if e.Method == method && e.Path == path {
				return i
			}
		}
		t.Fatalf("no endpoint %s %s", method, path)
		return -1
	}

	groups := d.Endpoints[find("GET", "/v1.0/groups")]
	if !strings.HasPrefix(groups.Doc, "https://learn.microsoft.com/graph/api/") || groups.Schema != "group" {
		t.Errorf("groups: %+v", groups)
	}
	// what Graph lists and dolly answers: $orderby. What it lists and dolly does not answer yet: $expand on groups
	if !slices.Contains(groups.GraphQuery, "$orderby") || !slices.Contains(groups.Query, "$orderby") {
		t.Errorf("groups: graph %v, dolly %v", groups.GraphQuery, groups.Query)
	}
	if !slices.Contains(groups.GraphQuery, "$expand") || slices.Contains(groups.Query, "$expand") {
		t.Errorf("groups $expand: graph %v, dolly %v", groups.GraphQuery, groups.Query)
	}
	if !slices.Contains(groups.GraphHeaders, "ConsistencyLevel") {
		t.Errorf("headers: %v", groups.GraphHeaders)
	}

	// delta takes $filter with id eq only, not the filters on the properties, so it has no schema to show them for
	for _, p := range []string{"/v1.0/groups/delta", "/v1.0/users/delta"} {
		if d := d.Endpoints[find("GET", p)]; d.Schema != "" {
			t.Errorf("%s has the schema %q", p, d.Schema)
		}
	}

	// a call with no $filter has no schema, and a {type} route has the description of its first type
	if m := d.Endpoints[find("GET", "/v1.0/groups/{id}/members")]; m.Schema != "" || slices.Contains(m.Query, "$filter") {
		t.Errorf("members: %+v", m)
	}
	if v := d.Endpoints[find("GET", "/v1.0/groups/{id}/members/{type}")]; v.Doc == "" {
		t.Errorf("the {type} variant has no page: %+v", v)
	}

	// what Graph says about $filter on the properties
	var display string
	for _, p := range d.FilterProperties["group"] {
		if p.Name == "displayName" {
			display = p.Filter
		}
	}
	if !strings.Contains(display, "startsWith") || !strings.Contains(display, "eq") {
		t.Errorf("filterProperties.group.displayName: %q", display)
	}
	if len(d.FilterProperties["user"]) < 20 || len(d.FilterProperties["servicePrincipal"]) < 5 {
		t.Errorf("user %d, servicePrincipal %d", len(d.FilterProperties["user"]), len(d.FilterProperties["servicePrincipal"]))
	}
	if _, has := d.FilterProperties[""]; has {
		t.Error("a call with no schema has no entry")
	}
}

// The description of Graph lists $orderby on some calls where the real Graph refuses it with 400 (checked). The reference
// does not say that dollycli lacks it, and dollycli refuses it too.
func TestAPIDocs_AnOptionThatGraphRefusesIsNotAGap(t *testing.T) {
	h := defaultServer()
	d := readAPIDocs(t, h)
	var org, domain struct {
		Value []struct{ ID string }
	}
	_ = json.Unmarshal(sendWith(h, "GET", "/v1.0/organization", nil).Body.Bytes(), &org)
	_ = json.Unmarshal(sendWith(h, "GET", "/v1.0/domains", nil).Body.Bytes(), &domain)
	if len(org.Value) == 0 || len(domain.Value) == 0 {
		t.Fatal("no organization or domain")
	}
	for route, path := range map[string]string{
		"/v1.0/organization":                             "/v1.0/organization",
		"/v1.0/organization/{id}/branding/localizations": "/v1.0/organization/" + org.Value[0].ID + "/branding/localizations",
		"/v1.0/domains":                                  "/v1.0/domains",
		"/v1.0/domains/{id}/verificationDnsRecords":      "/v1.0/domains/" + domain.Value[0].ID + "/verificationDnsRecords",
		"/v1.0/subscriptions":                            "/v1.0/subscriptions",
	} {
		for _, e := range d.Endpoints {
			if e.Method == "GET" && e.Path == route && slices.Contains(e.GraphQuery, "$orderby") {
				t.Errorf("%s: $orderby is in graphQuery", route)
			}
		}
		if rec := sendWith(h, "GET", path+"?$orderby=id", nil); rec.Code != 400 {
			t.Errorf("%s?$orderby=id: %d, and the real Graph says 400", path, rec.Code)
		}
	}
}

// The page Query options shows an advanced query, with commands for curl and Microsoft Graph PowerShell. The request works
// with the header, gets 400 without it (as the real Graph does, checked), and each command asks for the same thing.
func TestAPIDocs_TheAdvancedQueryExampleWorks(t *testing.T) {
	h := defaultServer()
	var text string
	for _, p := range readAPIDocs(t, h).Pages {
		if p.Resource == "query-options" {
			text = p.Description
		}
	}
	m := regexp.MustCompile(`GET \{base\}(\S+)\nConsistencyLevel: eventual`).FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("no advanced query in the page: %q", text)
	}
	path := strings.NewReplacer("'", "%27", "(", "%28", ")", "%29").Replace(m[1])
	if left := placeholder.FindString(path); left != "" {
		t.Fatalf("the placeholder %s has no value", left)
	}
	rec := sendWith(h, "GET", path, map[string]string{"ConsistencyLevel": "eventual"})
	if rec.Code != 200 || countOf(t, rec) == 0 {
		t.Errorf("with the header: %d %s", rec.Code, rec.Body)
	}
	if rec := sendWith(h, "GET", path, nil); rec.Code != 400 {
		t.Errorf("without the header: %d", rec.Code)
	}
	// the filter, as each command writes it
	filter := regexp.MustCompile(`endsWith\(mail,'[^']+'\)`).FindString(m[1])
	if n := strings.Count(text, filter); n != 3 {
		t.Errorf("%s is in %d places, and the page has the request and 2 commands (curl, Get-MgUser)", filter, n)
	}
}

// sendWith is send for a GET with more headers.
func sendWith(h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://127.0.0.1"+path, nil)
	req.Header.Set("Authorization", "Bearer any")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}
