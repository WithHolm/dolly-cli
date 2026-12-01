package provision

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// The SCIM side: how the attribute mappings of a rule become the pairs (path, value) of an object, the body of a POST, and the operations of a PATCH.
// The calls are what the SCIM guidance of Microsoft shows, from memory (see docs/synchronization.md).

// pair is one attribute of the target object: a SCIM path and its value.
type pair struct {
	Path  string
	Value any
}

const (
	scimPatch = "urn:ietf:params:scim:api:messages:2.0:PatchOp"
	scimList  = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
)

// mapping is the part of an object mapping that a run needs.
type mapping struct {
	Source, Target string // the names of the objects
	Resource       string // /Users or /Groups
	Schema         string // the SCIM schema of the object
	Add, Update    bool
	Delete         bool
	Scope          scope // the scoping filter of the object mapping
	Attrs          []attrMapping
}

type attrMapping struct {
	Target   string
	Source   map[string]any
	Default  string
	Matching int
	Type     string // the type of the target attribute, when the schema says
}

// mappingsOf reads the object mappings of the rules of a schema, in the order of the priority of the rules. A mapping that is not enabled is left out.
func mappingsOf(schema map[string]any) []mapping {
	types := targetTypes(schema)
	rules, _ := schema["synchronizationRules"].([]any)
	type ranked struct {
		prio int
		m    mapping
	}
	var out []ranked
	for _, r := range rules {
		rm, _ := r.(map[string]any)
		prio, _ := rm["priority"].(float64)
		maps, _ := rm["objectMappings"].([]any)
		for _, o := range maps {
			om, _ := o.(map[string]any)
			if enabled, ok := om["enabled"].(bool); ok && !enabled {
				continue
			}
			m := mapping{Source: str(om["sourceObjectName"]), Target: str(om["targetObjectName"]), Add: true, Update: true, Delete: true, Scope: scopeOf(om)}
			if ft, ok := om["flowTypes"].(string); ok && ft != "" {
				m.Add, m.Update, m.Delete = strings.Contains(ft, "Add"), strings.Contains(ft, "Update"), strings.Contains(ft, "Delete")
			}
			if strings.HasSuffix(m.Target, "Group") {
				m.Resource, m.Schema = "/Groups", "urn:ietf:params:scim:schemas:core:2.0:Group"
			} else {
				m.Resource, m.Schema = "/Users", "urn:ietf:params:scim:schemas:core:2.0:User"
			}
			attrs, _ := om["attributeMappings"].([]any)
			for _, a := range attrs {
				am, _ := a.(map[string]any)
				src, _ := am["source"].(map[string]any)
				mp, _ := am["matchingPriority"].(float64)
				m.Attrs = append(m.Attrs, attrMapping{Target: str(am["targetAttributeName"]), Source: src, Default: str(am["defaultValue"]), Matching: int(mp),
					Type: types[m.Target+"\x00"+str(am["targetAttributeName"])]})
			}
			out = append(out, ranked{int(prio), m})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].prio < out[j].prio })
	res := make([]mapping, len(out))
	for i, r := range out {
		res[i] = r.m
	}
	return res
}

// targetTypes gives the type of each attribute of the objects of the directories: "object\x00attribute" to the type.
func targetTypes(schema map[string]any) map[string]string {
	out := map[string]string{}
	dirs, _ := schema["directories"].([]any)
	for _, d := range dirs {
		dm, _ := d.(map[string]any)
		objs, _ := dm["objects"].([]any)
		for _, o := range objs {
			om, _ := o.(map[string]any)
			attrs, _ := om["attributes"].([]any)
			for _, a := range attrs {
				am, _ := a.(map[string]any)
				out[str(om["name"])+"\x00"+str(am["name"])] = str(am["type"])
			}
		}
	}
	return out
}

func str(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// pairsOf works out the attributes of the target object for the attributes of a source object. An attribute whose value is empty is left out.
func (m mapping) pairsOf(attrs map[string]any) ([]pair, error) {
	var out []pair
	for _, a := range m.Attrs {
		v, err := evalSource(a.Source, attrs)
		if err != nil {
			return nil, fmt.Errorf("the mapping of %s: %w", a.Target, err)
		}
		if text(v) == "" {
			if _, isList := v.([]string); !isList {
				if a.Default == "" {
					continue
				}
				v = a.Default
			}
		}
		if s, ok := v.(string); ok && (s == "True" || s == "False") && (a.Target == "active" || a.Type == "Boolean") {
			v = s == "True"
		}
		out = append(out, pair{a.Target, v})
	}
	return out, nil
}

// matching gives the attributes that find the object in the target, the one with the lowest matchingPriority above 0 first. The caller tries them in this order
// and stops at the first that finds the object (as Entra does).
func (m mapping) matching(pairs []pair) []pair {
	type ranked struct {
		prio int
		p    pair
	}
	var found []ranked
	for _, a := range m.Attrs {
		if a.Matching <= 0 {
			continue
		}
		for _, p := range pairs {
			if p.Path == a.Target {
				found = append(found, ranked{a.Matching, p})
				break
			}
		}
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].prio < found[j].prio })
	out := make([]pair, len(found))
	for i, f := range found {
		out[i] = f.p
	}
	return out
}

// membersOf gives the members of a group that the mapping sends: the targets of the members that the source lists, for the mapping of the attribute members. It is
// nil when the mapping has no such attribute (the members are not sent, nor kept in the state), and an empty map when it maps to an empty list.
func (m mapping) membersOf(pairs []pair, link func(string) (string, bool)) map[string]bool {
	mapped := false
	for _, a := range m.Attrs {
		if a.Target == "members" {
			mapped = true
			break
		}
	}
	if !mapped {
		return nil
	}
	want := map[string]bool{}
	for _, p := range pairs {
		if p.Path != "members" {
			continue
		}
		for _, id := range asStrings(p.Value) {
			if t, ok := link(id); ok {
				want[t] = true
			}
		}
	}
	return want
}

var filterPath = regexp.MustCompile(`^([A-Za-z0-9_]+)\[([A-Za-z0-9_]+) eq "([^"]*)"\]\.([A-Za-z0-9_]+)$`)

// body makes the body of a POST. link turns the IDs of the members of a group into the IDs that the target gave them.
func (m mapping) body(pairs []pair, link func(string) (string, bool)) map[string]any {
	body := map[string]any{"schemas": []any{m.Schema}}
	for _, p := range pairs {
		if p.Path == "members" {
			var members []any
			for _, id := range asStrings(p.Value) {
				if t, ok := link(id); ok {
					members = append(members, map[string]any{"value": t})
				}
			}
			body["members"] = members
			continue
		}
		setPath(body, p.Path, p.Value)
	}
	return body
}

func asStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		var out []string
		for _, e := range x {
			out = append(out, text(e))
		}
		return out
	}
	return nil
}

// setPath puts a value in the body at a SCIM path: name.givenName, emails[type eq "work"].value, or an attribute of an extension (the schema URN, a colon, the name).
func setPath(body map[string]any, path string, v any) {
	if strings.HasPrefix(path, "urn:") {
		if i := strings.LastIndex(path, ":"); i > 0 {
			urn, name := path[:i], path[i+1:]
			ext, _ := body[urn].(map[string]any)
			if ext == nil {
				ext = map[string]any{}
				body[urn] = ext
				body["schemas"] = append(body["schemas"].([]any), urn)
			}
			setPath(ext, name, v)
			return
		}
	}
	if m := filterPath.FindStringSubmatch(path); m != nil {
		list, _ := body[m[1]].([]any)
		for _, e := range list {
			if em, ok := e.(map[string]any); ok && em[m[2]] == m[3] {
				em[m[4]] = v
				return
			}
		}
		item := map[string]any{m[2]: m[3], m[4]: v}
		if m[1] == "emails" || m[1] == "phoneNumbers" || m[1] == "addresses" {
			item["primary"] = len(list) == 0
		}
		body[m[1]] = append(list, item)
		return
	}
	if head, rest, ok := strings.Cut(path, "."); ok {
		sub, _ := body[head].(map[string]any)
		if sub == nil {
			sub = map[string]any{}
			body[head] = sub
		}
		setPath(sub, rest, v)
		return
	}
	body[path] = v
}

// op is one operation of a PATCH.
type op struct {
	Op    string `json:"op"`
	Path  string `json:"path,omitempty"`
	Value any    `json:"value,omitempty"`
}

func patchBody(ops []op) map[string]any {
	return map[string]any{"schemas": []any{scimPatch}, "Operations": ops}
}

// state is what a run keeps of an object that it sent: the value of each path, as JSON, so a later run can see what changed.
type state map[string]string

func stateOf(pairs []pair) state {
	s := state{}
	for _, p := range pairs {
		if p.Path == "members" {
			continue // the members have their own list
		}
		b, _ := json.Marshal(p.Value)
		s[p.Path] = string(b)
	}
	return s
}

// diff gives the operations that turn the old state into the new pairs: Replace for a path that is new or changed, and Remove for a path that is gone.
func diff(old state, pairs []pair) []op {
	var ops []op
	seen := map[string]bool{}
	for _, p := range pairs {
		if p.Path == "members" {
			continue
		}
		seen[p.Path] = true
		b, _ := json.Marshal(p.Value)
		if old[p.Path] != string(b) {
			// A filtered path that the run never sent (a user that gained a work email) has no entry in the target: a Replace on it is a 400 noTarget (RFC 7644), so the
			// entry is added. A first patch of an object that was found in the target (the old state is empty) may find the entry there, and replaces it.
			if m := filterPath.FindStringSubmatch(p.Path); m != nil && len(old) > 0 {
				if _, had := old[p.Path]; !had {
					ops = append(ops, op{Op: "Add", Path: m[1], Value: []any{map[string]any{m[2]: m[3], m[4]: p.Value}}})
					continue
				}
			}
			ops = append(ops, op{Op: "Replace", Path: p.Path, Value: p.Value})
		}
	}
	var gone []string
	for path := range old {
		if !seen[path] {
			gone = append(gone, path)
		}
	}
	sort.Strings(gone)
	for _, path := range gone {
		ops = append(ops, op{Op: "Remove", Path: path})
	}
	return ops
}
