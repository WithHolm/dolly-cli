package graph_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/withholm/dolly-cli/graph"
)

const orgPath = "/organization/00000000-0000-0000-0000-000000000000/branding"

func pngOf(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

// putRaw puts bytes with a media type, and gives the status, the headers, and the body.
func putRaw(t *testing.T, ts *httptest.Server, method, path, mediaType string, body []byte, token bool) (int, http.Header, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, bytes.NewReader(body))
	if token {
		req.Header.Set("Authorization", "Bearer x")
	}
	if mediaType != "" {
		req.Header.Set("Content-Type", mediaType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, out
}

// The reads are checked against the real Graph (the sample tenant): the properties, the errors, and what it refuses.
func TestBranding_ReadAsTheRealGraphDoes(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	call := func(path string) (int, map[string]any) { return graphCall(t, ts, "GET", path, "") }

	code, b := call(orgPath)
	if code != 200 || b["@odata.context"] != "https://graph.microsoft.com/v1.0/$metadata#organization('00000000-0000-0000-0000-000000000000')/branding/$entity" || b["id"] != "0" {
		t.Fatalf("get: %d %v", code, b)
	}
	for _, name := range []string{"backgroundColor", "backgroundImageRelativeUrl", "bannerLogoRelativeUrl", "cdnList", "customAccountResetCredentialsUrl", "customCannotAccessYourAccountText",
		"customCannotAccessYourAccountUrl", "customForgotMyPasswordText", "customPrivacyAndCookiesText", "customPrivacyAndCookiesUrl", "customResetItNowText", "customTermsOfUseText",
		"customTermsOfUseUrl", "faviconRelativeUrl", "customCSSRelativeUrl", "headerBackgroundColor", "signInPageText", "squareLogoRelativeUrl", "squareLogoDarkRelativeUrl",
		"usernameHintText", "headerLogoRelativeUrl", "loginPageTextVisibilitySettings", "contentCustomization", "loginPageLayoutConfiguration"} {
		if _, has := b[name]; !has {
			t.Errorf("the branding has no %s", name)
		}
	}
	if b["backgroundColor"] != "" || b["usernameHintText"] != "" || b["bannerLogoRelativeUrl"] != nil {
		t.Errorf("the defaults: %v", b)
	}
	if cdn, _ := b["cdnList"].([]any); len(cdn) != 1 || cdn[0] != strings.TrimPrefix(ts.URL, "http://") {
		t.Errorf("cdnList is the host of dollycli: %v", b["cdnList"])
	}
	if f, _ := b["loginPageTextVisibilitySettings"].(map[string]any); len(f) != 6 || f["hideTermsOfUse"] != nil {
		t.Errorf("the flags: %v", b["loginPageTextVisibilitySettings"])
	}
	if l, _ := b["loginPageLayoutConfiguration"].(map[string]any); len(l) != 3 {
		t.Errorf("the layout: %v", b["loginPageLayoutConfiguration"])
	}

	code, list := call(orgPath + "/localizations")
	items, _ := list["value"].([]any)
	if code != 200 || len(items) != 1 || items[0].(map[string]any)["id"] != "0" || list["@odata.context"] != "https://graph.microsoft.com/v1.0/$metadata#organization('00000000-0000-0000-0000-000000000000')/branding/localizations" {
		t.Errorf("list: %d %v", code, list)
	}
	code, sel := call(orgPath + "/localizations?$select=id,backgroundColor")
	if code != 200 || len(sel["value"].([]any)[0].(map[string]any)) != 2 || !strings.HasSuffix(sel["@odata.context"].(string), "/branding/localizations(id,backgroundColor)") {
		t.Errorf("select: %d %v", code, sel)
	}
	if code, d := call(orgPath + "/localizations/default"); code != 200 || d["id"] != "0" {
		t.Errorf("default is 0: %d %v", code, d)
	}

	for path, want := range map[string]string{
		orgPath + "/localizations/0000":                  "Invalid locale id value 0000. It must be a valid ISO-639 locale.",
		orgPath + "/localizations/bannerLogo":            "Invalid locale id value bannerLogo. It must be a valid ISO-639 locale.",
		orgPath + "/localizations/$count":                "Raw count (/$count) is not supported because it is used with the unsupported property 'localizations'.",
		orgPath + "/localizations?$filter=id%20eq%20'0'": "A resource of type 'Microsoft.DirectoryServices.OrganizationalBrandingProperties' was found in a resource set",
		orgPath + "/localizations?$orderby=id":           "Sorting is not supported for tenant queries.",
		"/organization/other/branding":                   "Invalid tenant identifier; it must match that of the requested tenant.",
		orgPath + "/bannerLogo":                          "Invalid locale id value bannerLogo. It must be a valid ISO-639 locale.",
	} {
		if code, bad := call(path); code != 400 || !strings.HasPrefix(errText(bad), want) {
			t.Errorf("%s: %d %q", path, code, errText(bad))
		}
	}
	// The real Graph names the organization, not the locale, in this text (checked: the sample tenant has no en-US,
	// and GET .../branding/localizations/en-US/bannerLogo there gives this 404 with the id of its organization).
	const missing = "Resource '00000000-0000-0000-0000-000000000000' does not exist or one of its queried reference-property objects are not present."
	for _, p := range []string{"/localizations/en-US", "/localizations/en-US/bannerLogo"} {
		if code, bad := call(orgPath + p); code != 404 || errCode(bad) != "Request_ResourceNotFound" || errText(bad) != missing {
			t.Errorf("a locale that is not there (%s): %d %v", p, code, bad)
		}
	}
	// a stream that is not set is an empty 200 (checked)
	if code, _, body := putRaw(t, ts, "GET", "/v1.0"+orgPath+"/localizations/0/headerLogo", "", nil, true); code != 200 || len(body) != 0 {
		t.Errorf("an image that is not set: %d %d bytes", code, len(body))
	}
}

// Put the images and the texts, read them back, and fetch an image from the host of cdnList, as a tool does.
func TestBranding_WriteReadAndTheCDN(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	call := func(method, path, body string) (int, map[string]any) { return graphCall(t, ts, method, path, body) }

	code, _ := call("PATCH", orgPath, `{"signInPageText":"Call 555","usernameHintText":"first.last@contoso.com","backgroundColor":"#0078D4","customTermsOfUseUrl":"https://contoso.com/terms","loginPageTextVisibilitySettings":{"hideTermsOfUse":true}}`)
	if code != 204 {
		t.Fatalf("patch: %d", code)
	}
	_, b := call("GET", orgPath, "")
	if b["signInPageText"] != "Call 555" || b["backgroundColor"] != "#0078D4" || b["loginPageTextVisibilitySettings"].(map[string]any)["hideTermsOfUse"] != true {
		t.Errorf("after patch: %v", b)
	}
	call("PATCH", orgPath, `{"loginPageTextVisibilitySettings":{"hidePrivacyAndCookies":true}}`)
	_, b = call("GET", orgPath, "")
	if f := b["loginPageTextVisibilitySettings"].(map[string]any); f["hideTermsOfUse"] != true || f["hidePrivacyAndCookies"] != true {
		t.Errorf("the flags are merged: %v", f)
	}
	call("PATCH", orgPath, `{"signInPageText":null}`)
	if _, b = call("GET", orgPath, ""); b["signInPageText"] != nil {
		t.Errorf("null clears a text: %v", b["signInPageText"])
	}

	logo := pngOf(245, 36)
	path := "/v1.0" + orgPath + "/localizations/0/bannerLogo"
	if code, _, _ := putRaw(t, ts, "PUT", path, "image/png", logo, true); code != 204 {
		t.Fatalf("put: %d", code)
	}
	_, b = call("GET", orgPath, "")
	rel, _ := b["bannerLogoRelativeUrl"].(string)
	if !strings.HasPrefix(rel, "00000000-0000-0000-0000-000000000000/logintenantbranding/0/bannerlogo?ts=") {
		t.Fatalf("the relative url: %v", b["bannerLogoRelativeUrl"])
	}
	if code, h, body := putRaw(t, ts, "GET", path, "", nil, true); code != 200 || !bytes.Equal(body, logo) || h.Get("Content-Type") != "image/*" {
		t.Errorf("get the stream: %d %v %d bytes", code, h.Get("Content-Type"), len(body))
	}
	// the CDN: host of cdnList + relative URL, with no token
	cdn := b["cdnList"].([]any)[0].(string)
	if code, h, body := putRaw(t, ts, "GET", "/"+rel, "", nil, false); code != 200 || !bytes.Equal(body, logo) || h.Get("Content-Type") != "image/png" || cdn == "" {
		t.Errorf("cdn: %d %v %d bytes", code, h.Get("Content-Type"), len(body))
	}
	if code, _, _ := putRaw(t, ts, "GET", "/00000000-0000-0000-0000-000000000000/logintenantbranding/0/headerlogo", "", nil, false); code != 404 {
		t.Errorf("an image that is not set is not on the CDN: %d", code)
	}

	// a default branding that has an image is not deleted, and one with no image is
	if code, bad := call("DELETE", orgPath, ""); code != 400 {
		t.Errorf("delete with an image: %d %v", code, bad)
	}
	if code, _, _ := putRaw(t, ts, "DELETE", path, "", nil, true); code != 204 {
		t.Errorf("remove the image: %d", code)
	}
	if _, b = call("GET", orgPath, ""); b["bannerLogoRelativeUrl"] != nil {
		t.Errorf("after the removal: %v", b["bannerLogoRelativeUrl"])
	}
}

// A localization: add, change, put an image, and the order of delete.
func TestBranding_Localizations(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	call := func(method, path, body string) (int, map[string]any) { return graphCall(t, ts, method, path, body) }

	code, l := call("POST", orgPath+"/localizations", `{"id":"fr-FR","signInPageText":"Bonjour"}`)
	if code != 201 || l["id"] != "fr-FR" || l["signInPageText"] != "Bonjour" || !strings.HasSuffix(l["@odata.context"].(string), "/branding/localizations/$entity") {
		t.Fatalf("create: %d %v", code, l)
	}
	if code, _ := call("POST", orgPath+"/localizations", `{"id":"fr-FR"}`); code != 400 {
		t.Errorf("a second time: %d", code)
	}
	if code, _ := call("POST", orgPath+"/localizations", `{"id":"0"}`); code != 400 {
		t.Errorf("the default is there: %d", code)
	}
	if code, bad := call("POST", orgPath+"/localizations", `{"id":"12345"}`); code != 400 || !strings.HasPrefix(errText(bad), "Invalid locale id value") {
		t.Errorf("not a locale: %d %v", code, bad)
	}
	_, list := call("GET", orgPath+"/localizations", "")
	if items := list["value"].([]any); len(items) != 2 || items[0].(map[string]any)["id"] != "0" {
		t.Errorf("list: %v", list)
	}
	if code, _ := call("PATCH", orgPath+"/localizations/fr-FR", `{"signInPageText":"Salut"}`); code != 204 {
		t.Errorf("patch: %d", code)
	}
	if _, g := call("GET", orgPath+"/localizations/fr-FR", ""); g["signInPageText"] != "Salut" {
		t.Errorf("get: %v", g)
	}
	if code, _, _ := putRaw(t, ts, "PUT", "/v1.0"+orgPath+"/localizations/fr-FR/favicon", "image/png", pngOf(16, 16), true); code != 204 {
		t.Errorf("put favicon: %d", code)
	}
	if code, bad := call("DELETE", orgPath+"/localizations/fr-FR", ""); code != 400 {
		t.Errorf("delete with an image: %d %v", code, bad)
	}
	putRaw(t, ts, "DELETE", "/v1.0"+orgPath+"/localizations/fr-FR/favicon", "", nil, true)
	if code, _ := call("DELETE", orgPath+"/localizations/fr-FR", ""); code != 204 {
		t.Errorf("delete: %d", code)
	}
	if code, _ := call("GET", orgPath+"/localizations/fr-FR", ""); code != 404 {
		t.Errorf("it is gone: %d", code)
	}
}

// The limits of the pages of Learn (the texts of the errors are guesses).
func TestBranding_TheLimitsOfLearn(t *testing.T) {
	ts, _, _ := startServer(t, graph.ServerOptions{})
	put := func(name, mediaType string, body []byte) int {
		code, _, _ := putRaw(t, ts, "PUT", "/v1.0"+orgPath+"/localizations/0/"+name, mediaType, body, true)
		return code
	}
	for what, got := range map[string]int{
		"banner too large":     put("bannerLogo", "image/png", pngOf(300, 36)),
		"square too large":     put("squareLogo", "image/png", pngOf(241, 240)),
		"background too large": put("backgroundImage", "image/png", pngOf(1921, 1080)),
		"a text as an image":   put("bannerLogo", "text/plain", []byte("x")),
		"not an image":         put("bannerLogo", "image/png", []byte("not a png")),
		"an image as css":      put("customCSS", "image/png", pngOf(1, 1)),
		"css too large":        put("customCSS", "text/css", bytes.Repeat([]byte("a"), 26*1024)),
	} {
		if got != 400 {
			t.Errorf("%s: %d", what, got)
		}
	}
	if code := put("customCSS", "text/css", []byte("body{}")); code != 204 {
		t.Errorf("css: %d", code)
	}
	if code := put("squareLogo", "image/png", pngOf(240, 240)); code != 204 {
		t.Errorf("square: %d", code)
	}
	for body, want := range map[string]string{
		`{"signInPageText":"` + strings.Repeat("a", 1025) + `"}`: "1024",
		`{"usernameHintText":"` + strings.Repeat("a", 65) + `"}`: "64",
		`{"customTermsOfUseUrl":"not a url"}`:                    "URL",
		`{"backgroundColor":"blue"}`:                             "color",
		`{"bannerLogo":"x"}`:                                     "stream",
		`{"cdnList":["x"]}`:                                      "cannot be changed",
		`{"loginPageTextVisibilitySettings":{"nope":true}}`:      "not known",
	} {
		if code, bad := graphCall(t, ts, "PATCH", orgPath, body); code != 400 || !strings.Contains(errText(bad), want) {
			t.Errorf("%s: %d %q", body, code, errText(bad))
		}
	}
}

// The history, a restart, and a rollback, as for the other data.
func TestBranding_AreInTheHistorySurviveARestartAndRollBack(t *testing.T) {
	dir := t.TempDir()
	world, err := graph.Open(dir, graph.OpenOptions{Users: 10, Seed: 1, Profile: graph.AcmeProfile()})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(graph.New(world, graph.ServerOptions{}).Handler())
	before := len(world.History())
	graphCall(t, ts, "PATCH", orgPath, `{"signInPageText":"Hello"}`)
	graphCall(t, ts, "POST", orgPath+"/localizations", `{"id":"de-DE"}`)
	logo := pngOf(100, 20)
	putRaw(t, ts, "PUT", "/v1.0"+orgPath+"/localizations/0/bannerLogo", "image/png", logo, true)

	var texts []string
	for _, e := range world.History() {
		texts = append(texts, e.Text())
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{"Changed the branding 0: signInPageText = Hello", "Added the branding for the locale de-DE", "Set bannerLogo of the branding 0"} {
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
	_, b := graphCall(t, ts, "GET", orgPath, "")
	if b["signInPageText"] != "Hello" || b["bannerLogoRelativeUrl"] == nil {
		t.Errorf("after a restart: %v", b)
	}
	if code, _, body := putRaw(t, ts, "GET", "/v1.0"+orgPath+"/localizations/0/bannerLogo", "", nil, true); code != 200 || !bytes.Equal(body, logo) {
		t.Errorf("the image after a restart: %d %d bytes", code, len(body))
	}
	if code, _ := graphCall(t, ts, "GET", orgPath+"/localizations/de-DE", ""); code != 200 {
		t.Errorf("the localization after a restart: %d", code)
	}

	if err := again.Rollback(before, graph.Actor{Source: "admin"}); err != nil {
		t.Fatal(err)
	}
	_, b = graphCall(t, ts, "GET", orgPath, "")
	if b["signInPageText"] != nil || b["bannerLogoRelativeUrl"] != nil {
		t.Errorf("a rollback takes the changes away: %v", b)
	}
	if code, _ := graphCall(t, ts, "GET", orgPath+"/localizations/de-DE", ""); code != 404 {
		t.Errorf("and the localization: %d", code)
	}
}
