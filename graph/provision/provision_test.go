package provision

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/withholm/dolly-cli/graph/repo"
)

func eval(t *testing.T, expr string, attrs map[string]any) any {
	t.Helper()
	n, err := parseExpr(expr)
	if err != nil {
		t.Fatalf("%s: %v", expr, err)
	}
	v, err := n.eval(attrs)
	if err != nil {
		t.Fatalf("%s: %v", expr, err)
	}
	return v
}

func TestExpressions(t *testing.T) {
	attrs := map[string]any{"mail": "Ada@Acme.Example", "nick": "ada", "IsSoftDeleted": false, "empty": ""}
	for _, c := range []struct {
		expr string
		want any
	}{
		{`[mail]`, "Ada@Acme.Example"},
		{`"text"`, "text"},
		{`ToLower([mail])`, "ada@acme.example"},
		{`toupper([nick])`, "ADA"},
		{`Join("@", [nick], "acme.example")`, "ada@acme.example"},
		{`Join("-", [empty], [nick])`, "ada"}, // a part with no value is left out
		{`Coalesce([empty], [nick])`, "ada"},
		{`Switch([IsSoftDeleted], , "False", "True", "True", "False")`, "True"}, // the active attribute of the default schema
		{`Switch("x", "other", "y", "1")`, "other"},
		{`[missing]`, nil},
		{`"a ""quoted"" word"`, `a "quoted" word`},
	} {
		if got := eval(t, c.expr, attrs); got != c.want {
			t.Errorf("%s = %v, want %v", c.expr, got, c.want)
		}
	}
	n, _ := parseExpr(`NormalizeDiacritics([mail])`)
	if _, err := n.eval(attrs); err == nil || !strings.Contains(err.Error(), "NormalizeDiacritics is not supported") {
		t.Errorf("a function that is not known: %v", err)
	}
	for _, bad := range []string{`ToLower([mail]`, `[mail`, `"text`, `Join("a" "b")`, `ToLower [x]`} {
		if _, err := parseExpr(bad); err == nil {
			t.Errorf("%q must not parse", bad)
		}
	}
}

func TestBodyAndPatch(t *testing.T) {
	m := mapping{Schema: "urn:ietf:params:scim:schemas:core:2.0:User"}
	pairs := []pair{
		{"userName", "ada"}, {"active", true}, {"name.givenName", "Ada"}, {"name.familyName", "L"},
		{`emails[type eq "work"].value`, "ada@x"}, {repo.SCIMEnterprise + ":department", "Sales"},
	}
	body := m.body(pairs, nil)
	want := `{"active":true,"emails":[{"primary":true,"type":"work","value":"ada@x"}],"name":{"familyName":"L","givenName":"Ada"},` +
		`"schemas":["urn:ietf:params:scim:schemas:core:2.0:User","` + repo.SCIMEnterprise + `"],"` + repo.SCIMEnterprise + `":{"department":"Sales"},"userName":"ada"}`
	got, _ := json.Marshal(body)
	var a, b any
	_ = json.Unmarshal(got, &a)
	_ = json.Unmarshal([]byte(want), &b)
	if !reflect.DeepEqual(a, b) {
		t.Errorf("body:\n%s\nwant:\n%s", got, want)
	}

	old := stateOf(pairs)
	if ops := diff(old, pairs); len(ops) != 0 {
		t.Errorf("nothing changed: %v", ops)
	}
	next := []pair{{"userName", "ada"}, {"active", false}, {"name.givenName", "Ada"}, {"title", "Dr"}}
	ops := diff(old, next)
	text, _ := json.Marshal(ops)
	for _, w := range []string{`{"op":"Replace","path":"active","value":false}`, `{"op":"Replace","path":"title","value":"Dr"}`, `{"op":"Remove","path":"name.familyName"}`, `{"op":"Remove","path":"emails[type eq \"work\"].value"}`} {
		if !strings.Contains(string(text), w) {
			t.Errorf("the patch has no %s:\n%s", w, text)
		}
	}
}

func TestMembersAreTheTargetIDs(t *testing.T) {
	m := mapping{Schema: "urn:ietf:params:scim:schemas:core:2.0:Group"}
	body := m.body([]pair{{"displayName", "g"}, {"members", []string{"u1", "u2", "gone"}}}, func(id string) (string, bool) {
		return "t-" + id, id != "gone"
	})
	members, _ := body["members"].([]any)
	if len(members) != 2 || members[0].(map[string]any)["value"] != "t-u1" {
		t.Errorf("members: %v", body["members"])
	}
	ops := memberOps(map[string]bool{"a": true, "b": true}, map[string]bool{"b": true, "c": true})
	text, _ := json.Marshal(ops)
	if string(text) != `[{"op":"Add","path":"members","value":[{"value":"c"}]},{"op":"Remove","path":"members[value eq \"a\"]"}]` {
		t.Errorf("member operations: %s", text)
	}
}

func TestInterval(t *testing.T) {
	for in, want := range map[string]time.Duration{"PT40M": 40 * time.Minute, "PT5S": 5 * time.Second, "P1D": 24 * time.Hour, "PT1H30M": 90 * time.Minute, "5s": 5 * time.Second, "1m30s": 90 * time.Second} {
		if got, err := repo.ParseInterval(in); err != nil || got != want {
			t.Errorf("%s = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "soon", "P", "PT", "40"} {
		if _, err := repo.ParseInterval(bad); err == nil {
			t.Errorf("%q must not parse", bad)
		}
	}
}

func TestLogKeepsTheLastEntries_InMemoryAndInTheFile(t *testing.T) {
	const max = 50
	dir := t.TempDir()
	l, err := OpenLog(dir, max)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 400; i++ {
		l.Add(Entry{Job: "j", Kind: "call", Message: "m"})
	}
	if l.Len() != max {
		t.Fatalf("the log keeps %d, has %d", max, l.Len())
	}
	if got := l.Query("", "", "", 1)[0].Seq; got != 400 {
		t.Errorf("the newest is first: %d", got)
	}
	data, _ := os.ReadFile(filepath.Join(dir, logFile))
	if lines := strings.Count(string(data), "\n"); lines < max || lines > max+max/10+1 {
		t.Errorf("the file has %d lines, for %d entries", lines, max)
	}
	l.Close()
	again, err := OpenLog(dir, max)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if again.Len() != max || again.Query("", "", "", 1)[0].Seq != 400 {
		t.Errorf("after a restart: %d entries, newest %d", again.Len(), again.Query("", "", "", 1)[0].Seq)
	}
	again.Add(Entry{Job: "j", Kind: "call"})
	if again.Query("", "", "", 1)[0].Seq != 401 {
		t.Error("the numbers go on after a restart")
	}
	again.Clear()
	if again.Len() != 0 {
		t.Error("clear")
	}
	if MaxLogEntries != 50000 {
		t.Errorf("the limit is 50000, and it is %d", MaxLogEntries)
	}
}

func TestClientRefusesWhatIsNotHTTP_AndAnotherHost(t *testing.T) {
	for _, bad := range []string{"", "ftp://x/scim", "file:///etc/passwd", "scim.example", "http://"} {
		if _, err := NewClient(bad, ""); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if _, err := NewClient("https://scim.example/v2", "t"); err != nil {
		t.Error(err)
	}
}

func TestClientDoesNotFollowAChangeOfScheme(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("the plain http address was called") }))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/Users", http.StatusFound) // same host, scheme down
	}))
	defer secure.Close()
	c, _ := NewClient(secure.URL, "tok")
	c.hc.Transport = secure.Client().Transport
	_, err := c.Do(context.Background(), "GET", "/Users", nil)
	if err == nil || !strings.Contains(err.Error(), "change of scheme") {
		t.Errorf("a redirect from https to http: %v", err)
	}
}

func TestMatchingTriesEveryAttributeInOrder(t *testing.T) {
	m := mapping{Attrs: []attrMapping{{Target: "userName", Matching: 2}, {Target: "externalId", Matching: 1}, {Target: "title"}}}
	got := m.matching([]pair{{"userName", "ada"}, {"externalId", "e1"}, {"title", "Dr"}})
	if len(got) != 2 || got[0].Path != "externalId" || got[1].Path != "userName" {
		t.Errorf("matching: %v", got)
	}
}

func TestMembersOnlyWhenTheMappingHasThem(t *testing.T) {
	link := func(id string) (string, bool) { return "t-" + id, true }
	none := mapping{Attrs: []attrMapping{{Target: "displayName"}}}
	if w := none.membersOf([]pair{{"displayName", "g"}}, link); w != nil {
		t.Errorf("a mapping without members has none: %v", w)
	}
	with := mapping{Attrs: []attrMapping{{Target: "members"}}}
	if w := with.membersOf([]pair{{"members", []string{}}}, link); w == nil || len(w) != 0 {
		t.Errorf("an empty list is an empty set, not an omitted one: %v", w)
	}
	if w := with.membersOf([]pair{{"members", []string{"u1"}}}, link); !w["t-u1"] {
		t.Errorf("members: %v", w)
	}
}

func TestDiffAddsAWorkEmailThatTheTargetDoesNotHave(t *testing.T) {
	old := stateOf([]pair{{"userName", "ada"}})
	ops := diff(old, []pair{{"userName", "ada"}, {`emails[type eq "work"].value`, "a@x"}})
	text, _ := json.Marshal(ops)
	if string(text) != `[{"op":"Add","path":"emails","value":[{"type":"work","value":"a@x"}]}]` {
		t.Errorf("a new work email: %s", text)
	}
	old = stateOf([]pair{{`emails[type eq "work"].value`, "a@x"}})
	ops = diff(old, []pair{{`emails[type eq "work"].value`, "b@x"}})
	text, _ = json.Marshal(ops)
	if string(text) != `[{"op":"Replace","path":"emails[type eq \"work\"].value","value":"b@x"}]` {
		t.Errorf("a changed work email: %s", text)
	}
}

func TestClientDoesNotFollowARedirectToAnotherHost(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("the other host was called") }))
	defer other.Close()
	// 127.0.0.1 and localhost are two hosts for the client
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/Users", http.StatusFound)
	}))
	defer redirect.Close()
	c, _ := NewClient(redirect.URL, "tok")
	_, err := c.Do(context.Background(), "GET", "/Users", nil)
	if err == nil || !strings.Contains(err.Error(), "redirected to another host") {
		t.Errorf("a redirect to another host: %v", err)
	}
}
