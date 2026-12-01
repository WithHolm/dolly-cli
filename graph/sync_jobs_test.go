package graph_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/withholm/dolly-cli/graph"
)

// The synchronization jobs of a service principal. The shapes are from Microsoft Learn: the real Graph could not be asked (the sample tenant has no
// permission for it, and answers 401). See docs/synchronization.md.

func firstSP(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	_, out := graphCall(t, ts, "GET", "/servicePrincipals?$top=1", "")
	sps := listOf(out)
	if len(sps) == 0 {
		t.Fatalf("no service principal: %v", out)
	}
	return sps[0]["id"].(string)
}

func TestSyncJobs_TemplatesAndAnEmptyList(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	sp := firstSP(t, ts)
	status, out := graphCall(t, ts, "GET", "/servicePrincipals/"+sp+"/synchronization/templates", "")
	list := listOf(out)
	if status != 200 || len(list) != 1 || list[0]["id"] != "scim" || list[0]["factoryTag"] != "CustomSCIM" {
		t.Fatalf("templates: %d %v", status, out)
	}
	status, out = graphCall(t, ts, "GET", "/servicePrincipals/"+sp+"/synchronization/jobs", "")
	if status != 200 || len(listOf(out)) != 0 {
		t.Fatalf("jobs: %d %v", status, out)
	}
}

func TestSyncJobs_CreateGetStartPauseRestartDelete(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	sp := firstSP(t, ts)
	base := "/servicePrincipals/" + sp + "/synchronization/jobs"

	status, job := graphCall(t, ts, "POST", base, `{"templateId":"scim"}`)
	if status != 201 || job["templateId"] != "scim" || !strings.HasPrefix(job["id"].(string), "scim.") {
		t.Fatalf("create: %d %v", status, job)
	}
	id := job["id"].(string)
	state := func() (string, string) {
		t.Helper()
		status, got := graphCall(t, ts, "GET", base+"/"+id, "")
		if status != 200 {
			t.Fatalf("get: %d %v", status, got)
		}
		return got["schedule"].(map[string]any)["state"].(string), got["status"].(map[string]any)["code"].(string)
	}
	if s, c := state(); s != "Disabled" || c != "NotConfigured" {
		t.Errorf("a new job: schedule %s, status %s", s, c)
	}
	for _, step := range []struct{ action, schedule, code string }{
		{"start", "Active", "NotConfigured"}, {"pause", "Paused", "Paused"}, {"start", "Active", "NotConfigured"}, {"restart", "Active", "NotConfigured"},
	} {
		if s, out := graphCall(t, ts, "POST", base+"/"+id+"/"+step.action, ""); s != 204 {
			t.Fatalf("%s: %d %v", step.action, s, out)
		}
		if s, c := state(); s != step.schedule || c != step.code {
			t.Errorf("after %s: schedule %s, status %s", step.action, s, c)
		}
	}
	if _, out := graphCall(t, ts, "GET", base, ""); len(listOf(out)) != 1 {
		t.Errorf("list: %v", out)
	}
	if s, _ := graphCall(t, ts, "DELETE", base+"/"+id, ""); s != 204 {
		t.Errorf("delete: %d", s)
	}
	if s, _ := graphCall(t, ts, "GET", base+"/"+id, ""); s != 404 {
		t.Errorf("deleted: %d", s)
	}
	if s, _ := graphCall(t, ts, "POST", base+"/"+id+"/start", ""); s != 404 {
		t.Errorf("start of a deleted job: %d", s)
	}
}

func TestSyncJobs_Refusals(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	sp := firstSP(t, ts)
	base := "/servicePrincipals/" + sp + "/synchronization/jobs"
	if s, out := graphCall(t, ts, "POST", base, `{}`); s != 400 || !strings.Contains(errText(out), "templateId") {
		t.Errorf("no templateId: %d %v", s, out)
	}
	if s, out := graphCall(t, ts, "POST", base, `{"templateId":"nope"}`); s != 400 || !strings.Contains(errText(out), "nope") {
		t.Errorf("unknown template: %d %v", s, out)
	}
	if s, out := graphCall(t, ts, "POST", base, `{"templateId":"scim","other":1}`); s != 400 {
		t.Errorf("unknown property: %d %v", s, out)
	}
	missing := "/servicePrincipals/11111111-1111-1111-1111-111111111111/synchronization/"
	for _, p := range []string{"jobs", "templates", "jobs/x"} {
		if s, _ := graphCall(t, ts, "GET", missing+p, ""); s != 404 {
			t.Errorf("a service principal that is not there, %s: %d", p, s)
		}
	}
	if s, _ := graphCall(t, ts, "POST", missing+"jobs", `{"templateId":"scim"}`); s != 404 {
		t.Errorf("create for a service principal that is not there: %d", s)
	}
	if s, _ := graphCall(t, ts, "GET", base+"/nope", ""); s != 404 {
		t.Errorf("a job that is not there: %d", s)
	}
}

func TestSyncJobs_AreInTheHistory_SurviveARestart_RollBack_AndGoWithTheServicePrincipal(t *testing.T) {
	dir := t.TempDir()
	w := openWorld(t, dir, nil)
	srv := graph.New(w, graph.ServerOptions{})
	ts := httptest.NewServer(srv.Handler())
	sp := firstSP(t, ts)
	base := "/servicePrincipals/" + sp + "/synchronization/jobs"
	_, job := graphCall(t, ts, "POST", base, `{"templateId":"scim"}`)
	id := job["id"].(string)
	graphCall(t, ts, "POST", base+"/"+id+"/start", "")
	ts.Close()
	srv.Close()

	var texts []string
	var created int
	for _, e := range w.History() {
		texts = append(texts, e.Text())
		if e.Type == "syncjob.create" {
			created = e.Seq
		}
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{"Made the synchronization job " + id, "Did start on the synchronization job " + id} {
		if !strings.Contains(all, want) {
			t.Errorf("history must say %q:\n%s", want, all)
		}
	}

	// a restart: the job is there, and started
	_ = w.Close()
	again := openWorld(t, dir, nil)
	srv2 := graph.New(again, graph.ServerOptions{})
	defer srv2.Close()
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()
	_, got := graphCall(t, ts2, "GET", base+"/"+id, "")
	if got["schedule"].(map[string]any)["state"] != "Active" {
		t.Errorf("after a restart: %v", got)
	}

	// a rollback to before the job: it is gone
	if err := again.Rollback(created-1, person); err != nil {
		t.Fatal(err)
	}
	if s, _ := graphCall(t, ts2, "GET", base+"/"+id, ""); s != 404 {
		t.Errorf("after a rollback: %d", s)
	}
	// a rollback to the state after the start: it is back, started
	if err := again.Rollback(created+1, person); err != nil {
		t.Fatal(err)
	}
	if s, got := graphCall(t, ts2, "GET", base+"/"+id, ""); s != 200 || got["schedule"].(map[string]any)["state"] != "Active" {
		t.Errorf("after a rollback to the start: %d %v", s, got)
	}
}

func TestSyncJobs_ODataOptions(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	sp := firstSP(t, ts)
	base := "/servicePrincipals/" + sp + "/synchronization/jobs"
	for i := 0; i < 3; i++ {
		graphCall(t, ts, "POST", base, `{"templateId":"scim"}`)
	}
	_, out := graphCall(t, ts, "GET", base+"?$select=id,templateId&$top=2", "")
	list := listOf(out)
	if len(list) != 2 || out["@odata.nextLink"] == nil {
		t.Fatalf("$top: %v", out)
	}
	if _, has := list[0]["schedule"]; has || list[0]["templateId"] != "scim" {
		t.Errorf("$select: %v", list[0])
	}
	_, one := graphCall(t, ts, "GET", base+"/"+list[0]["id"].(string)+"?$select=id", "")
	if _, has := one["schedule"]; has || one["id"] != list[0]["id"] {
		t.Errorf("$select on one: %v", one)
	}
}

func TestSyncJobs_GoWhenTheServicePrincipalIsDeleted(t *testing.T) {
	dir := t.TempDir()
	w := openWorld(t, dir, nil)
	ts := httptest.NewServer(graph.New(w, graph.ServerOptions{}).Handler())
	defer ts.Close()
	_, app := graphCall(t, ts, "POST", "/applications", `{"displayName":"Provisioned"}`)
	_, sp := graphCall(t, ts, "POST", "/servicePrincipals", `{"appId":"`+app["appId"].(string)+`"}`)
	id := sp["id"].(string)
	graphCall(t, ts, "POST", "/servicePrincipals/"+id+"/synchronization/jobs", `{"templateId":"scim"}`)
	if s, _ := graphCall(t, ts, "DELETE", "/servicePrincipals/"+id, ""); s != 204 {
		t.Fatalf("delete: %d", s)
	}
	if len(w.SyncJobs) != 0 {
		t.Errorf("the jobs of a deleted service principal stay: %v", w.SyncJobs)
	}
}
