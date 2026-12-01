package graph_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/withholm/dolly-cli/graph"
)

// The reads are checked against the real Graph (the sample tenant): the properties of a domain, and what it refuses.
func TestDomains_ReadAsTheRealGraphDoes(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	call := func(path string) (int, map[string]any) { return graphCall(t, ts, "GET", path, "") }

	code, out := call("/domains")
	list, _ := out["value"].([]any)
	if code != 200 || len(list) < 2 || out["@odata.context"] != "https://graph.microsoft.com/v1.0/$metadata#domains" {
		t.Fatalf("list: %d %v", code, out)
	}
	for _, name := range []string{"authenticationType", "availabilityStatus", "id", "isAdminManaged", "isDefault", "isInitial", "isRoot", "isVerified", "supportedServices", "passwordValidityPeriodInDays", "passwordNotificationWindowInDays", "state"} {
		if _, has := list[0].(map[string]any)[name]; !has {
			t.Errorf("a domain has no %s: %v", name, list[0])
		}
	}
	initial := list[0].(map[string]any)
	if initial["isInitial"] != true || initial["isVerified"] != true || initial["isRoot"] != true || initial["passwordValidityPeriodInDays"] != float64(2147483647) || initial["authenticationType"] != "Managed" {
		t.Errorf("the initial domain: %v", initial)
	}
	id := initial["id"].(string)

	code, one := call("/domains/" + id)
	if code != 200 || one["@odata.context"] != "https://graph.microsoft.com/v1.0/$metadata#domains/$entity" || one["id"] != id {
		t.Errorf("get: %d %v", code, one)
	}
	if code, bad := call("/domains/nope.example.com"); code != 404 || errCode(bad) != "Request_ResourceNotFound" || errText(bad) != "Resource 'nope.example.com' does not exist or one of its queried reference-property objects are not present." {
		t.Errorf("404: %d %v", code, bad)
	}
	code, sel := call("/domains?$select=id,isDefault&$top=1")
	if code != 200 || sel["@odata.context"] != "https://graph.microsoft.com/v1.0/$metadata#domains(id,isDefault)" || len(sel["value"].([]any)) != 1 || len(sel["value"].([]any)[0].(map[string]any)) != 2 {
		t.Errorf("select: %d %v", code, sel)
	}
	for path, want := range map[string]string{
		"/domains?$filter=isDefault%20eq%20true": "Filtered searches against this resource are not supported.",
		"/domains?$orderby=id":                   "Sorting is not suported for Domain queries.",
		"/domains?$skip=1":                       "'$skip' is not supported by the service.",
		"/domains/$count":                        "Raw count (/$count) is not supported because it is used with the unsupported entity 'Domain'.",
		"/domains?$top=0":                        "Invalid page size specified: '0'. Must be between 1 and 999 inclusive.",
	} {
		if code, bad := call(path); code != 400 || !strings.HasPrefix(errText(bad), want) {
			t.Errorf("%s: %d %q", path, code, errText(bad))
		}
	}
	if code, c := call("/domains?$count=true"); code != 200 || c["@odata.count"] != nil {
		t.Errorf("$count=true is left out: %d %v", code, c)
	}
}

// Add a domain, look at its records, verify it, and see it in /organization: the calls of Learn, in their order.
func TestDomains_AddVerifyAndSeeItInTheOrganization(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	verified := func() []string {
		_, org := graphCall(t, ts, "GET", "/organization", "")
		var names []string
		for _, d := range org["value"].([]any)[0].(map[string]any)["verifiedDomains"].([]any) {
			names = append(names, d.(map[string]any)["name"].(string))
		}
		return names
	}
	before := verified()

	code, d := graphCall(t, ts, "POST", "/domains", `{"id":"Contoso.com"}`)
	if code != 201 || d["id"] != "contoso.com" || d["isVerified"] != false || d["isDefault"] != false || d["isInitial"] != false || d["isRoot"] != false || len(d["supportedServices"].([]any)) != 0 || d["@odata.context"] != "https://graph.microsoft.com/v1.0/$metadata#domains/$entity" {
		t.Fatalf("create: %d %v", code, d)
	}
	if got := verified(); len(got) != len(before) {
		t.Errorf("a domain that is not verified is not in verifiedDomains: %v", got)
	}
	if code, again := graphCall(t, ts, "POST", "/domains", `{"id":"contoso.com"}`); code != 400 {
		t.Errorf("a second time: %d %v", code, again)
	}

	code, recs := graphCall(t, ts, "GET", "/domains/contoso.com/verificationDnsRecords", "")
	rec := recs["value"].([]any)[0].(map[string]any)
	if code != 200 || rec["recordType"] != "Txt" || rec["label"] != "contoso.com" || !strings.HasPrefix(rec["text"].(string), "MS=ms") || rec["isOptional"] != false || rec["ttl"] != float64(3600) {
		t.Errorf("records: %d %v", code, recs)
	}

	code, v := graphCall(t, ts, "POST", "/domains/contoso.com/verify", "")
	if code != 200 || v["isVerified"] != true || v["isRoot"] != true || v["availabilityStatus"] != "AvailableImmediately" {
		t.Fatalf("verify: %d %v", code, v)
	}
	if got := verified(); len(got) != len(before)+1 || got[len(got)-1] != "contoso.com" {
		t.Errorf("verifiedDomains: %v (was %v)", got, before)
	}
	_, g := graphCall(t, ts, "GET", "/domains/contoso.com", "")
	if g["availabilityStatus"] != nil || g["isVerified"] != true {
		t.Errorf("availabilityStatus is only in the answer of verify: %v", g)
	}
	if code, _ := graphCall(t, ts, "POST", "/domains/nope.example.com/verify", ""); code != 404 {
		t.Errorf("verify of a domain that is not there: %d", code)
	}
}

// PATCH makes a domain the default one, and sets the services. DELETE refuses the initial and the default domain.
func TestDomains_DefaultServicesAndDelete(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	graphCall(t, ts, "POST", "/domains", `{"id":"contoso.com"}`)

	if code, bad := graphCall(t, ts, "PATCH", "/domains/contoso.com", `{"isDefault":true}`); code != 400 {
		t.Errorf("a domain that is not verified cannot be the default: %d %v", code, bad)
	}
	graphCall(t, ts, "POST", "/domains/contoso.com/verify", "")
	if code, _ := graphCall(t, ts, "PATCH", "/domains/contoso.com", `{"supportedServices":["Email","OfficeCommunicationsOnline"]}`); code != 204 {
		t.Errorf("services: %d", code)
	}
	_, d := graphCall(t, ts, "GET", "/domains/contoso.com", "")
	if s := d["supportedServices"].([]any); len(s) != 2 || s[0] != "Email" {
		t.Errorf("services: %v", d)
	}
	if code, bad := graphCall(t, ts, "PATCH", "/domains/contoso.com", `{"isVerified":false}`); code != 400 {
		t.Errorf("a property that cannot change: %d %v", code, bad)
	}

	_, all := graphCall(t, ts, "GET", "/domains", "")
	oldDefault := ""
	for _, x := range all["value"].([]any) {
		if x.(map[string]any)["isDefault"] == true {
			oldDefault = x.(map[string]any)["id"].(string)
		}
	}
	if code, _ := graphCall(t, ts, "DELETE", "/domains/"+oldDefault, ""); code != 400 {
		t.Errorf("the default domain cannot be deleted: %d", code)
	}
	if code, _ := graphCall(t, ts, "PATCH", "/domains/contoso.com", `{"isDefault":true}`); code != 204 {
		t.Errorf("make it the default: %d", code)
	}
	_, a := graphCall(t, ts, "GET", "/domains/contoso.com", "")
	_, b := graphCall(t, ts, "GET", "/domains/"+oldDefault, "")
	if a["isDefault"] != true || b["isDefault"] != false {
		t.Errorf("only one default: %v %v", a["isDefault"], b["isDefault"])
	}
	if code, bad := graphCall(t, ts, "DELETE", "/domains/contoso.com", ""); code != 400 {
		t.Errorf("it is the default now: %d %v", code, bad)
	}
	if code, _ := graphCall(t, ts, "PATCH", "/domains/"+oldDefault, `{"isDefault":true}`); code != 204 {
		t.Fatal("back")
	}
	if code, _ := graphCall(t, ts, "DELETE", "/domains/contoso.com", ""); code != 204 {
		t.Errorf("delete: %d", code)
	}
	if code, _ := graphCall(t, ts, "GET", "/domains/contoso.com", ""); code != 404 {
		t.Errorf("it is gone: %d", code)
	}
	if code, _ := graphCall(t, ts, "DELETE", "/domains/contoso.com", ""); code != 404 {
		t.Errorf("a second time: %d", code)
	}
	for _, c := range []string{`{}`, `{"id":""}`, `{"id":"not a domain"}`, `{"id":"nodot"}`, `{"id":"a.example.com","isDefault":true}`, `{"id":5}`} {
		if code, _ := graphCall(t, ts, "POST", "/domains", c); code != 400 {
			t.Errorf("POST %s: %d", c, code)
		}
	}
}

// A domain is in the history, is still there after a restart (a pending one too), and a rollback takes it away.
func TestDomains_AreInTheHistorySurviveARestartAndRollBack(t *testing.T) {
	dir := t.TempDir()
	world, err := graph.Open(dir, graph.OpenOptions{Users: 10, Seed: 1, Profile: graph.AcmeProfile()})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(graph.New(world, graph.ServerOptions{}).Handler())
	call := func(method, path, body string) int { c, _ := graphCall(t, ts, method, path, body); return c }
	before := len(world.History())

	call("POST", "/domains", `{"id":"contoso.com"}`)
	call("POST", "/domains", `{"id":"pending.example.com"}`)
	call("POST", "/domains/contoso.com/verify", "")
	call("PATCH", "/domains/contoso.com", `{"supportedServices":["Email"],"isDefault":true}`)

	var texts []string
	for _, e := range world.History() {
		texts = append(texts, e.Text())
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{"Added the domain contoso.com", "Verified the domain contoso.com", "Changed the domain contoso.com: isDefault = true, supportedServices = [Email]"} {
		if !strings.Contains(all, want) {
			t.Errorf("the history has no %q:\n%s", want, all)
		}
	}
	ts.Close()
	if err := world.Close(); err != nil {
		t.Fatal(err)
	}

	again, err := graph.Open(dir, graph.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	ts = httptest.NewServer(graph.New(again, graph.ServerOptions{}).Handler())
	defer ts.Close()
	_, c := graphCall(t, ts, "GET", "/domains/contoso.com", "")
	_, p := graphCall(t, ts, "GET", "/domains/pending.example.com", "")
	if c["isVerified"] != true || c["isDefault"] != true || len(c["supportedServices"].([]any)) != 1 || p["isVerified"] != false {
		t.Errorf("after a restart: %v %v", c, p)
	}
	if got := again.ListOrganizations()[0]["verifiedDomains"].([]any); len(got) < 2 {
		t.Errorf("verifiedDomains after a restart: %v", got)
	}

	if err := again.Rollback(before, graph.Actor{Source: "admin"}); err != nil {
		t.Fatal(err)
	}
	if code, _ := graphCall(t, ts, "GET", "/domains/contoso.com", ""); code != 404 {
		t.Errorf("a rollback takes the domain away: %d", code)
	}
	if code, _ := graphCall(t, ts, "GET", "/domains/pending.example.com", ""); code != 404 {
		t.Errorf("and the one that is not verified: %d", code)
	}
}

// A domain that a user has in the user principal name is not deleted (a guess: the text of the error was not checked).
func TestDomains_ADomainThatAUserHasIsNotDeleted(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	graphCall(t, ts, "POST", "/domains", `{"id":"contoso.com"}`)
	graphCall(t, ts, "POST", "/domains/contoso.com/verify", "")
	code, u := graphCall(t, ts, "POST", "/users", `{"accountEnabled":true,"displayName":"Ann","mailNickname":"ann","userPrincipalName":"ann@contoso.com","passwordProfile":{"password":"Xx-123456789abc!","forceChangePasswordNextSignIn":false}}`)
	if code != 201 {
		t.Fatalf("user: %d %v", code, u)
	}
	if code, bad := graphCall(t, ts, "DELETE", "/domains/contoso.com", ""); code != 400 || !strings.Contains(errText(bad), "ann@contoso.com") {
		t.Errorf("%d %v", code, bad)
	}
	graphCall(t, ts, "DELETE", "/users/"+u["id"].(string), "")
	if code, _ := graphCall(t, ts, "DELETE", "/domains/contoso.com", ""); code != 204 {
		t.Errorf("when the user is gone: %d", code)
	}
}
