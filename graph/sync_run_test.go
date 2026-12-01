package graph_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/withholm/dolly-cli/graph"
)

// A started job provisions the users and groups of the world to a SCIM endpoint. The tests run a fake endpoint, and look at what it got. What Entra sends
// exactly could not be checked (see docs/synchronization.md), so these tests say what dollycli does, and not what Entra does.

type scimCall struct {
	Method, Path, Query, Auth string
	Body                      map[string]any
}

type scimObject struct{ kind, id, key string }

// scimServer is a SCIM endpoint that keeps what it is sent.
type scimServer struct {
	*httptest.Server
	mu      sync.Mutex
	calls   []scimCall
	objects []scimObject
	token   string
	next    int
}

var scimFilter = regexp.MustCompile(`^(\w+) eq "(.*)"$`)

func newSCIM(t *testing.T, token string) *scimServer {
	t.Helper()
	s := &scimServer{token: token}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		s.calls = append(s.calls, scimCall{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), body})
		if s.token != "" && r.Header.Get("Authorization") != "Bearer "+s.token {
			http.Error(w, `{"detail":"bad token"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/scim+json")
		kind := "User"
		if strings.HasPrefix(r.URL.Path, "/Groups") {
			kind = "Group"
		}
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		switch {
		case r.Method == "GET" && len(parts) == 1:
			var found []map[string]any
			if m := scimFilter.FindStringSubmatch(r.URL.Query().Get("filter")); m != nil {
				for _, o := range s.objects {
					if o.kind == kind && o.key == m[2] {
						found = append(found, map[string]any{"id": o.id})
					}
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"totalResults": len(found), "Resources": found})
		case r.Method == "POST":
			s.next++
			id := fmt.Sprintf("%s-%d", strings.ToLower(kind), s.next)
			key, _ := body["userName"].(string)
			if kind == "Group" {
				key, _ = body["displayName"].(string)
			}
			s.objects = append(s.objects, scimObject{kind, id, key})
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id})
		case r.Method == "PATCH":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": parts[1]})
		case r.Method == "DELETE":
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *scimServer) callsOf(method, path string) []scimCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []scimCall
	for _, c := range s.calls {
		if c.Method == method && strings.HasPrefix(c.Path, path) {
			out = append(out, c)
		}
	}
	return out
}

func (s *scimServer) total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

// syncJobFor makes an app and its service principal, sets the secrets, and makes a job that is started.
func syncJobFor(t *testing.T, ts *httptest.Server, scim *scimServer, token string, extraSecrets string, start bool) (sp, job string) {
	t.Helper()
	_, app := graphCall(t, ts, "POST", "/applications", `{"displayName":"Provisioned"}`)
	_, made := graphCall(t, ts, "POST", "/servicePrincipals", `{"appId":"`+app["appId"].(string)+`"}`)
	sp = made["id"].(string)
	secrets := `{"key":"BaseAddress","value":"` + scim.URL + `"},{"key":"SecretToken","value":"` + token + `"}` + extraSecrets
	if s, out := graphCall(t, ts, "PUT", "/servicePrincipals/"+sp+"/synchronization/secrets", `{"value":[`+secrets+`]}`); s != 204 {
		t.Fatalf("secrets: %d %v", s, out)
	}
	_, j := graphCall(t, ts, "POST", "/servicePrincipals/"+sp+"/synchronization/jobs", `{"templateId":"scim"}`)
	job = j["id"].(string)
	if start {
		if s, _ := graphCall(t, ts, "POST", "/servicePrincipals/"+sp+"/synchronization/jobs/"+job+"/start", ""); s != 204 {
			t.Fatalf("start: %d", s)
		}
	}
	return sp, job
}

func runNow(t *testing.T, ts *httptest.Server, job string) map[string]any {
	t.Helper()
	var exec map[string]any
	if s := admin(t, ts, "POST", "/sync/jobs/"+job+"/run", "", &exec); s != 200 {
		t.Fatalf("run: %d", s)
	}
	return exec
}

func jobStatus(t *testing.T, ts *httptest.Server, sp, job string) map[string]any {
	t.Helper()
	_, j := graphCall(t, ts, "GET", "/servicePrincipals/"+sp+"/synchronization/jobs/"+job, "")
	return j["status"].(map[string]any)
}

func newSyncServer(t *testing.T, opt graph.ServerOptions) (*httptest.Server, *graph.Server) {
	t.Helper()
	ts, _, srv := startServer(t, opt)
	t.Cleanup(srv.Close)
	return ts, srv
}

func TestSyncRun_FirstRunMakesEveryUserAndGroup_TheNextOneSendsNothing(t *testing.T) {
	ts, srv := newSyncServer(t, graph.ServerOptions{})
	scim := newSCIM(t, "tok")
	sp, job := syncJobFor(t, ts, scim, "tok", "", true)
	users, groups := srv.World().Snapshot().Users, srv.World().Snapshot().Groups

	exec := runNow(t, ts, job)
	if exec["state"] != "Succeeded" || int(exec["countExported"].(float64)) != users+groups || exec["countEscrowed"].(float64) != 0 {
		t.Fatalf("the first run: %v (users %d, groups %d)", exec, users, groups)
	}
	posts := scim.callsOf("POST", "/Users")
	if len(posts) != users || len(scim.callsOf("POST", "/Groups")) != groups {
		t.Fatalf("posts: %d users, %d groups, want %d and %d", len(posts), len(scim.callsOf("POST", "/Groups")), users, groups)
	}
	for _, c := range scim.callsOf("GET", "/Users") { // each user is looked for by userName before it is made
		if !strings.Contains(c.Query, "filter=") || c.Auth != "Bearer tok" {
			t.Fatalf("the look-up: %+v", c)
		}
	}
	body := posts[0].Body
	name, _ := body["name"].(map[string]any)
	emails, _ := body["emails"].([]any)
	if body["userName"] == nil || body["active"] != true || body["displayName"] == nil || name["givenName"] == nil || name["familyName"] == nil || len(emails) != 1 || body["externalId"] == nil {
		t.Errorf("the body of a user: %v", body)
	}
	if email := emails[0].(map[string]any); email["type"] != "work" || email["value"] == nil {
		t.Errorf("emails: %v", emails)
	}
	if schemas, _ := body["schemas"].([]any); len(schemas) < 1 || schemas[0] != "urn:ietf:params:scim:schemas:core:2.0:User" {
		t.Errorf("schemas: %v", body["schemas"])
	}
	// the members of a group are the ids that the endpoint gave the users
	known := map[string]bool{}
	for _, o := range scim.objects {
		known[o.id] = true
	}
	seenMembers := 0
	for _, c := range scim.callsOf("POST", "/Groups") {
		for _, m := range c.Body["members"].([]any) {
			seenMembers++
			if !known[m.(map[string]any)["value"].(string)] {
				t.Fatalf("a member that the endpoint does not know: %v", m)
			}
		}
	}
	if seenMembers == 0 {
		t.Error("no group had a member")
	}

	// the status of the job
	st := jobStatus(t, ts, sp, job)
	last := st["lastExecution"].(map[string]any)
	if st["code"] != "Active" || last["state"] != "Succeeded" || last["activityIdentifier"] != exec["activityIdentifier"] || st["lastSuccessfulExecutionWithExports"] == nil {
		t.Errorf("status: %v", st)
	}
	counts := map[string]float64{}
	for _, c := range st["synchronizedEntryCountByType"].([]any) {
		counts[c.(map[string]any)["key"].(string)] = c.(map[string]any)["value"].(float64)
	}
	if int(counts["User"]) != users || int(counts["Group"]) != groups {
		t.Errorf("counts: %v", counts)
	}

	// the next run: nothing changed, so nothing is sent
	before := scim.total()
	exec = runNow(t, ts, job)
	if exec["state"] != "Succeeded" || exec["countExported"].(float64) != 0 || scim.total() != before {
		t.Errorf("the second run: %v, calls %d to %d", exec, before, scim.total())
	}
	if st := jobStatus(t, ts, sp, job); st["steadyStateFirstAchievedTime"] == "0001-01-01T00:00:00Z" {
		t.Errorf("a run with no changes is a steady state: %v", st)
	}
}

func TestSyncRun_ChangesAreSentAsPatch_AndAGoneUserIsDeleted(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{})
	scim := newSCIM(t, "")
	_, job := syncJobFor(t, ts, scim, "", "", true)
	runNow(t, ts, job)

	_, list := graphCall(t, ts, "GET", "/users?$top=5", "")
	u := listOf(list)[0]
	uid := u["id"].(string)
	var target string
	for _, o := range scim.objects {
		if o.kind == "User" && o.key == u["userPrincipalName"] {
			target = o.id
		}
	}
	if target == "" {
		t.Fatalf("the endpoint did not get %v", u["userPrincipalName"])
	}

	graphCall(t, ts, "PATCH", "/users/"+uid, `{"displayName":"Changed Name"}`)
	before := len(scim.callsOf("PATCH", "/Users/"))
	exec := runNow(t, ts, job)
	patches := scim.callsOf("PATCH", "/Users/")
	if len(patches) != before+1 || exec["countExported"].(float64) < 1 {
		t.Fatalf("one change, one patch: %d to %d, %v", before, len(patches), exec)
	}
	last := patches[len(patches)-1]
	ops, _ := last.Body["Operations"].([]any)
	if last.Path != "/Users/"+target || len(ops) != 1 || ops[0].(map[string]any)["op"] != "Replace" || ops[0].(map[string]any)["path"] != "displayName" || ops[0].(map[string]any)["value"] != "Changed Name" {
		t.Errorf("the patch: %+v", last)
	}

	graphCall(t, ts, "DELETE", "/users/"+uid, "")
	runNow(t, ts, job)
	if dels := scim.callsOf("DELETE", "/Users/"+target); len(dels) != 1 {
		t.Errorf("a user that is gone is deleted in the target: %d", len(dels))
	}
}

func TestSyncRun_ALinkIsKeptAcrossARestart_SoAUserThatLeftWhileDollyWasStoppedIsDeleted(t *testing.T) {
	dir := t.TempDir()
	w := openWorld(t, dir, nil)
	srv := graph.New(w, graph.ServerOptions{})
	ts := httptest.NewServer(srv.Handler())
	scim := newSCIM(t, "")
	_, job := syncJobFor(t, ts, scim, "", "", true)
	runNow(t, ts, job)

	_, list := graphCall(t, ts, "GET", "/users?$top=5", "")
	u := listOf(list)[0]
	var target string
	for _, o := range scim.objects {
		if o.kind == "User" && o.key == u["userPrincipalName"] {
			target = o.id
		}
	}
	if target == "" {
		t.Fatalf("the endpoint did not get %v", u["userPrincipalName"])
	}
	graphCall(t, ts, "DELETE", "/users/"+u["id"].(string), "") // gone, and no run sees it
	ts.Close()
	srv.Close()
	if _, err := os.Stat(filepath.Join(dir, "sync-links.json")); err != nil {
		t.Fatalf("the links are a file: %v", err)
	}
	_ = w.Close()

	again := openWorld(t, dir, nil)
	srv2 := graph.New(again, graph.ServerOptions{})
	defer srv2.Close()
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	before := len(scim.callsOf("POST", "/Users"))
	runNow(t, ts2, job)
	if dels := scim.callsOf("DELETE", "/Users/"+target); len(dels) != 1 {
		t.Errorf("a user that left while dolly was stopped is deleted: %d", len(dels))
	}
	if after := len(scim.callsOf("POST", "/Users")); after != before {
		t.Errorf("the links are back, so nothing is made again: %d to %d", before, after)
	}
}

func TestSyncRun_OnlyAssignedUsersWhenSyncAllIsFalse_AndAUserThatLeavesIsDisabled(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{})
	scim := newSCIM(t, "")
	sp, job := syncJobFor(t, ts, scim, "", `,{"key":"SyncAll","value":"False"}`, true)
	if exec := runNow(t, ts, job); exec["countExported"].(float64) != 0 || len(scim.callsOf("POST", "/")) != 0 {
		t.Fatalf("nothing is assigned, so nothing is sent: %v", exec)
	}
	_, list := graphCall(t, ts, "GET", "/users?$top=2", "")
	uid := listOf(list)[0]["id"].(string)
	s, out := graphCall(t, ts, "POST", "/servicePrincipals/"+sp+"/appRoleAssignedTo", `{"principalId":"`+uid+`","resourceId":"`+sp+`","appRoleId":"00000000-0000-0000-0000-000000000000"}`)
	if s != 201 {
		t.Fatalf("assign: %d %v", s, out)
	}
	runNow(t, ts, job)
	if posts := scim.callsOf("POST", "/Users"); len(posts) != 1 || posts[0].Body["userName"] != listOf(list)[0]["userPrincipalName"] {
		t.Fatalf("one assigned user: %+v", posts)
	}
	graphCall(t, ts, "DELETE", "/servicePrincipals/"+sp+"/appRoleAssignedTo/"+out["id"].(string), "")
	runNow(t, ts, job)
	patches := scim.callsOf("PATCH", "/Users/")
	if len(patches) != 1 || patches[0].Body["Operations"].([]any)[0].(map[string]any)["path"] != "active" || patches[0].Body["Operations"].([]any)[0].(map[string]any)["value"] != false {
		t.Errorf("a user that is out of scope is disabled: %+v", patches)
	}
	if len(scim.callsOf("DELETE", "/Users/")) != 0 {
		t.Error("a user that is only out of scope is not deleted")
	}
}

func TestSyncRun_RefusedCredentialsPutTheJobInQuarantine_AndAStartTakesItOut(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{})
	scim := newSCIM(t, "right")
	sp, job := syncJobFor(t, ts, scim, "wrong", "", true)
	exec := runNow(t, ts, job)
	if exec["state"] != "Failed" || exec["error"].(map[string]any)["code"] != "AuthenticationFailed" {
		t.Fatalf("the run: %v", exec)
	}
	st := jobStatus(t, ts, sp, job)
	q, _ := st["quarantine"].(map[string]any)
	if st["code"] != "Quarantine" || q["reason"] != "EncounteredQuarantineException" || q["nextAttempt"] == nil || q["seriesCount"].(float64) != 1 {
		t.Fatalf("status: %v", st)
	}
	graphCall(t, ts, "PUT", "/servicePrincipals/"+sp+"/synchronization/secrets", `{"value":[{"key":"BaseAddress","value":"`+scim.URL+`"},{"key":"SecretToken","value":"right"}]}`)
	graphCall(t, ts, "POST", "/servicePrincipals/"+sp+"/synchronization/jobs/"+job+"/start", "")
	if st := jobStatus(t, ts, sp, job); st["quarantine"] != nil {
		t.Errorf("a start takes a job out of quarantine: %v", st)
	}
	if exec := runNow(t, ts, job); exec["state"] != "Succeeded" {
		t.Errorf("with the right token: %v", exec)
	}
	if st := jobStatus(t, ts, sp, job); st["code"] != "Active" || st["quarantine"] != nil {
		t.Errorf("status: %v", st)
	}
}

func TestSyncRun_ARunNeedsABaseAddress_AndTheCredentialsCanBeChecked(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{})
	scim := newSCIM(t, "tok")
	_, app := graphCall(t, ts, "POST", "/applications", `{"displayName":"NoSecrets"}`)
	_, made := graphCall(t, ts, "POST", "/servicePrincipals", `{"appId":"`+app["appId"].(string)+`"}`)
	sp := made["id"].(string)
	_, j := graphCall(t, ts, "POST", "/servicePrincipals/"+sp+"/synchronization/jobs", `{"templateId":"scim"}`)
	job := j["id"].(string)
	if s := admin(t, ts, "POST", "/sync/jobs/"+job+"/run", "", nil); s != 400 {
		t.Errorf("a run with no BaseAddress: %d", s)
	}
	if s := admin(t, ts, "POST", "/sync/jobs/nope/run", "", nil); s != 404 {
		t.Errorf("a job that is not there: %d", s)
	}
	base := "/servicePrincipals/" + sp + "/synchronization/jobs/" + job + "/validateCredentials"
	good := `{"credentials":[{"key":"BaseAddress","value":"` + scim.URL + `"},{"key":"SecretToken","value":"tok"}]}`
	if s, out := graphCall(t, ts, "POST", base, good); s != 204 {
		t.Errorf("good credentials: %d %v", s, out)
	}
	bad := `{"credentials":[{"key":"BaseAddress","value":"` + scim.URL + `"},{"key":"SecretToken","value":"no"}]}`
	if s, out := graphCall(t, ts, "POST", base, bad); s != 400 || !strings.Contains(errText(out), "refused the credentials") {
		t.Errorf("bad credentials: %d %v", s, out)
	}
	if s, out := graphCall(t, ts, "POST", base, `{"credentials":[{"key":"BaseAddress","value":"ftp://x"}]}`); s != 400 || !strings.Contains(errText(out), "http or https") {
		t.Errorf("not http: %d %v", s, out)
	}
	if s, _ := graphCall(t, ts, "POST", base, `{"useSavedCredentials":true}`); s != 400 {
		t.Errorf("no saved credentials: %d", s)
	}
}

func TestSyncSchema_ReadReplaceAndPatch_AndTheMappingsAreUsed(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{})
	scim := newSCIM(t, "")
	sp, job := syncJobFor(t, ts, scim, "", "", false)
	base := "/servicePrincipals/" + sp + "/synchronization/jobs/" + job + "/schema"
	status, schema := graphCall(t, ts, "GET", base, "")
	rules, _ := schema["synchronizationRules"].([]any)
	dirs, _ := schema["directories"].([]any)
	if status != 200 || len(rules) != 2 || len(dirs) != 2 || schema["version"] == nil {
		t.Fatalf("the default schema: %d %v", status, schema)
	}
	// a rule that names a directory that is not there
	if s, out := graphCall(t, ts, "PATCH", base, `{"synchronizationRules":[{"name":"x","sourceDirectoryName":"nope","targetDirectoryName":"customappsso"}]}`); s != 400 || !strings.Contains(errText(out), "no such directory") {
		t.Errorf("a bad rule: %d %v", s, out)
	}
	if s, _ := graphCall(t, ts, "PATCH", base, `{"other":1}`); s != 400 {
		t.Errorf("a property that is not there: %d", s)
	}
	// a schema with one rule: users, with userName from the mail and a constant title
	custom := `{"directories":[{"name":"src"},{"name":"dst"}],"synchronizationRules":[{"name":"r","sourceDirectoryName":"src","targetDirectoryName":"dst","priority":1,"objectMappings":[
	  {"sourceObjectName":"User","targetObjectName":"urn:ietf:params:scim:schemas:core:2.0:User","enabled":true,"attributeMappings":[
	    {"targetAttributeName":"userName","matchingPriority":1,"source":{"type":"Attribute","expression":"ToLower([mail])"}},
	    {"targetAttributeName":"title","source":{"type":"Constant","name":"Staff"}},
	    {"targetAttributeName":"nickName","source":{"expression":"Join(\"-\", [givenName], \"x\")"}}]}]}]}`
	if s, out := graphCall(t, ts, "PUT", base, custom); s != 204 {
		t.Fatalf("put: %d %v", s, out)
	}
	_, got := graphCall(t, ts, "GET", base, "")
	if len(got["synchronizationRules"].([]any)) != 1 || got["version"] == schema["version"] {
		t.Errorf("the schema after a PUT: %v", got)
	}
	graphCall(t, ts, "POST", "/servicePrincipals/"+sp+"/synchronization/jobs/"+job+"/start", "")
	exec := runNow(t, ts, job)
	posts := scim.callsOf("POST", "/Users")
	if exec["state"] != "Succeeded" || len(posts) == 0 || len(scim.callsOf("POST", "/Groups")) != 0 {
		t.Fatalf("the run: %v, %d user posts", exec, len(posts))
	}
	b := posts[0].Body
	if mail, _ := b["userName"].(string); mail == "" || mail != strings.ToLower(mail) || b["title"] != "Staff" || !strings.HasSuffix(b["nickName"].(string), "-x") || b["active"] != nil {
		t.Errorf("the body follows the schema: %v", b)
	}
	// a function that dollycli does not have is an error of the entry, and the run goes on
	graphCall(t, ts, "PATCH", base, `{"synchronizationRules":[{"name":"r","sourceDirectoryName":"src","targetDirectoryName":"dst","objectMappings":[{"sourceObjectName":"User","targetObjectName":"u","attributeMappings":[{"targetAttributeName":"userName","source":{"expression":"NormalizeDiacritics([mail])"}}]}]}]}`)
	graphCall(t, ts, "POST", "/servicePrincipals/"+sp+"/synchronization/jobs/"+job+"/restart", "")
	exec = runNow(t, ts, job)
	if exec["state"] != "EntryLevelErrors" || exec["countEscrowed"].(float64) == 0 {
		t.Errorf("an unknown function: %v", exec)
	}
	var runs struct {
		Entries []struct{ Kind, Level, Message string }
	}
	admin(t, ts, "GET", "/sync/runs?kind=note&limit=5", "", &runs)
	if len(runs.Entries) == 0 || !strings.Contains(runs.Entries[0].Message, "NormalizeDiacritics is not supported") {
		t.Errorf("the log names the function: %+v", runs.Entries)
	}
}

func TestSyncSecrets_KeysAreChecked_AndTheValuesAreNotGiven(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{})
	_, app := graphCall(t, ts, "POST", "/applications", `{"displayName":"S"}`)
	_, made := graphCall(t, ts, "POST", "/servicePrincipals", `{"appId":"`+app["appId"].(string)+`"}`)
	url := "/servicePrincipals/" + made["id"].(string) + "/synchronization/secrets"
	if s, out := graphCall(t, ts, "PUT", url, `{"value":[{"key":"Nope","value":"x"}]}`); s != 400 || !strings.Contains(errText(out), "Nope") {
		t.Errorf("a key that is not there: %d %v", s, out)
	}
	if s, _ := graphCall(t, ts, "PUT", url, `{"value":"x"}`); s != 400 {
		t.Errorf("not a list: %d", s)
	}
	if s, _ := graphCall(t, ts, "PUT", "/servicePrincipals/11111111-1111-1111-1111-111111111111/synchronization/secrets", `{"value":[]}`); s != 404 {
		t.Errorf("a service principal that is not there: %d", s)
	}
	if s, _ := graphCall(t, ts, "PUT", url, `{"value":[{"key":"basaddress","value":"x"}]}`); s != 400 {
		t.Errorf("a key is a name of the list: %d", s)
	}
	if s, _ := graphCall(t, ts, "PUT", url, `{"value":[{"key":"baseaddress","value":"http://x"},{"key":"SecretToken","value":"s3cret"}]}`); s != 204 {
		t.Errorf("the case of a key does not matter: %d", s)
	}
	var jobs struct{ Jobs []map[string]any }
	_, _ = graphCall(t, ts, "POST", "/servicePrincipals/"+made["id"].(string)+"/synchronization/jobs", `{"templateId":"scim"}`)
	admin(t, ts, "GET", "/sync/jobs", "", &jobs)
	raw, _ := json.Marshal(jobs)
	if len(jobs.Jobs) != 1 || strings.Contains(string(raw), "s3cret") || !strings.Contains(string(raw), "SecretToken") {
		t.Errorf("the keys are shown, the values are not: %s", raw)
	}
}

func TestSyncSecrets_InMemoryOnlySwitch_AndTheLogOfTheRunsIsKept(t *testing.T) {
	dir := t.TempDir()
	w := openWorld(t, dir, nil)
	srv := graph.New(w, graph.ServerOptions{})
	ts := httptest.NewServer(srv.Handler())
	scim := newSCIM(t, "tok-persisted")

	// the default: the secrets are saved, with the token, in the state file
	sp, job := syncJobFor(t, ts, scim, "tok-persisted", "", true)
	runNow(t, ts, job)
	state, _ := os.ReadFile(filepath.Join(dir, "state.jsonl"))
	if !strings.Contains(string(state), "tok-persisted") {
		t.Fatal("by default the secrets are saved")
	}
	// the other mode: the token is not
	if s := admin(t, ts, "PUT", "/sync", `{"secretsInMemoryOnly":true}`, nil); s != 200 {
		t.Fatalf("settings: %d", s)
	}
	if s, _ := graphCall(t, ts, "PUT", "/servicePrincipals/"+sp+"/synchronization/secrets", `{"value":[{"key":"BaseAddress","value":"`+scim.URL+`"},{"key":"SecretToken","value":"tok-memory"}]}`); s != 204 {
		t.Fatal(s)
	}
	if exec := runNow(t, ts, job); exec["state"] == "" { // the new token is the one that the job uses: the endpoint refuses it
		t.Fatal(exec)
	}
	state, _ = os.ReadFile(filepath.Join(dir, "state.jsonl"))
	if strings.Contains(string(state), "tok-memory") || !strings.Contains(string(state), "in memory only") && !strings.Contains(string(state), `"syncRedacted":true`) {
		t.Fatalf("the token must stay out of the state file:\n%s", state)
	}
	var texts []string
	for _, e := range w.History() {
		texts = append(texts, e.Text())
	}
	if all := strings.Join(texts, "\n"); !strings.Contains(all, "the values are in memory only") || strings.Contains(all, "tok-memory") {
		t.Errorf("the history says it:\n%s", all)
	}

	// the log of the runs is a file next to the history
	var runs struct {
		Entries []struct{ Kind string }
		Total   int
		Max     int
		Kept    bool
	}
	admin(t, ts, "GET", "/sync/runs", "", &runs)
	if runs.Total < 2 || runs.Max != 50000 || !runs.Kept {
		t.Errorf("the log: %+v", runs)
	}
	ts.Close()
	srv.Close()
	if info, err := os.Stat(filepath.Join(dir, "sync-runs.jsonl")); err != nil || info.Size() == 0 {
		t.Fatalf("the log of the runs is a file: %v", err)
	}
	_ = w.Close()

	// a restart: the memory-only token is gone, and the log and the status of the job are back
	again := openWorld(t, dir, nil)
	srv2 := graph.New(again, graph.ServerOptions{})
	defer srv2.Close()
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	var jobs struct{ Jobs []map[string]any }
	admin(t, ts2, "GET", "/sync/jobs", "", &jobs)
	if len(jobs.Jobs) != 1 || len(jobs.Jobs[0]["secrets"].([]any)) != 0 {
		t.Errorf("the secrets of the memory-only mode are gone after a restart: %v", jobs.Jobs)
	}
	if st := jobStatus(t, ts2, sp, job); st["lastExecution"] == nil || st["code"] != "NotConfigured" {
		t.Errorf("the last run is read back from the log, and with no BaseAddress the job is not configured: %v", st)
	}
}

func TestSyncRun_TheTimerRunsAStartedJob(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{SyncTick: 20 * time.Millisecond})
	scim := newSCIM(t, "")
	if s := admin(t, ts, "PUT", "/sync", `{"interval":"150ms"}`, nil); s != 200 {
		t.Fatal(s)
	}
	if s := admin(t, ts, "PUT", "/sync", `{"interval":"soon"}`, nil); s != 400 {
		t.Errorf("an interval that is not a time: %d", s)
	}
	syncJobFor(t, ts, scim, "", "", true)
	deadline := time.Now().Add(15 * time.Second)
	for {
		var runs struct{ Total int }
		admin(t, ts, "GET", "/sync/runs?kind=run", "", &runs)
		var some struct{ Entries []struct{ Kind string } }
		admin(t, ts, "GET", "/sync/runs?kind=run", "", &some)
		if len(some.Entries) >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the timer did not run the job twice: %+v", some)
		}
		time.Sleep(50 * time.Millisecond)
	}
	// a paused job does not run
	var jobs struct{ Jobs []map[string]any }
	admin(t, ts, "GET", "/sync/jobs", "", &jobs)
	sp, job := jobs.Jobs[0]["servicePrincipal"].(string), jobs.Jobs[0]["job"].(map[string]any)["id"].(string)
	graphCall(t, ts, "POST", "/servicePrincipals/"+sp+"/synchronization/jobs/"+job+"/pause", "")
	time.Sleep(300 * time.Millisecond) // a run that was going on ends
	var a, b struct{ Entries []struct{ Kind string } }
	admin(t, ts, "GET", "/sync/runs?kind=run&limit=1000", "", &a)
	time.Sleep(500 * time.Millisecond)
	admin(t, ts, "GET", "/sync/runs?kind=run&limit=1000", "", &b)
	if len(a.Entries) != len(b.Entries) {
		t.Errorf("a paused job runs: %d to %d", len(a.Entries), len(b.Entries))
	}
}
