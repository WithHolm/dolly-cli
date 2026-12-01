// Package provision runs the synchronization jobs of the service principals: a started job reads the users and groups of the world, maps them with the schema of
// the job, and sends them to a SCIM endpoint. It is a test double of the provisioning service of Entra, and it is a guess from the documentation (see
// docs/synchronization.md): what Entra sends exactly could not be checked.
package provision

import (
	"fmt"
	"strings"
)

// The expressions of an attribute mapping: [attribute], "constant", and the functions Switch, Join, ToLower, ToUpper, and Coalesce. Entra has many more. A mapping that
// uses another function is an error of its entry, and its text names the function, so a person can see what dollycli does not do.

type node interface {
	eval(attrs map[string]any) (any, error)
}

type (
	refNode   string // [name]
	constNode string // "text"
	nilNode   struct{}
	callNode  struct {
		name string
		args []node
	}
)

func (n refNode) eval(attrs map[string]any) (any, error) { return attrs[string(n)], nil }
func (n constNode) eval(map[string]any) (any, error)     { return string(n), nil }
func (nilNode) eval(map[string]any) (any, error)         { return nil, nil }

// text writes a value as a string. A bool is True or False, as the expressions of Entra have it.
func text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if x {
			return "True"
		}
		return "False"
	case string:
		return x
	}
	return fmt.Sprint(v)
}

func (c callNode) eval(attrs map[string]any) (any, error) {
	vals := make([]any, len(c.args))
	for i, a := range c.args {
		v, err := a.eval(attrs)
		if err != nil {
			return nil, err
		}
		vals[i] = v
	}
	switch strings.ToLower(c.name) {
	case "switch":
		// Switch(source, default, key1, value1, key2, value2, ...)
		if len(vals) < 2 {
			return nil, fmt.Errorf("Switch needs a source and a default")
		}
		for i := 2; i+1 < len(vals); i += 2 {
			if strings.EqualFold(text(vals[0]), text(vals[i])) {
				return vals[i+1], nil
			}
		}
		return vals[1], nil
	case "join":
		// Join(separator, a, b, ...): the parts that are not empty
		if len(vals) < 1 {
			return nil, fmt.Errorf("Join needs a separator")
		}
		var parts []string
		for _, v := range vals[1:] {
			if s := text(v); s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) == 0 {
			return nil, nil
		}
		return strings.Join(parts, text(vals[0])), nil
	case "tolower", "toupper":
		if len(vals) < 1 || vals[0] == nil {
			return nil, nil
		}
		if strings.EqualFold(c.name, "tolower") {
			return strings.ToLower(text(vals[0])), nil
		}
		return strings.ToUpper(text(vals[0])), nil
	case "coalesce":
		for _, v := range vals {
			if text(v) != "" {
				return v, nil
			}
		}
		return nil, nil
	}
	return nil, fmt.Errorf("the function %s is not supported by dollycli", c.name)
}

// parseExpr reads an expression.
func parseExpr(s string) (node, error) {
	p := &parser{s: s}
	n, err := p.expr()
	if err != nil {
		return nil, err
	}
	p.space()
	if p.i < len(p.s) {
		return nil, fmt.Errorf("unexpected %q in the expression %q", p.s[p.i:], s)
	}
	return n, nil
}

type parser struct {
	s string
	i int
}

func (p *parser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] == '\t' || p.s[p.i] == '\n' || p.s[p.i] == '\r') {
		p.i++
	}
}

func (p *parser) expr() (node, error) {
	p.space()
	if p.i >= len(p.s) || p.s[p.i] == ',' || p.s[p.i] == ')' {
		return nilNode{}, nil // an empty argument, as in Switch([IsSoftDeleted], , "False", ...)
	}
	switch c := p.s[p.i]; {
	case c == '[':
		end := strings.IndexByte(p.s[p.i:], ']')
		if end < 0 {
			return nil, fmt.Errorf("a [ has no ] in the expression %q", p.s)
		}
		name := p.s[p.i+1 : p.i+end]
		p.i += end + 1
		return refNode(name), nil
	case c == '"':
		var b strings.Builder
		p.i++
		for p.i < len(p.s) {
			ch := p.s[p.i]
			switch {
			case ch == '\\' && p.i+1 < len(p.s):
				b.WriteByte(p.s[p.i+1])
				p.i += 2
				continue
			case ch == '"':
				if p.i+1 < len(p.s) && p.s[p.i+1] == '"' { // "" is a quote inside a text, as in Entra
					b.WriteByte('"')
					p.i += 2
					continue
				}
				p.i++
				return constNode(b.String()), nil
			}
			b.WriteByte(ch)
			p.i++
		}
		return nil, fmt.Errorf("a text has no end in the expression %q", p.s)
	}
	start := p.i
	for p.i < len(p.s) && (p.s[p.i] == '_' || p.s[p.i] >= '0' && p.s[p.i] <= '9' || p.s[p.i]|0x20 >= 'a' && p.s[p.i]|0x20 <= 'z') {
		p.i++
	}
	name := p.s[start:p.i]
	p.space()
	if name == "" || p.i >= len(p.s) || p.s[p.i] != '(' {
		return nil, fmt.Errorf("cannot read the expression %q at %q", p.s, p.s[start:])
	}
	p.i++
	call := callNode{name: name}
	for {
		arg, err := p.expr()
		if err != nil {
			return nil, err
		}
		call.args = append(call.args, arg)
		p.space()
		if p.i >= len(p.s) {
			return nil, fmt.Errorf("a ( has no ) in the expression %q", p.s)
		}
		if p.s[p.i] == ',' {
			p.i++
			continue
		}
		if p.s[p.i] == ')' {
			p.i++
			if len(call.args) == 1 {
				if _, empty := call.args[0].(nilNode); empty {
					call.args = nil
				}
			}
			return call, nil
		}
		return nil, fmt.Errorf("unexpected %q in the expression %q", p.s[p.i:], p.s)
	}
}

// evalSource gives the value of the source of an attribute mapping for the attributes of an object.
func evalSource(src map[string]any, attrs map[string]any) (any, error) {
	expr, _ := src["expression"].(string)
	typ, _ := src["type"].(string)
	name, _ := src["name"].(string)
	if strings.TrimSpace(expr) == "" {
		switch typ {
		case "Constant":
			return name, nil
		case "Attribute", "":
			return attrs[name], nil
		}
		return nil, fmt.Errorf("the source of type %s has no expression", typ)
	}
	n, err := parseExpr(expr)
	if err != nil {
		return nil, err
	}
	return n.eval(attrs)
}
