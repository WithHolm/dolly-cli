package provision

import "testing"

func TestScopeOperators(t *testing.T) {
	attrs := map[string]any{"department": "Sales", "city": "", "accountEnabled": true, "employeeId": "1500000", "mail": "ada@acme.example", "proxyAddresses": []any{"a", "b"}}
	for _, c := range []struct {
		attr, op string
		values   []string
		want     bool
	}{
		{"department", "EQUALS", []string{"Sales"}, true},
		{"department", "EQUALS", []string{"sales"}, false}, // the case matters (Entra page)
		{"department", "equals", []string{"Eng", "Sales"}, true},
		{"department", "NOT EQUALS", []string{"Eng"}, true},
		{"department", "NOT_EQUALS", []string{"Eng", "Sales"}, false}, // a negative operator needs none of the values
		{"mail", "INCLUDES", []string{"acme"}, true},
		{"mail", "ENDS_WITH", []string{".example"}, true},
		{"mail", "STARTS_WITH", []string{"ada@"}, true},
		{"mail", "REGEX MATCH", []string{`^ada@.*\.example$`}, true},
		{"mail", "NOT REGEX MATCH", []string{`^bob`}, true},
		{"employeeId", "GREATER_THAN", []string{"1000000"}, true},
		{"employeeId", "LESS_THAN_OR_EQUALS", []string{"1000000"}, false},
		{"department", "GREATER_THAN", []string{"1"}, false}, // not an integer
		{"accountEnabled", "IS TRUE", nil, true},
		{"accountEnabled", "IS FALSE", nil, false},
		{"city", "IS NULL", nil, true},
		{"nothing", "IS NULL", nil, true},
		{"department", "IS NOT NULL", nil, true},
		{"city", "EQUALS", []string{""}, false},            // an empty value is false, whatever the operator
		{"city", "NOT EQUALS", []string{"x"}, false},       // and so is a negative one
		{"proxyAddresses", "EQUALS", []string{"a"}, false}, // no filter on a multi-valued attribute
		{"DEPARTMENT", "EQUALS", []string{"Sales"}, true},  // the name of the attribute does not depend on the case
	} {
		got, err := clause{attr: c.attr, op: normalOp(c.op), values: c.values}.eval(attrs)
		if err != nil || got != c.want {
			t.Errorf("%s %s %v = %v, %v; want %v", c.attr, c.op, c.values, got, err, c.want)
		}
	}
	if _, err := (clause{attr: "department", op: "LIKE", values: []string{"x"}}).eval(attrs); err == nil {
		t.Error("an operator that is not known is an error")
	}
	if _, err := (clause{attr: "department", op: "REGEX_MATCH", values: []string{"("}}).eval(attrs); err == nil {
		t.Error("a pattern that is not valid is an error")
	}
}

func TestScopeGroupsAreOr_ClausesAreAnd(t *testing.T) {
	om := map[string]any{"scope": map[string]any{"groups": []any{
		map[string]any{"clauses": []any{
			map[string]any{"sourceOperandName": "department", "operatorName": "EQUALS", "targetOperand": map[string]any{"values": []any{"Sales"}}},
			map[string]any{"sourceOperandName": "city", "operatorName": "EQUALS", "targetOperand": map[string]any{"values": []any{"Oslo"}}},
		}},
		map[string]any{"clauses": []any{
			map[string]any{"sourceOperandName": "department", "operatorName": "EQUALS", "targetOperand": map[string]any{"values": []any{"Legal"}}},
		}},
	}}}
	s := scopeOf(om)
	for attrs, want := range map[string]bool{
		"Sales,Oslo": true, "Sales,Bergen": false, "Legal,Bergen": true, "Eng,Oslo": false,
	} {
		d, c := attrs[:len(attrs)-len(attrs[indexComma(attrs):])], attrs[indexComma(attrs)+1:]
		got, err := s.match(map[string]any{"department": d, "city": c})
		if err != nil || got != want {
			t.Errorf("%s = %v, %v; want %v", attrs, got, err, want)
		}
	}
	if ok, _ := scopeOf(map[string]any{}).match(map[string]any{}); !ok {
		t.Error("no scope: every object is in scope")
	}
}

func indexComma(s string) int {
	for i := range s {
		if s[i] == ',' {
			return i
		}
	}
	return len(s) - 1
}
