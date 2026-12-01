package repo

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg" // the logos and the background are read for their size
	_ "image/png"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// The branding of the organization: /organization/{id}/branding. It is how the sign-in pages of the tenant look. The default branding has the id "0"; a localization
// has the id of its locale (fr-FR).
//
// Checked against the real Graph (the sample tenant, GET): the properties and their order, the relative URLs (<folder>/logintenantbranding/<locale>/<illustration |
// bannerlogo | tilelogo | squarelogodark>?ts=<ticks>), cdnList, that a locale that is not one gives 400 and one that is not there gives 404, that a stream that is not set
// gives an empty 200, that a stream is only read below localizations/{locale}, that "default" is "0", and the refusals of /$count and $filter.
// From the pages of Learn: PATCH for the text, PUT for a stream (one at a time), the limits of length and size, and that a localization with images cannot be deleted.
// A guess: the texts of the errors of every write, the names of the relative URLs of the favicon, the header logo, and the CSS, and the minimum size of a background.

const (
	evBrandingUpdate = "branding.update"
	evBrandingCreate = "branding.create"
	evBrandingDelete = "branding.delete"
	evBrandingStream = "branding.stream"
)

// BrandingDefault is the id of the default branding.
const BrandingDefault = "0"

// BrandingStream is an image or the CSS of a branding: the bytes are a blob of the data folder.
type BrandingStream struct {
	Hash string `json:"hash"`
	Type string `json:"type"` // the media type that came with the bytes
	Ts   int64  `json:"ts"`   // ticks (of .NET), as in the ts of the relative URL
}

// BrandingLocale is the default branding or one localization.
type BrandingLocale struct {
	ID      string                    `json:"id"`
	Props   map[string]any            `json:"props,omitempty"`
	Streams map[string]BrandingStream `json:"streams,omitempty"`
}

// BrandingChange is the part of an event that is about the branding.
type BrandingChange struct {
	Locale string         `json:"locale"`
	Set    map[string]any `json:"set,omitempty"`
	Stream string         `json:"stream,omitempty"`
	Hash   string         `json:"hash,omitempty"` // empty with a stream: it was removed
	Type   string         `json:"type,omitempty"`
	Ts     int64          `json:"ts,omitempty"`
}

// BrandingStreams are the images and the CSS that a branding has, with the name of each in a relative URL.
var BrandingStreams = map[string]string{
	"backgroundImage": "illustration", "bannerLogo": "bannerlogo", "squareLogo": "tilelogo", "squareLogoDark": "squarelogodark", // checked
	"headerLogo": "headerlogo", "favicon": "favicon", "customCSS": "customcss", // a guess
}

var brandingStreamOrder = []string{"backgroundImage", "bannerLogo", "customCSS", "favicon", "headerLogo", "squareLogo", "squareLogoDark"}

// brandingText are the text properties that PATCH can change, with the longest value. The limits are from the pages of Learn.
var brandingText = map[string]int{
	"backgroundColor": 32, "headerBackgroundColor": 32, "signInPageText": 1024, "usernameHintText": 64,
	"customAccountResetCredentialsUrl": 128, "customCannotAccessYourAccountUrl": 128, "customPrivacyAndCookiesUrl": 128, "customTermsOfUseUrl": 128,
	"customCannotAccessYourAccountText": 256, "customForgotMyPasswordText": 256, "customPrivacyAndCookiesText": 256,
	"customResetItNowText": 256, "customTermsOfUseText": 256,
}

// the properties that have a fixed set of flags: they are merged
var brandingGroups = map[string][]string{
	"loginPageTextVisibilitySettings": {"hideCannotAccessYourAccount", "hideAccountResetCredentials", "hideTermsOfUse", "hidePrivacyAndCookies", "hideForgotMyPassword", "hideResetItNow"},
	"loginPageLayoutConfiguration":    {"layoutTemplateType", "isHeaderShown", "isFooterShown"},
}

// brandingOrder is the order of the properties in an answer, as the real Graph has it.
var brandingOrder = []string{"backgroundColor", "backgroundImageRelativeUrl", "bannerLogoRelativeUrl", "cdnList", "customAccountResetCredentialsUrl",
	"customCannotAccessYourAccountText", "customCannotAccessYourAccountUrl", "customForgotMyPasswordText", "customPrivacyAndCookiesText", "customPrivacyAndCookiesUrl",
	"customResetItNowText", "customTermsOfUseText", "customTermsOfUseUrl", "faviconRelativeUrl", "customCSSRelativeUrl", "headerBackgroundColor", "signInPageText",
	"squareLogoRelativeUrl", "squareLogoDarkRelativeUrl", "usernameHintText", "headerLogoRelativeUrl"}

var localeID = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// locales are the default branding and the localizations. A world that never changed its branding keeps none in the data, and has the default, with nothing set:
// so the seed data is what it was before there was a branding. The list that this gives is not to be changed: a write calls ensureBranding first.
func (w *World) locales() []*BrandingLocale {
	if w.BrandingGone {
		return nil
	}
	if w.Branding == nil {
		return []*BrandingLocale{{ID: BrandingDefault}}
	}
	return w.Branding
}

// ensureBranding keeps the default branding in the data, so a write can change it. Call it before the lookup, with the lock held. A tenant that deleted its default
// branding has none: a PATCH of the default makes it again (a guess, the page of Learn does not say).
func (w *World) ensureBranding() {
	if w.Branding == nil && !w.BrandingGone {
		w.Branding = []*BrandingLocale{{ID: BrandingDefault}}
	}
}

// brandingKey turns the id of a locale into the one that is kept: "default" is "0", and the letters of a locale are not case-sensitive.
func brandingKey(id string) string {
	if strings.EqualFold(id, "default") {
		return BrandingDefault
	}
	return id
}

func (w *World) findBranding(id string) *BrandingLocale {
	id = brandingKey(id)
	for _, l := range w.locales() {
		if strings.EqualFold(l.ID, id) {
			return l
		}
	}
	return nil
}

// brandingScope checks the id of the organization and of the locale, as Graph does, and finds the locale.
func (w *World) brandingScope(org, locale string) (*BrandingLocale, *apiError) {
	if !strings.EqualFold(str(w.Organization["id"]), org) {
		return nil, badRequest("Invalid tenant identifier; it must match that of the requested tenant.")
	}
	if locale == "" {
		return nil, nil
	}
	if brandingKey(locale) != BrandingDefault && !localeID.MatchString(locale) {
		return nil, api0("Request_UnsupportedQuery", "Invalid locale id value %s. It must be a valid ISO-639 locale.", locale)
	}
	l := w.findBranding(locale)
	if l == nil {
		// the real Graph names the organization here (it looks like a mistake of theirs, and it is copied)
		return nil, notFound("organization", str(w.Organization["id"]))
	}
	return l, nil
}

func api0(code, format string, args ...any) *apiError {
	return &apiError{Status: http.StatusBadRequest, Code: code, Message: fmt.Sprintf(format, args...)}
}

// brandingView makes the object of a branding as Graph gives it. host is the address of dollycli, which serves the images as a CDN does.
func (w *World) brandingView(l *BrandingLocale, host string) Object {
	o := Object{"id": l.ID}
	for _, k := range brandingOrder {
		switch k {
		case "cdnList":
			o[k] = []any{host}
		case "backgroundColor", "usernameHintText":
			o[k] = ""
			if v, ok := l.Props[k]; ok {
				o[k] = v
			}
		default:
			if name, isURL := strings.CutSuffix(k, "RelativeUrl"); isURL {
				o[k] = nil
				if s, ok := l.Streams[name]; ok {
					o[k] = fmt.Sprintf("%s/logintenantbranding/%s/%s?ts=%d", FakeTenantID, l.ID, BrandingStreams[name], s.Ts)
				}
				continue
			}
			if v, ok := l.Props[k]; ok {
				o[k] = v
			} else {
				o[k] = nil
			}
		}
	}
	for _, name := range []string{"loginPageTextVisibilitySettings", "loginPageLayoutConfiguration"} {
		g := Object{}
		for _, f := range brandingGroups[name] {
			g[f] = nil
			if m, ok := l.Props[name].(map[string]any); ok {
				if v, has := m[f]; has {
					g[f] = v
				}
			}
		}
		o[name] = g
	}
	o["contentCustomization"] = Object{"attributeCollectionRelativeUrl": nil, "registrationCampaignRelativeUrl": nil, "attributeCollection": []any{}, "registrationCampaign": []any{}}
	return o
}

// ListBranding gives the default branding and the localizations, the default first. (The real Graph lists the default as a localization too.)
func (w *World) ListBranding(org, host string) ([]Object, *apiError) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if _, e := w.brandingScope(org, ""); e != nil {
		return nil, e
	}
	var out []Object
	for _, l := range w.locales() {
		out = append(out, w.brandingView(l, host))
	}
	return out, nil
}

// GetBranding gives the default branding (locale "0"), or the localization with the id.
func (w *World) GetBranding(org, locale, host string) (Object, *apiError) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	l, e := w.brandingScope(org, locale)
	if e != nil {
		return nil, e
	}
	return w.brandingView(l, host), nil
}

// checkBrandingProps checks what PATCH or POST sets, and gives it in the form that is kept. It is checked against the limits of the pages of Learn.
func checkBrandingProps(props map[string]any, create bool) (map[string]any, *apiError) {
	set := map[string]any{}
	for name, v := range props {
		if name == "id" && create {
			continue
		}
		if limit, ok := brandingText[name]; ok {
			if v == nil {
				set[name] = nil
				continue
			}
			s, isText := v.(string)
			switch {
			case !isText:
				return nil, badRequest("The property '%s' must be text.", name)
			case utf8.RuneCountInString(s) > limit:
				return nil, badRequest("The property '%s' cannot be longer than %d characters.", name, limit) // a guess
			case strings.HasSuffix(name, "Url") && s != "" && (!strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") || !isASCII(s)):
				return nil, badRequest("The property '%s' must be a URL in ASCII.", name) // a guess
			case strings.HasSuffix(name, "Color") && s != "" && !colorValue.MatchString(s):
				return nil, badRequest("The property '%s' must be a color in hexadecimal format, for example #FFFFFF.", name) // a guess
			}
			set[name] = s
			continue
		}
		if flags, ok := brandingGroups[name]; ok {
			m, isObject := v.(map[string]any)
			if !isObject {
				return nil, badRequest("The property '%s' must be an object.", name)
			}
			for f, fv := range m {
				if !slices.Contains(flags, f) && f != "@odata.type" {
					return nil, badRequest("The property '%s' of '%s' is not known.", f, name) // a guess
				}
				if f == "@odata.type" {
					continue
				}
				if _, isBool := fv.(bool); !isBool && fv != nil && f != "layoutTemplateType" {
					return nil, badRequest("The property '%s' of '%s' must be true or false.", f, name)
				}
			}
			set[name] = m
			continue
		}
		if _, isStream := BrandingStreams[name]; isStream {
			return nil, badRequest("The property '%s' is a stream. Put it in a call of its own: PUT …/branding/localizations/{id}/%s.", name, name) // a guess
		}
		return nil, badRequest("The property '%s' of the branding cannot be changed.", name) // a guess
	}
	return set, nil
}

var colorValue = regexp.MustCompile(`^#[0-9A-Fa-f]{3}([0-9A-Fa-f]{3})?$`)

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func (l *BrandingLocale) apply(set map[string]any) {
	if l.Props == nil {
		l.Props = map[string]any{}
	}
	for k, v := range set {
		if _, merged := brandingGroups[k]; merged {
			cur, _ := l.Props[k].(map[string]any)
			next := map[string]any{}
			for f, fv := range cur {
				next[f] = fv
			}
			if m, ok := v.(map[string]any); ok {
				for f, fv := range m {
					if f != "@odata.type" {
						next[f] = fv
					}
				}
			}
			l.Props[k] = next
			continue
		}
		if v == nil {
			delete(l.Props, k)
			continue
		}
		l.Props[k] = v
	}
}

// UpdateBranding changes the text properties of a branding. The streams have a call of their own.
func (w *World) UpdateBranding(org, locale string, props map[string]any, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	if brandingKey(locale) == BrandingDefault && w.BrandingGone {
		w.BrandingGone = false // a change of the default makes it again
	}
	w.ensureBranding()
	l, e := w.brandingScope(org, locale)
	if e != nil {
		return e
	}
	set, e := checkBrandingProps(props, false)
	if e != nil {
		return e
	}
	if len(set) == 0 {
		return nil
	}
	l.apply(set)
	w.record(Event{Type: evBrandingUpdate, Actor: a, Branding: &BrandingChange{Locale: l.ID, Set: deepCopy(set)}})
	return nil
}

// CreateBranding adds a localization. The id is its locale; the default branding is "0" and is not made again.
func (w *World) CreateBranding(org string, props map[string]any, host string, a Actor) (Object, *apiError) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, e := w.brandingScope(org, ""); e != nil {
		return nil, e
	}
	w.ensureBranding()
	id, _ := props["id"].(string)
	switch {
	case id == "":
		return nil, badRequest("A value is required for property 'id' of resource 'OrganizationalBrandingLocalization'.") // a guess
	case brandingKey(id) == BrandingDefault || w.findBranding(id) != nil:
		return nil, badRequest("A localization with the id '%s' already exists.", id) // a guess
	case !localeID.MatchString(id):
		return nil, api0("Request_UnsupportedQuery", "Invalid locale id value %s. It must be a valid ISO-639 locale.", id)
	}
	set, e := checkBrandingProps(props, true)
	if e != nil {
		return nil, e
	}
	l := &BrandingLocale{ID: id}
	l.apply(set)
	w.Branding = append(w.Branding, l)
	w.record(Event{Type: evBrandingCreate, Actor: a, Branding: &BrandingChange{Locale: id, Set: deepCopy(set)}})
	return w.brandingView(l, host), nil
}

// DeleteBranding removes the default branding or a localization. Its images must be removed first (the page of Learn).
func (w *World) DeleteBranding(org, locale string, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureBranding()
	l, e := w.brandingScope(org, locale)
	if e != nil {
		return e
	}
	if len(l.Streams) > 0 {
		return badRequest("The branding has images. Remove them first, and then delete it.") // a guess
	}
	if l.ID == BrandingDefault && len(w.locales()) > 1 {
		return badRequest("The default branding has localizations. Delete them first, and then delete it.") // a guess
	}
	w.removeBranding(l.ID)
	w.record(Event{Type: evBrandingDelete, Actor: a, Branding: &BrandingChange{Locale: l.ID}})
	return nil
}

func (w *World) removeBranding(id string) {
	w.Branding = slices.DeleteFunc(slices.Clone(w.Branding), func(l *BrandingLocale) bool { return l.ID == id })
	if id == BrandingDefault {
		w.BrandingGone = true
	}
	if len(w.Branding) == 0 {
		w.Branding = nil
	}
}

// GetBrandingStream gives the bytes of an image, or of the CSS. A stream that is not set is empty (the real Graph gives an empty 200).
func (w *World) GetBrandingStream(org, locale, name string) ([]byte, string, *apiError) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	l, e := w.brandingScope(org, locale)
	if e != nil {
		return nil, "", e
	}
	if _, ok := BrandingStreams[name]; !ok {
		return nil, "", api0("BadRequest", "Resource not found for the segment '%s'.", name) // checked
	}
	s, ok := l.Streams[name]
	if !ok {
		return nil, "", nil
	}
	data, _ := w.loadBlob(s.Hash)
	return data, s.Type, nil
}

// brandingLimit is the largest size in pixels of an image, and of the file (0 is none), from the pages of Learn.
var brandingLimit = map[string]struct{ w, h, bytes int }{
	"bannerLogo": {245, 36, 0}, "headerLogo": {245, 36, 0}, "squareLogo": {240, 240, 10 * 1024}, "squareLogoDark": {240, 240, 10 * 1024}, "backgroundImage": {1920, 1080, 0},
}

// checkBrandingStream checks the bytes of a stream and the type that came with them.
func checkBrandingStream(name, mediaType string, data []byte) *apiError {
	mediaType = strings.ToLower(strings.TrimSpace(strings.SplitN(mediaType, ";", 2)[0]))
	if name == "customCSS" {
		if mediaType != "text/css" {
			return badRequest("The content of customCSS must be CSS (text/css).") // a guess
		}
		if len(data) > 25*1024 {
			return badRequest("The CSS cannot be larger than 25 KB.") // from Learn, the text is a guess
		}
		return nil
	}
	if mediaType != "image/png" && mediaType != "image/jpeg" && !(name == "favicon" && mediaType == "image/x-icon") {
		return badRequest("The image must be PNG or JPEG.") // from Learn, the text is a guess
	}
	lim := brandingLimit[name]
	if lim.bytes > 0 && len(data) > lim.bytes {
		return badRequest("The image cannot be larger than %d KB.", lim.bytes/1024) // from Learn, the text is a guess
	}
	if mediaType == "image/x-icon" {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return badRequest("The content is not a valid image.") // a guess
	}
	if lim.w > 0 && (cfg.Width > lim.w || cfg.Height > lim.h) {
		return badRequest("The image cannot be larger than %d x %d pixels.", lim.w, lim.h) // from Learn, the text is a guess
	}
	return nil
}

// PutBrandingStream sets an image or the CSS of a branding.
func (w *World) PutBrandingStream(org, locale, name, mediaType string, data []byte, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureBranding()
	l, e := w.brandingScope(org, locale)
	if e != nil {
		return e
	}
	if _, ok := BrandingStreams[name]; !ok {
		return api0("BadRequest", "Resource not found for the segment '%s'.", name)
	}
	if e := checkBrandingStream(name, mediaType, data); e != nil {
		return e
	}
	hash, err := w.storeBlob(data)
	if err != nil {
		return &apiError{Status: http.StatusInternalServerError, Code: "generalException", Message: "dollycli cannot keep the content: " + err.Error()}
	}
	mt := strings.ToLower(strings.TrimSpace(strings.SplitN(mediaType, ";", 2)[0]))
	ts := w.ticks()
	w.setStream(l, name, BrandingStream{Hash: hash, Type: mt, Ts: ts})
	w.record(Event{Type: evBrandingStream, Actor: a, Branding: &BrandingChange{Locale: l.ID, Stream: name, Hash: hash, Type: mt, Ts: ts}})
	return nil
}

// DeleteBrandingStream removes an image or the CSS.
func (w *World) DeleteBrandingStream(org, locale, name string, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.ensureBranding()
	l, e := w.brandingScope(org, locale)
	if e != nil {
		return e
	}
	if _, ok := BrandingStreams[name]; !ok {
		return api0("BadRequest", "Resource not found for the segment '%s'.", name)
	}
	if _, has := l.Streams[name]; !has {
		return nil
	}
	delete(l.Streams, name)
	w.record(Event{Type: evBrandingStream, Actor: a, Branding: &BrandingChange{Locale: l.ID, Stream: name}})
	return nil
}

func (w *World) setStream(l *BrandingLocale, name string, s BrandingStream) {
	if l.Streams == nil {
		l.Streams = map[string]BrandingStream{}
	}
	l.Streams[name] = s
}

// ticks is the time as the ts of a relative URL has it: 100 ns since the year 1.
func (w *World) ticks() int64 { return w.now().UnixNano()/100 + 621355968000000000 }

// BrandingImage gives the bytes that the CDN serves: /{tenant}/logintenantbranding/{locale}/{name}. The name is the one of the relative URL, in lower case.
func (w *World) BrandingImage(tenant, locale, name string) ([]byte, string, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	if !strings.EqualFold(tenant, str(w.Organization["id"])) {
		return nil, "", false
	}
	l := w.findBranding(locale)
	if l == nil {
		return nil, "", false
	}
	for stream, file := range BrandingStreams {
		if strings.EqualFold(file, name) {
			if s, ok := l.Streams[stream]; ok {
				data, _ := w.loadBlob(s.Hash)
				return data, s.Type, true
			}
		}
	}
	return nil, "", false
}

// ---- the history of the branding ----

func brandingEventText(e Event) (string, bool) {
	c := e.Branding
	if c == nil {
		return "", false
	}
	switch e.Type {
	case evBrandingUpdate:
		return fmt.Sprintf("Changed the branding %s: %s", c.Locale, setText(c.Set)), true
	case evBrandingCreate:
		return fmt.Sprintf("Added the branding for the locale %s", c.Locale), true
	case evBrandingDelete:
		return fmt.Sprintf("Deleted the branding %s", c.Locale), true
	case evBrandingStream:
		if c.Hash == "" {
			return fmt.Sprintf("Removed %s of the branding %s", c.Stream, c.Locale), true
		}
		return fmt.Sprintf("Set %s of the branding %s", c.Stream, c.Locale), true
	}
	return "", false
}

func (w *World) applyBrandingEvent(e Event) bool {
	c := e.Branding
	if c == nil || !strings.HasPrefix(e.Type, "branding.") {
		return false
	}
	if e.Type == evBrandingUpdate && brandingKey(c.Locale) == BrandingDefault {
		w.BrandingGone = false
	}
	if e.Type != evBrandingDelete {
		w.ensureBranding()
	}
	switch e.Type {
	case evBrandingUpdate:
		if l := w.findBranding(c.Locale); l != nil {
			l.apply(deepCopy(c.Set))
		}
	case evBrandingCreate:
		if w.findBranding(c.Locale) == nil {
			l := &BrandingLocale{ID: c.Locale}
			l.apply(deepCopy(c.Set))
			w.Branding = append(w.Branding, l)
		}
	case evBrandingDelete:
		w.removeBranding(c.Locale)
	case evBrandingStream:
		if l := w.findBranding(c.Locale); l != nil {
			if c.Hash == "" {
				delete(l.Streams, c.Stream)
			} else {
				w.setStream(l, c.Stream, BrandingStream{Hash: c.Hash, Type: c.Type, Ts: c.Ts})
			}
		}
	default:
		return false
	}
	return true
}
