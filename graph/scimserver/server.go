package scimserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Server is the http.Handler of the SCIM API. Prefix is the path that it is mounted at (for example /dolly-scim/v2).
type Server struct {
	Store  *Store
	Prefix string
}

// New makes a server with an empty store.
func New(prefix string) *Server { return &Server{Store: NewStore(), Prefix: prefix} }

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rec := &recorder{ResponseWriter: w, status: http.StatusOK}
	body, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	defer func() {
		text := redact(body)
		if len(text) > 4096 {
			text = text[:4096] + "…"
		}
		s.Store.record(Request{Time: time.Now(), Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Status: rec.status, Body: text})
	}()
	if readErr != nil { // a body that is too big or cut must not change anything, even when what came so far is valid JSON
		var tooBig *http.MaxBytesError
		if errors.As(readErr, &tooBig) {
			fail(rec, &Error{Status: http.StatusRequestEntityTooLarge, Detail: "The body is bigger than 1 MiB."})
		} else {
			fail(rec, &Error{Status: http.StatusBadRequest, Type: "invalidSyntax", Detail: "The body could not be read."})
		}
		return
	}
	s.serve(rec, r, body)
}

// redact gives the body for the list of requests: a password (a SCIM attribute, or the value of a PATCH operation on it) is hidden. A body that is not JSON is not kept.
func redact(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	var v any
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	out, err := json.Marshal(hidePasswords(v))
	if err != nil {
		return ""
	}
	return string(out)
}

func hidePasswords(v any) any {
	switch x := v.(type) {
	case map[string]any:
		path, _ := x["path"].(string)
		hideValue := strings.EqualFold(path, "password")
		for k, e := range x {
			if strings.EqualFold(k, "password") || (hideValue && k == "value") {
				x[k] = "[hidden]"
			} else {
				x[k] = hidePasswords(e)
			}
		}
	case []any:
		for i, e := range x {
			x[i] = hidePasswords(e)
		}
	}
	return v
}

func (s *Server) serve(w *recorder, r *http.Request, body []byte) {
	// Any bearer token is good, and no token is not (RFC 7644, section 2: the client authenticates).
	if h := r.Header.Get("Authorization"); len(h) < 8 || !strings.EqualFold(h[:7], "bearer ") || strings.TrimSpace(h[7:]) == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="dolly"`)
		fail(w, &Error{Status: http.StatusUnauthorized, Detail: "A bearer token is needed."})
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, s.Prefix), "/"), "/")
	if len(parts) > 2 || parts[0] == "" {
		fail(w, &Error{Status: http.StatusNotFound, Detail: "There is nothing at " + r.URL.Path + "."})
		return
	}
	name := parts[0]
	switch name {
	case "ServiceProviderConfig", "ResourceTypes", "Schemas":
		if len(parts) > 1 || r.Method != http.MethodGet {
			fail(w, &Error{Status: http.StatusNotFound, Detail: "There is nothing at " + r.URL.Path + "."})
			return
		}
		s.discovery(w, r, name)
		return
	case "Users", "Groups":
	default:
		fail(w, &Error{Status: http.StatusNotFound, Detail: "There is nothing at " + r.URL.Path + "."})
		return
	}

	var doc Doc
	if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
		if err := json.Unmarshal(body, &doc); err != nil || doc == nil {
			fail(w, &Error{Status: 400, Type: "invalidSyntax", Detail: "The body must be a JSON object."})
			return
		}
	}
	base := s.base(r)
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		q := r.URL.Query()
		start, count := 1, 100
		if v := q.Get("startIndex"); v != "" {
			if start = atoi(v, 1); start < 1 {
				start = 1
			}
		}
		if v := q.Get("count"); v != "" {
			count = atoi(v, 100)
		}
		docs, total, e := s.Store.List(name, q.Get("filter"), start, count)
		if e != nil {
			fail(w, e)
			return
		}
		out := make([]any, len(docs))
		for i, d := range docs {
			out[i] = shape(locate(d, base, name), q.Get("attributes"), q.Get("excludedAttributes"))
		}
		resp := Doc{"schemas": []any{schemaList}, "totalResults": total, "startIndex": start, "itemsPerPage": len(out)}
		if len(out) > 0 {
			resp["Resources"] = out
		}
		send(w, http.StatusOK, resp, "")
	case len(parts) == 1 && r.Method == http.MethodPost:
		d, e := s.Store.Create(name, doc)
		if e != nil {
			fail(w, e)
			return
		}
		d = locate(d, base, name)
		send(w, http.StatusCreated, d, meta(d, "location"))
	case len(parts) == 2 && r.Method == http.MethodGet:
		d, e := s.Store.Get(name, parts[1])
		if e != nil {
			fail(w, e)
			return
		}
		q := r.URL.Query()
		send(w, http.StatusOK, shape(locate(d, base, name), q.Get("attributes"), q.Get("excludedAttributes")), "")
	case len(parts) == 2 && (r.Method == http.MethodPut || r.Method == http.MethodPatch):
		var d Doc
		var e *Error
		if r.Method == http.MethodPut {
			d, e = s.Store.Replace(name, parts[1], doc)
		} else {
			d, e = s.Store.Patch(name, parts[1], doc)
		}
		if e != nil {
			fail(w, e)
			return
		}
		d = locate(d, base, name)
		send(w, http.StatusOK, d, meta(d, "location"))
	case len(parts) == 2 && r.Method == http.MethodDelete:
		if e := s.Store.Delete(name, parts[1]); e != nil {
			fail(w, e)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, POST, PUT, PATCH, DELETE")
		fail(w, &Error{Status: http.StatusMethodNotAllowed, Detail: r.Method + " is not served at " + r.URL.Path + "."})
	}
}

func atoi(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// base is the address that the server has for the client: the scheme, the host that the client used, and the prefix.
func (s *Server) base(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host + s.Prefix
}

func locate(d Doc, base, name string) Doc {
	if m, ok := d["meta"].(Doc); ok {
		m["location"] = base + "/" + name + "/" + d["id"].(string)
	}
	return d
}

func meta(d Doc, field string) string {
	if m, ok := d["meta"].(Doc); ok {
		s, _ := m[field].(string)
		return s
	}
	return ""
}

// shape keeps or leaves out the attributes that a client asked for (attributes and excludedAttributes). id and schemas always stay.
func shape(d Doc, attributes, excluded string) Doc {
	if attributes == "" && excluded == "" {
		return d
	}
	named := func(list string) map[string]bool {
		out := map[string]bool{}
		for _, a := range strings.Split(list, ",") {
			if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
				out[strings.SplitN(a, ".", 2)[0]] = true
			}
		}
		return out
	}
	keep, drop := named(attributes), named(excluded)
	out := Doc{}
	for k, v := range d {
		lk := strings.ToLower(k)
		if lk == "id" || lk == "schemas" || (len(keep) == 0 || keep[lk]) && !drop[lk] {
			out[k] = v
		}
	}
	return out
}

func send(w http.ResponseWriter, status int, v any, location string) {
	w.Header().Set("Content-Type", "application/scim+json")
	if location != "" {
		w.Header().Set("Location", location)
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, e *Error) {
	out := Doc{"schemas": []any{schemaError}, "status": strconv.Itoa(e.Status), "detail": e.Detail}
	if e.Type != "" {
		out["scimType"] = e.Type
	}
	send(w, e.Status, out, "")
}

// discovery answers the three calls that tell a client what the server can do. The schemas have the names of the User and Group types, and not their attributes.
func (s *Server) discovery(w http.ResponseWriter, r *http.Request, name string) {
	base := s.base(r)
	switch name {
	case "ServiceProviderConfig":
		send(w, 200, Doc{
			"schemas":               []any{schemaConfig},
			"documentationUri":      "https://datatracker.ietf.org/doc/html/rfc7644",
			"patch":                 Doc{"supported": true},
			"bulk":                  Doc{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
			"filter":                Doc{"supported": true, "maxResults": MaxCount},
			"changePassword":        Doc{"supported": false},
			"sort":                  Doc{"supported": false},
			"etag":                  Doc{"supported": false},
			"authenticationSchemes": []any{Doc{"type": "oauthbearertoken", "name": "OAuth Bearer Token", "description": "Any non-empty bearer token is accepted.", "primary": true}},
			"meta":                  Doc{"resourceType": "ServiceProviderConfig", "location": base + "/ServiceProviderConfig"},
		}, "")
	case "ResourceTypes":
		types := []any{}
		for _, t := range []struct{ name, endpoint, schema string }{{"User", "/Users", SchemaUser}, {"Group", "/Groups", SchemaGroup}} {
			types = append(types, Doc{"schemas": []any{schemaType}, "id": t.name, "name": t.name, "endpoint": t.endpoint, "schema": t.schema,
				"meta": Doc{"resourceType": "ResourceType", "location": base + "/ResourceTypes/" + t.name}})
		}
		send(w, 200, Doc{"schemas": []any{schemaList}, "totalResults": len(types), "startIndex": 1, "itemsPerPage": len(types), "Resources": types}, "")
	case "Schemas":
		schemas := []any{}
		for _, t := range []struct{ name, id string }{{"User", SchemaUser}, {"Group", SchemaGroup}} {
			schemas = append(schemas, Doc{"schemas": []any{schemaSchema}, "id": t.id, "name": t.name, "description": t.name + " (the attributes are not listed here)",
				"meta": Doc{"resourceType": "Schema", "location": base + "/Schemas/" + t.id}})
		}
		send(w, 200, Doc{"schemas": []any{schemaList}, "totalResults": len(schemas), "startIndex": 1, "itemsPerPage": len(schemas), "Resources": schemas}, "")
	}
}
