package graph

import (
	"encoding/xml"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/withholm/dolly-cli/graph/api"
	"github.com/withholm/dolly-cli/graph/repo"
	"github.com/withholm/dolly-cli/graph/spec"
)

// The model explorer of the API reference: for a kind of object, every property with what a call can do with it
// (read, make, change, $filter), and the links to other kinds of object. The properties and the links are
// Microsoft's (the spec and the metadata). What a call can set is the code of the write calls (repo.Settable).

// ModelProperty is one property of a model.
type ModelProperty struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	ReadOnly bool   `json:"readOnly,omitempty"` // Graph: no call sets it
	Nullable bool   `json:"nullable,omitempty"`
	// Default is true when a call without $select gives it.
	Default bool   `json:"default,omitempty"`
	Filter  string `json:"filter,omitempty"` // the operators that Graph takes in $filter
	// Create is "required" when the call that makes an object needs it, "accepted" when it takes it, and "" when it does not.
	Create string `json:"create,omitempty"`
	// Update is true when the call that changes an object takes it.
	Update bool `json:"update,omitempty"`
	// NotKept is true when a call takes it and dollycli does not keep it (a password).
	NotKept bool `json:"notKept,omitempty"`
	// Ref is the type that the value is made of, when it has parts of its own: a complex type (passwordProfile) or a list of values. The
	// types of the answer have it (see buildTypes).
	Ref string `json:"ref,omitempty"`
	// Note is what dollycli does with it that the type does not say.
	Note string `json:"note,omitempty"`
}

// ModelRelation is a link from a model to another: the manager of a user, the members of a group.
type ModelRelation struct {
	Name  string   `json:"name"`
	Type  string   `json:"type"` // the model that it points to
	Many  bool     `json:"many,omitempty"`
	Calls []string `json:"calls,omitempty"` // the calls of dollycli that read or change it: "GET /v1.0/users/{id}/memberOf"
}

// Model is a kind of object.
type Model struct {
	Name       string          `json:"name"`
	Base       string          `json:"base,omitempty"`     // the model that it is a kind of
	Resource   string          `json:"resource,omitempty"` // the first part of the paths of its calls (users), and the page of the reference
	Required   []string        `json:"required,omitempty"` // what a create call needs
	Properties []ModelProperty `json:"properties"`
	Relations  []ModelRelation `json:"relations"`
	// Other are the properties and links that Graph lists and dollycli does not serve.
	Other []string `json:"other,omitempty"`
}

// modelNames are the models of the explorer: the directory objects, and what they link to.
var modelNames = []string{"user", "group", "servicePrincipal", "application", "directoryObject", "appRoleAssignment", "oAuth2PermissionGrant"}

// the metadata of dollycli (the types that it serves), as much as the explorer reads
type csdl struct {
	Types []struct {
		Name  string     `xml:"Name,attr"`
		Base  string     `xml:"BaseType,attr"`
		Props []csdlProp `xml:"Property"`
		Navs  []struct {
			Name string `xml:"Name,attr"`
			Type string `xml:"Type,attr"`
		} `xml:"NavigationProperty"`
	} `xml:"DataServices>Schema>EntityType"`
	// the types that a property can have, with properties of their own (passwordProfile), and the lists of values
	Complex []struct {
		Name  string     `xml:"Name,attr"`
		Base  string     `xml:"BaseType,attr"`
		Props []csdlProp `xml:"Property"`
	} `xml:"DataServices>Schema>ComplexType"`
	Enums []struct {
		Name    string `xml:"Name,attr"`
		Members []struct {
			Name string `xml:"Name,attr"`
		} `xml:"Member"`
	} `xml:"DataServices>Schema>EnumType"`
}

type csdlProp struct {
	Name     string `xml:"Name,attr"`
	Type     string `xml:"Type,attr"`
	Nullable string `xml:"Nullable,attr"` // "false", or not said: the value can be null
}

func shortType(t string) string { return strings.TrimPrefix(t, "microsoft.graph.") }

var (
	csdlOnce sync.Once
	csdlData *csdl
)

// loadCSDL reads the metadata of dollycli once.
func loadCSDL() *csdl {
	csdlOnce.Do(func() {
		csdlData = &csdl{}
		if err := xml.Unmarshal(spec.Metadata(), csdlData); err != nil {
			panic("graph: the metadata is not valid: " + err.Error()) // it is embedded, and a test reads it
		}
	})
	return csdlData
}

// linkOf gives the model that a link of a kind of object points to, and whether it points to many. The kind can inherit the link.
func linkOf(schema, link string) (model string, many, ok bool) {
	meta := loadCSDL()
	for t := schema; t != ""; {
		var next string
		for _, e := range meta.Types {
			if e.Name != t {
				continue
			}
			for _, n := range e.Navs {
				if n.Name == link {
					typ := n.Type
					many = strings.HasPrefix(typ, "Collection(")
					return shortType(strings.TrimSuffix(strings.TrimPrefix(typ, "Collection("), ")")), many, true
				}
			}
			next = shortType(e.Base)
		}
		t = next
	}
	return "", false, false
}

// Returns says what a call answers, as the model of its objects: a list is {"@odata.context", "value": [model]}, and
// one object is the model itself. It is for the models of the explorer only.
type Returns struct {
	Model string `json:"model"`
	Many  bool   `json:"many,omitempty"`
	// Delta is true for a delta call: the last page has @odata.deltaLink.
	Delta bool `json:"delta,omitempty"`
}

// Takes says what the body of a call is: the properties of a model that a POST (make) or a PATCH (change) takes.
type Takes struct {
	Model string `json:"model"`
	Use   string `json:"use"` // post or patch
}

// takesOf gives the model of the body of a call, or nil: the POST that makes an object, and the PATCH that changes one. Only the kinds of
// object that have these calls.
func takesOf(method, path string) *Takes {
	rest := strings.Split(strings.TrimPrefix(path, BasePath+"/"), "/")
	schema := schemaOf[rest[0]]
	if repo.Settable(schema) == nil {
		return nil
	}
	switch {
	case method == "POST" && len(rest) == 1:
		return &Takes{Model: schema, Use: "post"}
	case method == "PATCH" && len(rest) == 2 && rest[1] == "{id}":
		return &Takes{Model: schema, Use: "patch"}
	}
	return nil
}

// returnsOf gives what a call answers, or nil when the call is not one of the plain ones: a list, one object, a delta, and a link of
// an object (/users/{id}/memberOf).
func returnsOf(method, path string) *Returns {
	rest := strings.Split(strings.TrimPrefix(path, BasePath+"/"), "/")
	schema := schemaOf[rest[0]]
	if !slices.Contains(modelNames, schema) {
		return nil
	}
	switch {
	case len(rest) == 1 && method == "GET":
		return &Returns{Model: schema, Many: true}
	case len(rest) == 1 && method == "POST":
		return &Returns{Model: schema}
	case len(rest) == 2 && method == "GET" && (rest[1] == "delta" || rest[1] == "delta()"):
		return &Returns{Model: schema, Many: true, Delta: true}
	case len(rest) == 2 && method == "GET" && rest[1] == "{id}":
		return &Returns{Model: schema}
	case len(rest) == 3 && method == "GET" && rest[1] == "{id}":
		if model, many, ok := linkOf(schema, rest[2]); ok {
			return &Returns{Model: model, Many: many}
		}
	}
	return nil
}

// buildModels makes the models from the spec, the metadata, and the calls of this server.
func buildModels(endpoints []EndpointInfo) []Model {
	meta := loadCSDL()
	types := map[string]int{}
	for i, t := range meta.Types {
		types[t.Name] = i
	}
	resource := map[string]string{} // schema -> the first part of the paths
	for seg, schema := range schemaOf {
		resource[schema] = seg
	}
	userDefault := api.DefaultUserProperties

	out := make([]Model, 0, len(modelNames))
	for _, name := range modelNames {
		m := Model{Name: name, Resource: resource[name], Properties: []ModelProperty{}, Relations: []ModelRelation{}}
		settable := repo.Settable(name)
		m.Required = repo.RequiredOnCreate(name)
		notKept := repo.NotKept(name)

		// the properties and the links of the type, and of the types that it is a kind of
		structural, links := map[string]string{}, map[string]string{}
		for t := name; t != ""; {
			i, ok := types[t]
			if !ok {
				break
			}
			for _, p := range meta.Types[i].Props {
				if _, has := structural[p.Name]; !has {
					structural[p.Name] = p.Type // the type that is nearest to the model wins
				}
			}
			for _, n := range meta.Types[i].Navs {
				links[n.Name] = n.Type
			}
			t = shortType(meta.Types[i].Base)
		}
		if i, ok := types[name]; ok {
			if b := shortType(meta.Types[i].Base); b != "entity" {
				m.Base = b
			}
		}

		schema := spec.Load().Schemas[name]
		names := make([]string, 0, len(schema))
		for k := range schema {
			names = append(names, k)
		}
		sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
		for _, k := range names {
			p := schema[k]
			edm, isStructural := structural[k]
			switch {
			case links[k] != "":
				continue // a link, below
			case !isStructural && k != "id":
				if k != "@odata.type" {
					m.Other = append(m.Other, k)
				}
				continue
			}
			mp := ModelProperty{Name: k, Type: shortType(p.Type), ReadOnly: p.ReadOnly, Nullable: p.Nullable, Default: p.Default, Filter: p.Filter}
			if edm != "" { // the metadata knows the type of a list (assignedLicense[]), and the spec says array
				mp.Type, mp.Ref = typeText(edm)
			}
			mp.Note = propertyNotes[name+"."+k]
			if name == "user" { // the default of a user is the list of the Learn page, checked with the real Graph
				mp.Default = slices.Contains(userDefault, k)
			}
			if _, ok := settable[k]; ok {
				mp.Update = !slices.Contains(repo.OnlyOnCreate(name), k)
				mp.Create = "accepted"
				if slices.Contains(m.Required, k) {
					mp.Create = "required"
				}
				mp.ReadOnly = false
			} else if slices.Contains(m.Required, k) {
				mp.Create = "required"
			}
			if slices.Contains(notKept, k) {
				mp.NotKept = true
			}
			m.Properties = append(m.Properties, mp)
		}

		linkNames := make([]string, 0, len(links))
		for k := range links {
			linkNames = append(linkNames, k)
		}
		sort.Strings(linkNames)
		for _, k := range linkNames {
			t := links[k]
			many := strings.HasPrefix(t, "Collection(")
			t = strings.TrimSuffix(strings.TrimPrefix(t, "Collection("), ")")
			m.Relations = append(m.Relations, ModelRelation{Name: k, Type: shortType(t), Many: many, Calls: relationCalls(endpoints, m.Resource, k)})
		}
		out = append(out, m)
	}
	return out
}

// relationCalls gives the calls of dollycli on the link of a kind of object: /users/{id}/memberOf and what is below it.
func relationCalls(endpoints []EndpointInfo, resource, link string) []string {
	if resource == "" {
		return nil
	}
	prefix := BasePath + "/" + resource + "/{id}/" + link
	var out []string
	for _, e := range endpoints {
		if e.Path == prefix || strings.HasPrefix(e.Path, prefix+"/") || strings.HasPrefix(e.Path, prefix+"(") {
			out = append(out, e.Method+" "+e.Path)
		}
	}
	return out
}
