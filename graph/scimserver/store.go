// Package scimserver is a SCIM 2.0 server (RFC 7643 and 7644) that keeps its users and groups in memory. A synchronization job of dollycli can provision to it, so
// a job has an endpoint with no app of the user. It is not a Graph resource, and it does not import the Graph server.
package scimserver

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	SchemaUser  = "urn:ietf:params:scim:schemas:core:2.0:User"
	SchemaGroup = "urn:ietf:params:scim:schemas:core:2.0:Group"

	schemaList   = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	schemaPatch  = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	schemaError  = "urn:ietf:params:scim:api:messages:2.0:Error"
	schemaConfig = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
	schemaType   = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	schemaSchema = "urn:ietf:params:scim:schemas:core:2.0:Schema"

	MaxCount = 200 // the most resources in one answer
)

// Error is a SCIM error: the status, the scimType (RFC 7644, table 9), and the text.
type Error struct {
	Status int
	Type   string
	Detail string
}

func (e *Error) Error() string { return e.Detail }

func notFound(kind, id string) *Error {
	return &Error{Status: 404, Detail: fmt.Sprintf("Resource %s not found in %s.", id, kind)}
}

// Request is a call that the server got. The token is not kept.
type Request struct {
	Time   time.Time `json:"time"`
	Method string    `json:"method"`
	Path   string    `json:"path"`
	Query  string    `json:"query,omitempty"`
	Status int       `json:"status"`
	Body   string    `json:"body,omitempty"`
}

const maxRequests = 500

type kind struct {
	name   string // Users or Groups
	typ    string // User or Group
	schema string
	key    string // the attribute that must be there, and that no two resources share
	docs   []Doc
}

// Store holds the users and groups. It is safe for many goroutines.
type Store struct {
	mu   sync.Mutex
	now  func() time.Time
	kind map[string]*kind
	reqs []Request
}

// NewStore makes an empty store.
func NewStore() *Store {
	return &Store{now: time.Now, kind: map[string]*kind{
		"Users":  {name: "Users", typ: "User", schema: SchemaUser, key: "userName"},
		"Groups": {name: "Groups", typ: "Group", schema: SchemaGroup, key: "displayName"},
	}}
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func clone(d Doc) Doc {
	b, _ := json.Marshal(d)
	var out Doc
	_ = json.Unmarshal(b, &out)
	return out
}

func (k *kind) find(id string) int {
	for i, d := range k.docs {
		if d["id"] == id {
			return i
		}
	}
	return -1
}

func keyOf(k *kind, d Doc) string {
	_, v, _ := get(d, k.key)
	s, _ := v.(string)
	return s
}

// check says if a resource has its key and if no other resource has the same. The key does not depend on the case.
func (s *Store) check(k *kind, d Doc, self string) *Error {
	v := keyOf(k, d)
	if v == "" {
		return &Error{Status: 400, Type: "invalidValue", Detail: fmt.Sprintf("%s is required.", k.key)}
	}
	for _, o := range k.docs {
		if o["id"] != self && strings.EqualFold(keyOf(k, o), v) {
			return &Error{Status: 409, Type: "uniqueness", Detail: fmt.Sprintf("%s %q is already used.", k.key, v)}
		}
	}
	return nil
}

func (s *Store) lookup(name string) *kind { return s.kind[name] }

// stamp sets the schemas, the id, and the meta of a resource.
func (s *Store) stamp(k *kind, d Doc, id string, created time.Time) {
	list, _ := d["schemas"].([]any)
	have := func(urn string) bool {
		for _, e := range list {
			if e == urn {
				return true
			}
		}
		return false
	}
	if !have(k.schema) {
		list = append([]any{k.schema}, list...)
	}
	var ext []string // an extension that the resource has data for is named in schemas
	for key := range d {
		if strings.HasPrefix(strings.ToLower(key), "urn:") && !have(key) {
			ext = append(ext, key)
		}
	}
	sort.Strings(ext)
	for _, key := range ext {
		list = append(list, key)
	}
	d["schemas"] = list
	d["id"] = id
	d["meta"] = Doc{"resourceType": k.typ, "created": created.UTC().Format(time.RFC3339), "lastModified": s.now().UTC().Format(time.RFC3339)}
}

// Create adds a resource.
func (s *Store) Create(name string, body Doc) (Doc, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.lookup(name)
	d := clone(body)
	delete(d, "id")
	delete(d, "meta")
	if e := s.check(k, d, ""); e != nil {
		return nil, e
	}
	s.stamp(k, d, newID(), s.now())
	k.docs = append(k.docs, d)
	return clone(d), nil
}

// Get gives one resource.
func (s *Store) Get(name, id string) (Doc, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.lookup(name)
	if i := k.find(id); i >= 0 {
		return clone(k.docs[i]), nil
	}
	return nil, notFound(name, id)
}

// List gives the resources that match a filter (empty: all), in the order they were made. start is 1 for the first. The total is the count of all matches.
func (s *Store) List(name, filter string, start, count int) ([]Doc, int, *Error) {
	var f Filter
	if filter != "" {
		var err error
		if f, err = ParseFilter(filter); err != nil {
			return nil, 0, &Error{Status: 400, Type: "invalidFilter", Detail: err.Error()}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []Doc
	for _, d := range s.lookup(name).docs {
		if f == nil || f.Match(d) {
			all = append(all, d)
		}
	}
	if start < 1 {
		start = 1
	}
	count = max(0, min(count, MaxCount))
	var page []Doc
	for i := start - 1; i < len(all) && len(page) < count; i++ {
		page = append(page, clone(all[i]))
	}
	return page, len(all), nil
}

// Replace is PUT: the body is the whole resource, and only the id and the creation time stay.
func (s *Store) Replace(name, id string, body Doc) (Doc, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.lookup(name)
	i := k.find(id)
	if i < 0 {
		return nil, notFound(name, id)
	}
	d := clone(body)
	delete(d, "id")
	delete(d, "meta")
	if e := s.check(k, d, id); e != nil {
		return nil, e
	}
	created := s.now()
	if m, ok := k.docs[i]["meta"].(Doc); ok {
		if t, err := time.Parse(time.RFC3339, fmt.Sprint(m["created"])); err == nil {
			created = t
		}
	}
	s.stamp(k, d, id, created)
	k.docs[i] = d
	return clone(d), nil
}

// Patch does the operations of a PatchOp (RFC 7644, section 3.5.2) in order. When one fails, none is kept.
func (s *Store) Patch(name, id string, body Doc) (Doc, *Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.lookup(name)
	i := k.find(id)
	if i < 0 {
		return nil, notFound(name, id)
	}
	_, opsV, _ := get(body, "Operations")
	ops, _ := opsV.([]any)
	if len(ops) == 0 {
		return nil, &Error{Status: 400, Type: "invalidSyntax", Detail: "The body needs a list of Operations."}
	}
	d := clone(k.docs[i])
	for n, o := range ops {
		om, ok := o.(Doc)
		if !ok {
			return nil, &Error{Status: 400, Type: "invalidSyntax", Detail: fmt.Sprintf("Operation %d is not an object.", n+1)}
		}
		if e := doOp(d, om); e != nil {
			e.Detail = fmt.Sprintf("Operation %d: %s", n+1, e.Detail)
			return nil, e
		}
	}
	if e := s.check(k, d, id); e != nil {
		return nil, e
	}
	created := s.now()
	if m, ok := k.docs[i]["meta"].(Doc); ok {
		if t, err := time.Parse(time.RFC3339, fmt.Sprint(m["created"])); err == nil {
			created = t
		}
	}
	s.stamp(k, d, id, created)
	k.docs[i] = d
	return clone(d), nil
}

func doOp(d Doc, o Doc) *Error {
	_, opV, _ := get(o, "op")
	op, _ := opV.(string)
	op = strings.ToLower(op)
	_, pathV, _ := get(o, "path")
	path, _ := pathV.(string)
	_, val, _ := get(o, "value")
	if op != "add" && op != "replace" && op != "remove" {
		return &Error{Status: 400, Type: "invalidSyntax", Detail: fmt.Sprintf("The op %q is not add, replace, or remove.", op)}
	}
	if path == "" {
		if op == "remove" {
			return &Error{Status: 400, Type: "noTarget", Detail: "remove needs a path."}
		}
		vm, ok := val.(Doc)
		if !ok {
			return &Error{Status: 400, Type: "invalidValue", Detail: fmt.Sprintf("%s with no path needs an object as its value.", op)}
		}
		for k, v := range vm {
			if sub, isExt := v.(Doc); isExt && strings.HasPrefix(strings.ToLower(k), "urn:") {
				for ak, av := range sub {
					if e := apply(d, []step{{name: k}, {name: ak}}, op, av); e != nil {
						return e
					}
				}
				continue
			}
			steps, err := parsePath(k)
			if err != nil {
				return &Error{Status: 400, Type: "invalidPath", Detail: err.Error()}
			}
			if e := apply(d, steps, op, v); e != nil {
				return e
			}
		}
		return nil
	}
	steps, err := parsePath(path)
	if err != nil {
		return &Error{Status: 400, Type: "invalidPath", Detail: err.Error()}
	}
	if op != "remove" && val == nil {
		return &Error{Status: 400, Type: "invalidValue", Detail: fmt.Sprintf("%s needs a value.", op)}
	}
	return apply(d, steps, op, val)
}

func apply(d Doc, steps []step, op string, val any) *Error {
	if n := strings.ToLower(steps[0].name); n == "id" || n == "meta" {
		return &Error{Status: 400, Type: "mutability", Detail: fmt.Sprintf("%s cannot be changed.", steps[0].name)}
	}
	if op == "remove" {
		remove(d, steps)
		return nil
	}
	return set(d, steps, op, val)
}

// Delete takes a resource away.
func (s *Store) Delete(name, id string) *Error {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.lookup(name)
	i := k.find(id)
	if i < 0 {
		return notFound(name, id)
	}
	k.docs = append(k.docs[:i], k.docs[i+1:]...)
	return nil
}

// Counts gives how many users and groups there are.
func (s *Store) Counts() (users, groups int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.kind["Users"].docs), len(s.kind["Groups"].docs)
}

// Reset takes every resource and every request away.
func (s *Store) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.kind {
		k.docs = nil
	}
	s.reqs = nil
}

func (s *Store) record(r Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, r)
	if len(s.reqs) > maxRequests {
		s.reqs = append([]Request(nil), s.reqs[len(s.reqs)-maxRequests:]...)
	}
}

// Requests gives the last calls that the server got, newest first. limit 0 gives all that are kept.
func (s *Store) Requests(limit int) []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Request{}
	for i := len(s.reqs) - 1; i >= 0 && (limit <= 0 || len(out) < limit); i-- {
		out = append(out, s.reqs[i])
	}
	return out
}
