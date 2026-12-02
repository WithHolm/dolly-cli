package graph

import (
	"sort"
	"strings"
)

// The types that a property can be made of, for the model explorer: a complex type has properties of its own
// (passwordProfile), and an enum is a list of values. They come from the metadata (the types that dollycli serves).

// TypeProperty is one property of a complex type.
type TypeProperty struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Ref      string `json:"ref,omitempty"` // the type that it is made of, when it has parts of its own
	Nullable bool   `json:"nullable,omitempty"`
}

// TypeModel is a complex type or an enum.
type TypeModel struct {
	Name       string         `json:"name"`
	Kind       string         `json:"kind"` // complex, or enum
	Values     []string       `json:"values,omitempty"`
	Properties []TypeProperty `json:"properties,omitempty"`
}

// propertyNotes say what dollycli does with a property that the type does not say. The key is model.property.
var propertyNotes = map[string]string{
	"user.passwordProfile":                "dollycli takes it and keeps no password.",
	"user.onPremisesExtensionAttributes":  "A change merges it: the attributes in the body are set, and the others stay.",
}

// the names of the primitive types of OData, as the rest of the page writes them
var primitiveNames = map[string]string{
	"Edm.String": "string", "Edm.Boolean": "boolean", "Edm.Int16": "integer", "Edm.Int32": "integer", "Edm.Int64": "integer", "Edm.Byte": "integer",
	"Edm.Double": "number", "Edm.Single": "number", "Edm.Decimal": "number", "Edm.DateTimeOffset": "dateTime", "Edm.Date": "date",
	"Edm.TimeOfDay": "time", "Edm.Duration": "duration", "Edm.Guid": "guid", "Edm.Binary": "binary", "Edm.Stream": "stream",
}

// typeText writes the type of a property as the page shows it: string, assignedLicense[], onPremisesExtensionAttributes. The second value
// is the complex type or the enum that it is made of, when the metadata has one: the page can open it.
func typeText(edm string) (text, ref string) {
	many := strings.HasPrefix(edm, "Collection(")
	t := strings.TrimSuffix(strings.TrimPrefix(edm, "Collection("), ")")
	if p, ok := primitiveNames[t]; ok {
		text = p
	} else {
		text = strings.TrimPrefix(t, "Edm.")
		text = shortType(text)
		if hasType(text) {
			ref = text
		}
	}
	if many {
		text += "[]"
	}
	return text, ref
}

// hasType says if the metadata has a complex type or an enum of this name.
func hasType(name string) bool {
	meta := loadCSDL()
	for _, c := range meta.Complex {
		if c.Name == name {
			return true
		}
	}
	for _, e := range meta.Enums {
		if e.Name == name {
			return true
		}
	}
	return false
}

// buildTypes gives the complex types and the enums that the properties of the models are made of, and what those are made of in turn.
func buildTypes(models []Model) []TypeModel {
	meta := loadCSDL()
	complexByName := map[string]int{}
	for i, c := range meta.Complex {
		complexByName[c.Name] = i
	}
	enumByName := map[string]int{}
	for i, e := range meta.Enums {
		enumByName[e.Name] = i
	}

	seen := map[string]bool{}
	var queue []string
	add := func(ref string) {
		if ref != "" && !seen[ref] {
			seen[ref] = true
			queue = append(queue, ref)
		}
	}
	for _, m := range models {
		for _, p := range m.Properties {
			add(p.Ref)
		}
	}

	var out []TypeModel
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if i, ok := enumByName[name]; ok {
			t := TypeModel{Name: name, Kind: "enum"}
			for _, m := range meta.Enums[i].Members {
				t.Values = append(t.Values, m.Name)
			}
			out = append(out, t)
			continue
		}
		i, ok := complexByName[name]
		if !ok {
			continue
		}
		// the properties of the base types come first
		var chain []int
		for c := i; ; {
			chain = append([]int{c}, chain...)
			base := shortType(meta.Complex[c].Base)
			next, has := complexByName[base]
			if !has {
				break
			}
			c = next
		}
		t := TypeModel{Name: name, Kind: "complex"}
		for _, c := range chain {
			for _, p := range meta.Complex[c].Props {
				text, ref := typeText(p.Type)
				t.Properties = append(t.Properties, TypeProperty{Name: p.Name, Type: text, Ref: ref, Nullable: p.Nullable != "false"})
				add(ref)
			}
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}
