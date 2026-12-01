package api

import (
	"net/http"
	"strings"
)

// BrandingBackend is what the branding needs from the data. The org in each call is the id of the organization of the path.
type BrandingBackend interface {
	// ListBranding gives the default branding and the localizations. host is the address of dollycli: the images are served there, as a CDN does.
	ListBranding(org, host string) ([]Object, *Error)
	GetBranding(org, locale, host string) (Object, *Error)
	UpdateBranding(org, locale string, props Object, a Actor) *Error
	CreateBranding(org string, props Object, host string, a Actor) (Object, *Error)
	DeleteBranding(org, locale string, a Actor) *Error
	// GetBrandingStream gives the bytes of an image or the CSS. A stream that is not set is empty, with no error.
	GetBrandingStream(org, locale, name string) (data []byte, mediaType string, e *Error)
	PutBrandingStream(org, locale, name, mediaType string, data []byte, a Actor) *Error
	DeleteBrandingStream(org, locale, name string, a Actor) *Error
	// BrandingImage is what the CDN serves.
	BrandingImage(tenant, locale, name string) (data []byte, mediaType string, ok bool)
}

// brandingHost is the host that the images are served from. It is the host of the call, so a tool that joins it with a relative URL gets to dollycli.
func brandingHost(req *http.Request) string { return req.Host }

// Branding is the resource for /organization/{id}/branding. It is checked against the real Graph with GET (the sample tenant): the properties, the relative URLs,
// cdnList, the errors for an organization or a locale that is not right, that a stream that is not set is an empty 200, and the refusals of /$count and $filter.
// The writes are from the pages of Learn (organizationalbranding-update, organizationalbrandinglocalization-*).
func Branding(b BrandingBackend) Resource { return branding{b} }

type branding struct{ b BrandingBackend }

// CDNPath is where dollycli serves the images, as the CDN of Microsoft does: /{tenant}/logintenantbranding/{locale}/{name}. It needs no token.
const CDNPath = "/{tenant}/logintenantbranding/{locale}/{name}"

// CDN serves the images of the branding at the host that cdnList names.
func CDN(b BrandingBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		data, typ, ok := b.BrandingImage(req.PathValue("tenant"), req.PathValue("locale"), req.PathValue("name"))
		if !ok {
			http.NotFound(w, req)
			return
		}
		w.Header().Set("Content-Type", typ)
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(data)
	}
}

func (br branding) Register(r *Router) {
	env := r.Env()
	s := r.Scope("/organization/{id}/branding", "Branding")
	const list = "/localizations"
	ctx := func(req *http.Request, tail string) string {
		return "organization('" + req.PathValue("id") + "')/branding" + tail
	}
	// the query of the collection of localizations: what the real Graph refuses
	listQuery := func(req *http.Request) *Error {
		q := req.URL.Query()
		if q.Has("$filter") {
			return BadRequest("A resource of type 'Microsoft.DirectoryServices.OrganizationalBrandingProperties' was found in a resource set that otherwise has entries of type 'Microsoft.DirectoryServices.OrganizationalBrandingLocalization'. In OData, all entries in a resource set must have a common base type.")
		}
		if q.Has("$orderby") { // checked with the real Graph
			return Unsupported("Sorting is not supported for tenant queries.")
		}
		return nil
	}
	getOne := func(locale func(*http.Request) string, tail string) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			o, e := br.b.GetBranding(req.PathValue("id"), locale(req), brandingHost(req))
			if e != nil {
				WriteError(w, e)
				return
			}
			WriteJSON(w, http.StatusOK, one(ctx(req, tail), o, req, nil, nil, "organizationalBranding"))
		}
	}
	patchOne := func(locale func(*http.Request) string) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			props, e := ReadJSON(req)
			if e == nil {
				e = br.b.UpdateBranding(req.PathValue("id"), locale(req), props, env.Actor(req))
			}
			respond(w, e)
		}
	}
	deleteOne := func(locale func(*http.Request) string) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			respond(w, br.b.DeleteBranding(req.PathValue("id"), locale(req), env.Actor(req)))
		}
	}
	def := func(*http.Request) string { return BrandingDefault }
	loc := func(req *http.Request) string { return req.PathValue("locale") }

	s.Handle("GET", "", "Get the default branding of the sign-in pages: the texts, the colors, the links, the layout, and the relative URLs of the images (join them with a host of cdnList). The images are not in it: they are read below localizations/0.", []string{"$select"}, getOne(def, ""))
	s.Handle("PATCH", "", "Change the texts, the colors, and the links of the default branding. The images are put one by one, below localizations/0. Gives 204.", nil, patchOne(def))
	s.Handle("DELETE", "", "Delete the default branding. Its images must be removed first. Gives 204.", nil, deleteOne(def))

	s.Handle("GET", list, "List the default branding and the localizations, the default first. Graph does not count them and does not take $filter here.", []string{"$select", "$top"},
		func(w http.ResponseWriter, req *http.Request) {
			if e := listQuery(req); e != nil {
				WriteError(w, e)
				return
			}
			items, e := br.b.ListBranding(req.PathValue("id"), brandingHost(req))
			if e != nil {
				WriteError(w, e)
				return
			}
			ServeList(w, req, env, items, ListOptions{Context: ctx(req, "/localizations"), Resource: "organizationalBrandingLocalization", NoConsistency: true})
		})
	s.Handle("POST", list, "Add a localization. The body has the id (the locale, such as fr-FR) and the texts. Gives 201 with the localization.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			props, e := ReadJSON(req)
			if e == nil {
				var o Object
				if o, e = br.b.CreateBranding(req.PathValue("id"), props, brandingHost(req), env.Actor(req)); e == nil {
					out := Object{"@odata.context": contextURL(ctx(req, "/localizations"), nil, true)}
					for k, v := range o {
						out[k] = v
					}
					WriteJSON(w, http.StatusCreated, out)
					return
				}
			}
			WriteError(w, e)
		})
	s.Handle("GET", list+"/$count", "Graph does not count the localizations. It gives the error Request_UnsupportedQuery.", nil,
		func(w http.ResponseWriter, _ *http.Request) {
			WriteError(w, Unsupported("Raw count (/$count) is not supported because it is used with the unsupported property 'localizations'. Refer to https://aka.ms/graph-docs/advanced-queries for more information"))
		})
	s.Handle("GET", list+"/{locale}", "Get a localization by its locale. 0 and default are the default branding. The images are not in it.", []string{"$select"}, getOne(loc, "/localizations"))
	s.Handle("PATCH", list+"/{locale}", "Change the texts, the colors, and the links of a localization. Gives 204.", nil, patchOne(loc))
	s.Handle("DELETE", list+"/{locale}", "Delete a localization. Its images must be removed first. Gives 204.", nil, deleteOne(loc))

	// One route for each stream, as the pages of Learn have them. (A name that is not a stream is not a route: the real Graph says 400, and dollycli says that it has no such call.)
	for _, name := range []string{"backgroundImage", "bannerLogo", "customCSS", "favicon", "headerLogo", "squareLogo", "squareLogoDark"} {
		stream := name
		s.Handle("GET", list+"/{locale}/"+stream, "Get the "+stream+" of a branding. One that is not set is an empty 200.", nil,
			func(w http.ResponseWriter, req *http.Request) {
				data, typ, e := br.b.GetBrandingStream(req.PathValue("id"), req.PathValue("locale"), stream)
				if e != nil {
					WriteError(w, e)
					return
				}
				switch {
				case len(data) == 0:
				case strings.HasPrefix(typ, "image/"):
					w.Header().Set("Content-Type", "image/*") // checked: the real Graph says so, for any image
				default:
					w.Header().Set("Content-Type", typ)
				}
				_, _ = w.Write(data)
			})
		s.Handle("PUT", list+"/{locale}/"+stream, "Put the "+stream+" of a branding. The body is the content, with its type in Content-Type. Gives 204.", nil,
			func(w http.ResponseWriter, req *http.Request) {
				data, e := readUpload(req)
				if e == nil {
					e = br.b.PutBrandingStream(req.PathValue("id"), req.PathValue("locale"), stream, req.Header.Get("Content-Type"), data, env.Actor(req))
				}
				respond(w, e)
			})
		s.Handle("DELETE", list+"/{locale}/"+stream, "Remove the "+stream+" of a branding. Gives 204.", nil,
			func(w http.ResponseWriter, req *http.Request) {
				respond(w, br.b.DeleteBrandingStream(req.PathValue("id"), req.PathValue("locale"), stream, env.Actor(req)))
			})
		// checked: below the branding itself, a stream name is read as a locale, and that is a 400
		s.Handle("GET", "/"+stream, "The real Graph reads "+stream+" here as the id of a locale, and says 400. Read it below localizations/0.", nil,
			func(w http.ResponseWriter, _ *http.Request) {
				WriteError(w, Unsupported("Invalid locale id value %s. It must be a valid ISO-639 locale.", stream))
			})
	}
}

// BrandingDefault is the id of the default branding.
const BrandingDefault = "0"

// IsCDNPath says if a path is one that the CDN serves: /{tenant}/logintenantbranding/{locale}/{name}.
func IsCDNPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) == 4 && parts[1] == "logintenantbranding"
}
