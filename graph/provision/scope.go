package provision

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The scoping filter of an object mapping (Learn: filter, filterGroup, filterClause, filterOperand; and the page of Entra "Scoping users or groups to be provisioned
// with scoping filters"). An object is in scope when every clause of at least one group is true. No groups: every object is in scope. A clause tests one attribute of the
// source object. A filter that tests a multi-valued attribute is false, and so is any operator except IS NULL when the value is empty (the Entra page says both).
//
// The names of the operators in Graph are not written in the pages that were read, except EQUALS. The portal of Entra shows EQUALS, NOT EQUALS, REGEX MATCH, and so on,
// so a name here can have spaces or underscores, in any case: "NOT EQUALS" and "not_equals" are one operator.

type clause struct {
	attr, op string
	values   []string
}

// scope is the list of groups of clauses.
type scope [][]clause

// scopeOf reads the scope of an object mapping. A mapping with no scope has no groups.
func scopeOf(om map[string]any) scope {
	sc, _ := om["scope"].(map[string]any)
	groups, _ := sc["groups"].([]any)
	var out scope
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		var cl []clause
		list, _ := gm["clauses"].([]any)
		for _, c := range list {
			cm, _ := c.(map[string]any)
			t, _ := cm["targetOperand"].(map[string]any)
			var values []string
			vs, _ := t["values"].([]any)
			for _, v := range vs {
				values = append(values, text(v))
			}
			cl = append(cl, clause{attr: str(cm["sourceOperandName"]), op: normalOp(str(cm["operatorName"])), values: values})
		}
		out = append(out, cl)
	}
	return out
}

func normalOp(name string) string {
	return strings.ToUpper(strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '_' || r == '-' }), "_"))
}

// Operators lists the operators that a clause can have, as the portal of Entra names them.
var Operators = []string{"EQUALS", "NOT_EQUALS", "REGEX_MATCH", "NOT_REGEX_MATCH", "INCLUDES", "ENDS_WITH", "STARTS_WITH", "GREATER_THAN", "GREATER_THAN_OR_EQUALS",
	"LESS_THAN", "LESS_THAN_OR_EQUALS", "IS_TRUE", "IS_FALSE", "IS_NULL", "IS_NOT_NULL"}

// match says if an object is in scope. An error is a clause that cannot be evaluated (an operator that is not known, or a pattern that is not valid).
func (s scope) match(attrs map[string]any) (bool, error) {
	if len(s) == 0 {
		return true, nil
	}
	var firstErr error
	for _, g := range s {
		all := true
		for _, c := range g {
			ok, err := c.eval(attrs)
			if err != nil && firstErr == nil {
				firstErr = err
			}
			if err != nil || !ok {
				all = false
				break
			}
		}
		if all {
			return true, nil
		}
	}
	return false, firstErr
}

func lookup(attrs map[string]any, name string) (any, bool) {
	if v, ok := attrs[name]; ok {
		return v, true
	}
	for k, v := range attrs {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}
	return nil, false
}

func (c clause) eval(attrs map[string]any) (bool, error) {
	v, _ := lookup(attrs, c.attr)
	if _, multi := v.([]any); multi {
		return false, nil // not supported by the service, and false there
	}
	if _, multi := v.([]string); multi {
		return false, nil
	}
	empty := v == nil || text(v) == ""
	switch c.op {
	case "IS_NULL":
		return empty, nil
	case "IS_NOT_NULL":
		return !empty, nil
	}
	known := false
	for _, o := range Operators {
		known = known || o == c.op
	}
	if !known {
		return false, fmt.Errorf("the operator %q of the filter on %s is not supported", c.op, c.attr)
	}
	if empty {
		return false, nil
	}
	s := text(v)
	switch c.op {
	case "IS_TRUE":
		return strings.EqualFold(s, "true"), nil
	case "IS_FALSE":
		return strings.EqualFold(s, "false"), nil
	}
	// the operators with a value: a positive one is true when any of the values fits, and a negative one when none of them does
	negative := c.op == "NOT_EQUALS" || c.op == "NOT_REGEX_MATCH"
	for _, want := range c.values {
		ok, err := compareScope(c.op, s, want)
		if err != nil {
			return false, fmt.Errorf("the filter on %s: %w", c.attr, err)
		}
		if negative && !ok {
			return false, nil
		}
		if !negative && ok {
			return true, nil
		}
	}
	return negative && len(c.values) > 0, nil
}

// compareScope tests one value. The text operators care about the case (the Entra page says so).
func compareScope(op, have, want string) (bool, error) {
	switch op {
	case "EQUALS":
		return have == want, nil
	case "NOT_EQUALS":
		return have != want, nil
	case "INCLUDES":
		return strings.Contains(have, want), nil
	case "ENDS_WITH":
		return strings.HasSuffix(have, want), nil
	case "STARTS_WITH":
		return strings.HasPrefix(have, want), nil
	case "REGEX_MATCH", "NOT_REGEX_MATCH":
		re, err := regexp.Compile(want)
		if err != nil {
			return false, fmt.Errorf("the pattern %q is not valid: %v", want, err)
		}
		return re.MatchString(have) == (op == "REGEX_MATCH"), nil
	}
	// the number operators: both sides must be integers (the Entra page says so)
	a, errA := strconv.ParseInt(strings.TrimSpace(have), 10, 64)
	b, errB := strconv.ParseInt(strings.TrimSpace(want), 10, 64)
	if errA != nil || errB != nil {
		return false, nil
	}
	switch op {
	case "GREATER_THAN":
		return a > b, nil
	case "GREATER_THAN_OR_EQUALS":
		return a >= b, nil
	case "LESS_THAN":
		return a < b, nil
	case "LESS_THAN_OR_EQUALS":
		return a <= b, nil
	}
	return false, fmt.Errorf("the operator %q is not supported", op)
}
