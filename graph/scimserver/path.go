package scimserver

import (
	"fmt"
	"strconv"
	"strings"
)

// The paths and the filters of SCIM (RFC 7644, sections 3.4.2.2 and 3.5.2). A path is dotted (name.givenName), can have a filter in a step
// (emails[type eq "work"].value), and can start with the URN of an extension (urn:...:enterprise:2.0:User:department). The names of attributes do not
// depend on the case.

// Doc is one SCIM resource, as JSON.
type Doc = map[string]any

// step is one name of a path, and the filter that picks the elements of a list.
type step struct {
	name   string
	filter Filter
}

// Filter says if a resource, or an element of a list, matches.
type Filter interface{ Match(d Doc) bool }

// get finds a key without looking at the case.
func get(m Doc, name string) (string, any, bool) {
	if v, ok := m[name]; ok {
		return name, v, true
	}
	for k, v := range m {
		if strings.EqualFold(k, name) {
			return k, v, true
		}
	}
	return name, nil, false
}

func isCoreSchema(urn string) bool {
	return strings.EqualFold(urn, SchemaUser) || strings.EqualFold(urn, SchemaGroup)
}

// parsePath splits a path into its steps. An extension URN is the first step. The URN of the core schema is left out, as it names nothing more.
func parsePath(p string) ([]step, error) {
	urn := ""
	if strings.HasPrefix(strings.ToLower(p), "urn:") {
		head := p
		if i := strings.IndexByte(p, '['); i >= 0 {
			head = p[:i]
		}
		c := strings.LastIndex(head, ":")
		if c < 0 || c == len(p)-1 {
			return nil, fmt.Errorf("the path %q has no attribute after its schema", p)
		}
		urn, p = p[:c], p[c+1:]
	}
	var steps []step
	if urn != "" && !isCoreSchema(urn) {
		steps = append(steps, step{name: urn})
	}
	for _, seg := range splitPath(p) {
		st := step{name: seg}
		if i := strings.IndexByte(seg, '['); i >= 0 {
			if !strings.HasSuffix(seg, "]") {
				return nil, fmt.Errorf("the path %q has a filter that is not closed", p)
			}
			f, err := ParseFilter(seg[i+1 : len(seg)-1])
			if err != nil {
				return nil, err
			}
			st.name, st.filter = seg[:i], f
		}
		if st.name == "" {
			return nil, fmt.Errorf("the path %q has an empty name", p)
		}
		steps = append(steps, st)
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("the path is empty")
	}
	return steps, nil
}

// splitPath cuts a path at the dots that are not in a filter.
func splitPath(p string) []string {
	var out []string
	depth, quote, start := 0, false, 0
	for i := 0; i < len(p); i++ {
		switch c := p[i]; {
		case quote:
			if c == '\\' {
				i++
			} else if c == '"' {
				quote = false
			}
		case c == '"':
			quote = true
		case c == '[':
			depth++
		case c == ']':
			depth--
		case c == '.' && depth == 0:
			out = append(out, p[start:i])
			start = i + 1
		}
	}
	return append(out, p[start:])
}

// ---- filters ----

type tok struct {
	str bool // a quoted text
	s   string
}

func tokens(s string) ([]tok, error) {
	var out []tok
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == ' ' || c == '\t':
			i++
		case c == '(' || c == ')':
			out = append(out, tok{s: string(c)})
			i++
		case c == '"':
			j := i + 1
			for j < len(s) && s[j] != '"' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) {
				return nil, fmt.Errorf("a text in the filter is not closed")
			}
			text, err := strconv.Unquote(s[i : j+1])
			if err != nil {
				return nil, fmt.Errorf("a text in the filter is not valid: %s", s[i:j+1])
			}
			out = append(out, tok{str: true, s: text})
			i = j + 1
		default: // a word: an attribute path (it can have a filter in brackets), an operator, or a value
			j, depth, quote := i, 0, false
			for ; j < len(s); j++ {
				c := s[j]
				if quote {
					if c == '\\' {
						j++
					} else if c == '"' {
						quote = false
					}
					continue
				}
				if c == '"' {
					quote = true
				} else if c == '[' {
					depth++
				} else if c == ']' {
					depth--
				} else if depth == 0 && (c == ' ' || c == '\t' || c == '(' || c == ')') {
					break
				}
			}
			out = append(out, tok{s: s[i:j]})
			i = j
		}
	}
	return out, nil
}

type (
	and struct{ a, b Filter }
	or  struct{ a, b Filter }
	not struct{ a Filter }
	cmp struct {
		steps []step
		attr  string // the text of the path, to build an element from "type eq "work""
		op    string
		val   any
	}
	fparser struct {
		t []tok
		i int
	}
)

func (f and) Match(d Doc) bool { return f.a.Match(d) && f.b.Match(d) }
func (f or) Match(d Doc) bool  { return f.a.Match(d) || f.b.Match(d) }
func (f not) Match(d Doc) bool { return !f.a.Match(d) }

// ParseFilter reads a SCIM filter: the operators eq, ne, co, sw, ew, gt, ge, lt, le, and pr, with and, or, not, and brackets.
func ParseFilter(s string) (Filter, error) {
	t, err := tokens(s)
	if err != nil {
		return nil, err
	}
	if len(t) == 0 {
		return nil, fmt.Errorf("the filter is empty")
	}
	p := &fparser{t: t}
	f, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.i < len(p.t) {
		return nil, fmt.Errorf("the filter has %q where an operator was expected", p.t[p.i].s)
	}
	return f, nil
}

func (p *fparser) word(w string) bool {
	if p.i < len(p.t) && !p.t[p.i].str && strings.EqualFold(p.t[p.i].s, w) {
		p.i++
		return true
	}
	return false
}

func (p *fparser) or() (Filter, error) {
	l, err := p.and()
	for err == nil && p.word("or") {
		var r Filter
		if r, err = p.and(); err == nil {
			l = or{l, r}
		}
	}
	return l, err
}

func (p *fparser) and() (Filter, error) {
	l, err := p.unary()
	for err == nil && p.word("and") {
		var r Filter
		if r, err = p.unary(); err == nil {
			l = and{l, r}
		}
	}
	return l, err
}

func (p *fparser) unary() (Filter, error) {
	if p.word("not") {
		if !p.word("(") {
			return nil, fmt.Errorf("not must be followed by a bracket")
		}
		f, err := p.or()
		if err != nil {
			return nil, err
		}
		if !p.word(")") {
			return nil, fmt.Errorf("a bracket in the filter is not closed")
		}
		return not{f}, nil
	}
	if p.word("(") {
		f, err := p.or()
		if err != nil {
			return nil, err
		}
		if !p.word(")") {
			return nil, fmt.Errorf("a bracket in the filter is not closed")
		}
		return f, nil
	}
	if p.i >= len(p.t) || p.t[p.i].str {
		return nil, fmt.Errorf("the filter is not complete")
	}
	// a valuePath filter (emails[type eq "work" and value co "acme"]) is a whole filter: it matches when it picks an element
	if steps, err := parsePath(p.t[p.i].s); err == nil && len(steps) > 0 && steps[len(steps)-1].filter != nil {
		if p.i+1 >= len(p.t) || (!p.t[p.i+1].str && isConnector(p.t[p.i+1].s)) {
			c := &cmp{attr: p.t[p.i].s, op: "pr", steps: steps}
			p.i++
			return c, nil
		}
	}
	if p.i+1 >= len(p.t) {
		return nil, fmt.Errorf("the filter is not complete")
	}
	c := &cmp{attr: p.t[p.i].s, op: strings.ToLower(p.t[p.i+1].s)}
	var err error
	if c.steps, err = parsePath(c.attr); err != nil {
		return nil, err
	}
	p.i += 2
	switch c.op {
	case "pr":
		return c, nil
	case "eq", "ne", "co", "sw", "ew", "gt", "ge", "lt", "le":
	default:
		return nil, fmt.Errorf("the operator %q is not known", c.op)
	}
	if p.i >= len(p.t) {
		return nil, fmt.Errorf("the filter has no value after %s", c.op)
	}
	v := p.t[p.i]
	p.i++
	switch {
	case v.str:
		c.val = v.s
	case v.s == "true", v.s == "false":
		c.val = v.s == "true"
	case v.s == "null":
		c.val = nil
	default:
		n, err := strconv.ParseFloat(v.s, 64)
		if err != nil {
			return nil, fmt.Errorf("the value %q is not a text (in quotes), a number, true, false, or null", v.s)
		}
		c.val = n
	}
	return c, nil
}

// isConnector says if a word ends a filter term: and, or, or a closing bracket.
func isConnector(s string) bool {
	switch strings.ToLower(s) {
	case "and", "or", ")":
		return true
	}
	return false
}

// values gives every value that a path reaches in a resource. A list gives its elements.
func values(cur any, steps []step) []any {
	if len(steps) == 0 {
		if list, ok := cur.([]any); ok {
			return list
		}
		return []any{cur}
	}
	switch c := cur.(type) {
	case []any:
		var out []any
		for _, e := range c {
			out = append(out, values(e, steps)...)
		}
		return out
	case Doc:
		_, v, ok := get(c, steps[0].name)
		if !ok {
			return nil
		}
		if steps[0].filter != nil {
			list, _ := v.([]any)
			var out []any
			for _, e := range list {
				if em, ok := e.(Doc); ok && steps[0].filter.Match(em) {
					out = append(out, values(em, steps[1:])...)
				}
			}
			return out
		}
		return values(v, steps[1:])
	}
	return nil
}

func (c *cmp) Match(d Doc) bool {
	for _, v := range values(d, c.steps) {
		if c.op == "pr" {
			if s, isText := v.(string); v != nil && (!isText || s != "") {
				return true
			}
			continue
		}
		if compare(c.op, v, c.val) {
			return true
		}
	}
	return false
}

func compare(op string, have, want any) bool {
	switch h := have.(type) {
	case string:
		w, ok := want.(string)
		if !ok {
			return op == "ne"
		}
		h, w = strings.ToLower(h), strings.ToLower(w)
		switch op {
		case "eq":
			return h == w
		case "ne":
			return h != w
		case "co":
			return strings.Contains(h, w)
		case "sw":
			return strings.HasPrefix(h, w)
		case "ew":
			return strings.HasSuffix(h, w)
		case "gt":
			return h > w
		case "ge":
			return h >= w
		case "lt":
			return h < w
		case "le":
			return h <= w
		}
	case float64:
		w, ok := want.(float64)
		if !ok {
			return op == "ne"
		}
		switch op {
		case "eq":
			return h == w
		case "ne":
			return h != w
		case "gt":
			return h > w
		case "ge":
			return h >= w
		case "lt":
			return h < w
		case "le":
			return h <= w
		}
	case bool:
		w, ok := want.(bool)
		if !ok {
			return op == "ne"
		}
		return (op == "eq" && h == w) || (op == "ne" && h != w)
	case nil:
		return (op == "eq" && want == nil) || (op == "ne" && want != nil)
	}
	return op == "ne"
}

// ---- changing a resource ----

// set changes the resource at a path. op is "add" or "replace".
func set(m Doc, steps []step, op string, val any) *Error {
	st := steps[0]
	key, cur, exists := get(m, st.name)
	if !exists {
		key = st.name
	}
	if st.filter == nil {
		if len(steps) == 1 {
			list, isList := cur.([]any)
			switch add := val.(type) {
			case []any:
				if op == "add" && isList {
					m[key] = appendNew(list, add)
					return nil
				}
			case Doc:
				if op == "add" && isList {
					m[key] = appendNew(list, []any{add})
					return nil
				}
				if sub, ok := cur.(Doc); ok && op == "add" {
					for k, v := range add {
						sub[k] = v
					}
					return nil
				}
			}
			m[key] = val
			return nil
		}
		if list, isList := cur.([]any); isList && len(list) > 0 { // a sub-attribute of a multi-valued attribute: each element gets it, with its other fields kept
			for _, e := range list {
				if em, ok := e.(Doc); ok {
					if err := set(em, steps[1:], op, val); err != nil {
						return err
					}
				}
			}
			return nil
		}
		sub, ok := cur.(Doc)
		if !ok {
			sub = Doc{}
			m[key] = sub
		}
		return set(sub, steps[1:], op, val)
	}
	list, _ := cur.([]any)
	matched := false
	for i, e := range list {
		em, ok := e.(Doc)
		if !ok || !st.filter.Match(em) {
			continue
		}
		matched = true
		if len(steps) == 1 {
			list[i] = val
			continue
		}
		if err := set(em, steps[1:], op, val); err != nil {
			return err
		}
	}
	if matched {
		return nil
	}
	// nothing is there: a filter of one "attr eq value" tells what the new element is
	c, ok := st.filter.(*cmp)
	if !ok || c.op != "eq" || len(c.steps) != 1 {
		return &Error{Status: 400, Type: "noTarget", Detail: fmt.Sprintf("The filter in the path of %s picks no element, and it cannot make one.", st.name)}
	}
	elem := Doc{c.steps[0].name: c.val}
	if len(steps) == 1 {
		if vm, isDoc := val.(Doc); isDoc {
			for k, v := range vm {
				elem[k] = v
			}
		}
	} else if err := set(elem, steps[1:], op, val); err != nil {
		return err
	}
	if len(list) == 0 && (strings.EqualFold(st.name, "emails") || strings.EqualFold(st.name, "phoneNumbers") || strings.EqualFold(st.name, "addresses")) {
		elem["primary"] = true
	}
	m[key] = append(list, elem)
	return nil
}

// appendNew adds the elements that the list does not have yet. Two elements with the same "value" are one element.
func appendNew(list, add []any) []any {
	for _, a := range add {
		dup := false
		if am, ok := a.(Doc); ok {
			if av, has := am["value"]; has {
				for _, e := range list {
					if em, ok := e.(Doc); ok && em["value"] == av {
						dup = true
					}
				}
			}
		}
		if !dup {
			list = append(list, a)
		}
	}
	return list
}

// remove takes a value away at a path. A path that reaches nothing is not an error.
func remove(m Doc, steps []step) {
	st := steps[0]
	key, cur, exists := get(m, st.name)
	if !exists {
		return
	}
	if st.filter == nil {
		if len(steps) == 1 {
			delete(m, key)
			return
		}
		if sub, ok := cur.(Doc); ok {
			remove(sub, steps[1:])
			if len(sub) == 0 {
				delete(m, key)
			}
		}
		return
	}
	list, _ := cur.([]any)
	var keep []any
	for _, e := range list {
		em, ok := e.(Doc)
		if !ok || !st.filter.Match(em) {
			keep = append(keep, e)
			continue
		}
		if len(steps) == 1 {
			continue // the whole element goes
		}
		remove(em, steps[1:])
		if hasMore(em) {
			keep = append(keep, em)
		}
	}
	if len(keep) == 0 {
		delete(m, key)
	} else {
		m[key] = keep
	}
}

// hasMore says if an element of a list has more than its type, its primary mark, and its display text.
func hasMore(e Doc) bool {
	for k := range e {
		if k != "type" && k != "primary" && k != "display" {
			return true
		}
	}
	return false
}
