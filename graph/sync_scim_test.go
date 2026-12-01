package graph_test

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/withholm/dolly-cli/graph"
)

// A job can provision to dollycli itself: the SCIM target at graph.ScimPath. The target is a lenient test double (see docs/scim-server.md): it says that a job
// and its mappings work, not that an app of the user accepts them.

func targetCalls(t *testing.T, ts *httptest.Server, method string) int {
	t.Helper()
	var out struct {
		Requests []struct{ Method string }
	}
	if s := admin(t, ts, "GET", "/sync/target/requests", "", &out); s != 200 {
		t.Fatalf("requests: %d", s)
	}
	n := 0
	for _, r := range out.Requests {
		if r.Method == method {
			n++
		}
	}
	return n
}

func TestScimTarget_AJobProvisionsToDollycliItself(t *testing.T) {
	ts, srv := newSyncServer(t, graph.ServerOptions{})
	users, groups := srv.World().Snapshot().Users, srv.World().Snapshot().Groups
	self := &scimServer{Server: &httptest.Server{URL: ts.URL + graph.ScimPath}} // only its address is used
	_, job := syncJobFor(t, ts, self, "any-token", "", true)

	exec := runNow(t, ts, job)
	if exec["state"] != "Succeeded" || exec["countEscrowed"].(float64) != 0 {
		t.Fatalf("the first run: %v", exec)
	}
	var target struct{ Users, Groups int }
	admin(t, ts, "GET", "/sync/target", "", &target)
	if target.Users != users || target.Groups != groups {
		t.Fatalf("the target has %d users and %d groups, want %d and %d", target.Users, target.Groups, users, groups)
	}
	var list struct {
		Resources []map[string]any
	}
	admin(t, ts, "GET", "/sync/target/users", "", &list)
	if u := list.Resources[0]; u["userName"] == nil || u["active"] != true || u["id"] == nil || u["meta"] == nil {
		t.Errorf("a user in the target: %v", u)
	}

	// a second run has nothing to send
	posts, patches := targetCalls(t, ts, "POST"), targetCalls(t, ts, "PATCH")
	runNow(t, ts, job)
	if targetCalls(t, ts, "POST") != posts || targetCalls(t, ts, "PATCH") != patches {
		t.Errorf("the second run sent a change")
	}

	// a change in Graph is a PATCH, and a user that is deleted is deleted in the target
	_, ul := graphCall(t, ts, "GET", "/users?$top=2&$select=id,userPrincipalName", "")
	first := ul["value"].([]any)[0].(map[string]any)["id"].(string)
	second := ul["value"].([]any)[1].(map[string]any)["id"].(string)
	if s, out := graphCall(t, ts, "PATCH", "/users/"+first, `{"jobTitle":"Chief of tests"}`); s != 204 {
		t.Fatalf("patch user: %d %v", s, out)
	}
	if s, _ := graphCall(t, ts, "DELETE", "/users/"+second, ""); s != 204 {
		t.Fatalf("delete user: %d", s)
	}
	runNow(t, ts, job)
	if targetCalls(t, ts, "PATCH") == patches || targetCalls(t, ts, "DELETE") != 1 {
		t.Errorf("after a change: %d patches (was %d), %d deletes", targetCalls(t, ts, "PATCH"), patches, targetCalls(t, ts, "DELETE"))
	}
	admin(t, ts, "GET", "/sync/target/users", "", &list)
	found := false
	for _, u := range list.Resources {
		found = found || u["title"] == "Chief of tests"
	}
	if !found || len(list.Resources) != users-1 {
		t.Errorf("the target has %d users (want %d), and the title is there: %v", len(list.Resources), users-1, found)
	}

	// the target is emptied, and a run makes everything again
	if s := admin(t, ts, "DELETE", "/sync/target", "", nil); s != 204 {
		t.Errorf("delete target: %d", s)
	}
	admin(t, ts, "GET", "/sync/target", "", &target)
	if target.Users != 0 || target.Groups != 0 {
		t.Errorf("after the delete: %+v", target)
	}
}

func TestScimTarget_NeedsABearerToken_AndTheAddressIsInTheSettings(t *testing.T) {
	ts, srv := newSyncServer(t, graph.ServerOptions{})
	srv.SetGraphURL(ts.URL + graph.BasePath)
	var settings struct {
		ScimURL string `json:"scimUrl"`
	}
	admin(t, ts, "GET", "/sync", "", &settings)
	if settings.ScimURL != ts.URL+graph.ScimPath {
		t.Errorf("scimUrl = %q", settings.ScimURL)
	}
	res, err := ts.Client().Get(settings.ScimURL + "/Users")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Errorf("no token: %d", res.StatusCode)
	}
	// a call to the target is not a Graph call: it is not in the call log
	if strings.Contains(res.Header.Get("Content-Type"), "odata") {
		t.Errorf("the answer is Graph's: %v", res.Header)
	}
}

// The scoping filter of an object mapping (Learn: filter, filterGroup, filterClause): the groups are "or", and the clauses of a group are "and".
func TestSyncRun_AScopingFilterKeepsOutTheUsersThatDoNotPass_AndTheOnesThatLeaveAreDisabled(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{})
	scim := newSCIM(t, "")
	sp, job := syncJobFor(t, ts, scim, "", "", true)
	base := "/servicePrincipals/" + sp + "/synchronization/jobs/" + job + "/schema"

	_, list := graphCall(t, ts, "GET", "/users?$top=999&$select=id,department", "")
	byDept := map[string]int{}
	for _, u := range listOf(list) {
		if d, _ := u["department"].(string); d != "" {
			byDept[d]++
		}
	}
	var dept string
	for d := range byDept {
		dept = d
		break
	}
	if dept == "" {
		t.Fatal("no user has a department")
	}
	setScope := func(scope string) {
		t.Helper()
		_, schema := graphCall(t, ts, "GET", base, "")
		for _, r := range schema["synchronizationRules"].([]any) {
			for _, m := range r.(map[string]any)["objectMappings"].([]any) {
				if mm := m.(map[string]any); mm["sourceObjectName"] == "User" {
					var v any
					if err := json.Unmarshal([]byte(scope), &v); err != nil {
						t.Fatal(err)
					}
					mm["scope"] = v
				}
			}
		}
		body, _ := json.Marshal(schema)
		if s, out := graphCall(t, ts, "PUT", base, string(body)); s != 204 {
			t.Fatalf("put schema: %d %v", s, out)
		}
	}
	clause := func(attr, op string, values ...string) string {
		vs, _ := json.Marshal(values)
		return `{"sourceOperandName":"` + attr + `","operatorName":"` + op + `","targetOperand":{"values":` + string(vs) + `}}`
	}

	// one group: department equals the one we picked. The users of other departments are not sent.
	setScope(`{"groups":[{"name":"d","clauses":[` + clause("department", "EQUALS", dept) + `]}]}`)
	exec := runNow(t, ts, job)
	if got := len(scim.callsOf("POST", "/Users")); got != byDept[dept] || exec["countEscrowed"].(float64) != 0 {
		t.Fatalf("users sent: %d, want %d (%v)", got, byDept[dept], exec)
	}

	// two groups are "or": the department, or a department that is not there. Nothing more is sent.
	setScope(`{"groups":[{"clauses":[` + clause("department", "EQUALS", dept) + `]},{"clauses":[` + clause("department", "EQUALS", "Nowhere") + `]}]}`)
	runNow(t, ts, job)
	if got := len(scim.callsOf("POST", "/Users")); got != byDept[dept] {
		t.Errorf("a group with no match changed what is sent: %d", got)
	}

	// two clauses of a group are "and": the department and a pattern that no name has. Nobody passes, so the ones sent are disabled.
	setScope(`{"groups":[{"clauses":[` + clause("department", "EQUALS", dept) + `,` + clause("displayName", "REGEX MATCH", "^#nobody#$") + `]}]}`)
	runNow(t, ts, job)
	disabled := 0
	for _, c := range scim.callsOf("PATCH", "/Users/") {
		if op := c.Body["Operations"].([]any)[0].(map[string]any); op["path"] == "active" && op["value"] == false {
			disabled++
		}
	}
	if disabled != byDept[dept] {
		t.Errorf("users disabled: %d, want %d", disabled, byDept[dept])
	}

	// a clause that cannot be read is a failed entry, and a schema with a broken scope is refused
	if s, out := graphCall(t, ts, "PATCH", base, `{"synchronizationRules":[{"name":"r","sourceDirectoryName":"Azure Active Directory","targetDirectoryName":"customappsso","objectMappings":[{"sourceObjectName":"User","targetObjectName":"urn:x","scope":{"groups":[{"clauses":[{"operatorName":"EQUALS"}]}]}}]}]}`); s != 400 || !strings.Contains(errText(out), "sourceOperandName") {
		t.Errorf("a clause with no attribute: %d %v", s, out)
	}
}

// The admin API changes some of the secrets and keeps the others, and gives back the values that are settings (and never the token).
func TestSyncSecrets_TheAdminAPIMergesThem_AndGivesTheSettingsBack(t *testing.T) {
	ts, _ := newSyncServer(t, graph.ServerOptions{})
	scim := newSCIM(t, "tok")
	sp, _ := syncJobFor(t, ts, scim, "tok", "", false)
	if s := admin(t, ts, "PATCH", "/sync/service-principals/"+sp+"/secrets", `{"SyncAll":"False"}`, nil); s != 204 {
		t.Fatalf("merge: %d", s)
	}
	var jobs struct {
		Jobs []struct {
			Secrets []string
			Values  map[string]string
		}
	}
	admin(t, ts, "GET", "/sync/jobs", "", &jobs)
	j := jobs.Jobs[0]
	if j.Values["SyncAll"] != "False" || j.Values["BaseAddress"] != scim.URL || j.Values["SecretToken"] != "" || strings.Join(j.Secrets, ",") != "BaseAddress,SecretToken,SyncAll" {
		t.Errorf("after a merge: %v %v", j.Secrets, j.Values)
	}
	admin(t, ts, "PATCH", "/sync/service-principals/"+sp+"/secrets", `{"SyncAll":""}`, nil) // an empty value takes the key away
	jobs.Jobs = nil // a new decode into the same maps would keep the old keys
	admin(t, ts, "GET", "/sync/jobs", "", &jobs)
	if _, has := jobs.Jobs[0].Values["SyncAll"]; has || len(jobs.Jobs[0].Secrets) != 2 {
		t.Errorf("a key taken away: %v %v", jobs.Jobs[0].Secrets, jobs.Jobs[0].Values)
	}
	if s := admin(t, ts, "PATCH", "/sync/service-principals/"+sp+"/secrets", `{"Nope":"x"}`, nil); s != 400 {
		t.Errorf("a key that is not known: %d", s)
	}
	if s := admin(t, ts, "PATCH", "/sync/service-principals/nope/secrets", `{"SyncAll":"x"}`, nil); s != 404 {
		t.Errorf("a service principal that is not there: %d", s)
	}
}
