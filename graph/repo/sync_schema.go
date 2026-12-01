package repo

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// The schema of a synchronization job: what is synchronized, and how (directories, and rules with object mappings and attribute mappings). The default
// schema of the template scim is a guess from memory of the custom app template of Entra ("Azure Active Directory" to "customappsso"). Learn gives the
// shapes (synchronizationSchema, synchronizationRule, objectMapping, attributeMapping, attributeMappingSource), and not a schema to copy.

const (
	// SyncSourceDirectory and SyncTargetDirectory are the names of the two directories of the default schema.
	SyncSourceDirectory = "Azure Active Directory"
	SyncTargetDirectory = "customappsso"
	// The SCIM schema URNs of the objects.
	SCIMUser       = "urn:ietf:params:scim:schemas:core:2.0:User"
	SCIMGroup      = "urn:ietf:params:scim:schemas:core:2.0:Group"
	SCIMEnterprise = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"
)

// attrMap makes the mapping of one attribute. expr is the expression of the source, for example [mail] or Join("@", [mailNickname], "x.example").
func attrMap(target, expr string, matching int) Object {
	return Object{
		"defaultValue": nil, "exportMissingReferences": false, "flowBehavior": "FlowWhenChanged", "flowType": "Always", "matchingPriority": matching,
		"targetAttributeName": target,
		"source":              Object{"expression": expr, "name": expr, "type": "Attribute", "parameters": []any{}},
	}
}

func attrDefs(names ...string) []any {
	out := make([]any, len(names))
	for i, n := range names {
		out[i] = Object{"name": n, "type": "String", "anchor": false, "caseExact": false, "multivalued": false, "mutability": "ReadWrite", "required": false, "referencedObjects": []any{}}
	}
	return out
}

// defaultSCIMSchema is the schema of a new job of the template scim.
func defaultSCIMSchema() Object {
	userMappings := []any{
		attrMap("userName", "[userPrincipalName]", 1),
		attrMap("active", `Switch([IsSoftDeleted], , "False", "True", "True", "False")`, 0),
		attrMap("displayName", "[displayName]", 0),
		attrMap("title", "[jobTitle]", 0),
		attrMap(`emails[type eq "work"].value`, "[mail]", 0),
		attrMap("name.givenName", "[givenName]", 0),
		attrMap("name.familyName", "[surname]", 0),
		attrMap("externalId", "[mailNickname]", 0),
		attrMap(SCIMEnterprise+":department", "[department]", 0),
	}
	groupMappings := []any{
		attrMap("displayName", "[displayName]", 1),
		attrMap("externalId", "[objectId]", 0),
		attrMap("members", "[members]", 0),
	}
	mapping := func(name, source, target string, attrs []any) Object {
		return Object{"name": name, "sourceObjectName": source, "targetObjectName": target, "enabled": true, "flowTypes": "Add,Update,Delete", "scope": nil,
			"metadata": []any{}, "attributeMappings": attrs}
	}
	rule := func(id, name string, priority int, m Object) Object {
		return Object{"id": id, "name": name, "editable": true, "priority": priority, "sourceDirectoryName": SyncSourceDirectory, "targetDirectoryName": SyncTargetDirectory,
			"metadata": []any{}, "objectMappings": []any{m}}
	}
	return Object{
		"id": "scim", "version": "00000000-0000-0000-0000-000000000000",
		"directories": []any{
			Object{"id": "directory-source", "name": SyncSourceDirectory, "readOnly": true, "version": nil, "discoveryDateTime": nil, "discoverabilities": "None", "objects": []any{
				Object{"name": "User", "supportedApis": []any{}, "metadata": []any{}, "attributes": attrDefs("userPrincipalName", "displayName", "jobTitle", "mail", "givenName", "surname", "mailNickname", "department", "accountEnabled", "city", "companyName", "country", "employeeId",
					"officeLocation", "postalCode", "state", "streetAddress", "usageLocation", "userType", "IsSoftDeleted", "objectId")},
				Object{"name": "Group", "supportedApis": []any{}, "metadata": []any{}, "attributes": attrDefs("displayName", "objectId", "members", "mailNickname")},
			}},
			Object{"id": "directory-target", "name": SyncTargetDirectory, "readOnly": false, "version": nil, "discoveryDateTime": nil, "discoverabilities": "None", "objects": []any{
				Object{"name": SCIMUser, "supportedApis": []any{}, "metadata": []any{}, "attributes": attrDefs("userName", "active", "displayName", "title", `emails[type eq "work"].value`, "name.givenName", "name.familyName", "externalId", SCIMEnterprise+":department")},
				Object{"name": SCIMGroup, "supportedApis": []any{}, "metadata": []any{}, "attributes": attrDefs("displayName", "externalId", "members")},
			}},
		},
		"synchronizationRules": []any{
			rule("USER", "Provision Azure Active Directory Users", 1, mapping("Provision Azure Active Directory Users", "User", SCIMUser, userMappings)),
			rule("GROUP", "Provision Azure Active Directory Groups", 2, mapping("Provision Azure Active Directory Groups", "Group", SCIMGroup, groupMappings)),
		},
	}
}

// checkSyncSchema says what is wrong with a schema, or nil. The error texts are guesses.
func checkSyncSchema(s Object) *apiError {
	dirs, ok := s["directories"].([]any)
	if !ok {
		return badRequest("Invalid value specified for property 'directories' of resource 'synchronizationSchema'.")
	}
	names := map[string]bool{}
	for _, d := range dirs {
		dm, ok := d.(map[string]any)
		if !ok || str(dm["name"]) == "" {
			return badRequest("A directory of the schema needs a name.")
		}
		names[str(dm["name"])] = true
	}
	rules, ok := s["synchronizationRules"].([]any)
	if !ok {
		return badRequest("Invalid value specified for property 'synchronizationRules' of resource 'synchronizationSchema'.")
	}
	for _, r := range rules {
		rm, ok := r.(map[string]any)
		if !ok {
			return badRequest("Invalid value specified for property 'synchronizationRules' of resource 'synchronizationSchema'.")
		}
		for _, k := range []string{"sourceDirectoryName", "targetDirectoryName"} {
			if !names[str(rm[k])] {
				return badRequest("The synchronization rule '%s' has the %s '%s', and the schema has no such directory.", str(rm["name"]), k, str(rm[k]))
			}
		}
		maps, _ := rm["objectMappings"].([]any)
		for _, m := range maps {
			mm, ok := m.(map[string]any)
			if !ok || str(mm["sourceObjectName"]) == "" || str(mm["targetObjectName"]) == "" {
				return badRequest("An object mapping of the rule '%s' needs sourceObjectName and targetObjectName.", str(rm["name"]))
			}
			if sc, has := mm["scope"]; has && sc != nil {
				if e := checkScope(sc, str(rm["name"])); e != nil {
					return e
				}
			}
			attrs, _ := mm["attributeMappings"].([]any)
			for _, a := range attrs {
				am, ok := a.(map[string]any)
				if !ok || str(am["targetAttributeName"]) == "" {
					return badRequest("An attribute mapping of the rule '%s' needs targetAttributeName.", str(rm["name"]))
				}
				if _, ok := am["source"].(map[string]any); !ok {
					return badRequest("The attribute mapping '%s' needs a source.", str(am["targetAttributeName"]))
				}
			}
		}
	}
	return nil
}

var isoInterval = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?)?$`)

// ParseInterval reads a time between two runs: an ISO 8601 duration (PT40M, PT5S, P1D), or a duration of Go (5s, 1m30s).
func ParseInterval(s string) (time.Duration, error) {
	if m := isoInterval.FindStringSubmatch(s); m != nil && s != "P" && s != "PT" {
		var d time.Duration
		n := func(t string, unit time.Duration) {
			if t != "" {
				v, _ := strconv.ParseFloat(t, 64)
				d += time.Duration(v * float64(unit))
			}
		}
		n(m[1], 24*time.Hour)
		n(m[2], time.Hour)
		n(m[3], time.Minute)
		n(m[4], time.Second)
		return d, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("not a duration: %q", s)
	}
	return d, nil
}

// checkScope checks the scoping filter of an object mapping (Learn: filter, filterGroup, filterClause, filterOperand): groups of clauses. An object is in scope when
// every clause of at least one group is true.
func checkScope(v any, rule string) *apiError {
	sc, ok := v.(map[string]any)
	if !ok {
		return badRequest("The scope of an object mapping of the rule '%s' must be an object.", rule)
	}
	groups, _ := sc["groups"].([]any)
	for _, g := range groups {
		gm, ok := g.(map[string]any)
		if !ok {
			return badRequest("A filter group in the scope of the rule '%s' must be an object.", rule)
		}
		clauses, _ := gm["clauses"].([]any)
		for _, c := range clauses {
			cm, ok := c.(map[string]any)
			if !ok || str(cm["sourceOperandName"]) == "" || str(cm["operatorName"]) == "" {
				return badRequest("A filter clause in the scope of the rule '%s' needs sourceOperandName and operatorName.", rule)
			}
			if t, has := cm["targetOperand"]; has && t != nil {
				if tm, ok := t.(map[string]any); !ok {
					return badRequest("The targetOperand of a filter clause in the rule '%s' must be an object with values.", rule)
				} else if _, bad := tm["values"].([]any); has && tm["values"] != nil && !bad {
					return badRequest("The values of a filter clause in the rule '%s' must be a list.", rule)
				}
			}
		}
	}
	return nil
}
