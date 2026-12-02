package repo

// What a call can set on each kind of object, for the model explorer of the API reference (docs/api-reference-site.md).
// The names are the schemas of the spec (user, group, servicePrincipal, application). Each is what the checks of the write
// calls take, so a test that sends the same properties finds a difference.

// Settable gives the properties that a call can set on a kind of object, with the type of the value:
// string, boolean, object, or list. A kind with no write calls gives nil.
func Settable(schema string) map[string]string {
	var in map[string]propKind
	switch schema {
	case "user":
		in = userProps
	case "group":
		in = groupProps
	case "servicePrincipal":
		in = ServicePrincipalProps
	case "application":
		in = ApplicationProps
	default:
		return nil
	}
	out := make(map[string]string, len(in))
	for k, kind := range in {
		out[k] = [...]string{"string", "boolean", "object", "list", "number"}[kind]
	}
	return out
}

// RequiredOnCreate gives the properties that a create call needs, in the order that the call checks them.
func RequiredOnCreate(schema string) []string {
	switch schema {
	case "user":
		return []string{"accountEnabled", "displayName", "mailNickname", "passwordProfile", "userPrincipalName"}
	case "group":
		return []string{"displayName", "mailEnabled", "mailNickname", "securityEnabled"}
	case "servicePrincipal":
		return []string{"appId"}
	case "application":
		return []string{"displayName"}
	}
	return nil
}

// OnlyOnCreate gives the properties that a create call takes and a change call refuses.
func OnlyOnCreate(schema string) []string {
	if schema == "group" {
		return groupFixed
	}
	return nil
}

// NotKept are the properties that a call can send and dolly does not keep: it has no passwords.
func NotKept(schema string) []string {
	if schema == "user" {
		return []string{"passwordProfile"}
	}
	return nil
}
