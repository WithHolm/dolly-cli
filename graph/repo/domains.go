package repo

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The domains of the tenant: /domains. A domain is verified or not. The verified ones are the list verifiedDomains of the organization (organization.go), and that list is
// what a client reads in /organization. A domain that is added and not verified yet is in PendingDomains. Both have one object in /domains.
//
// What is checked against the real Graph (the sample tenant, GET): the properties of a domain, the 404, $select and $top, and that $filter, $orderby and /$count are refused.
// What is from the pages of Learn (domain-post-domains, domain-verify, domain-update, domain-delete): the calls, the body, the status codes. The rest is a guess, and says so.

const (
	evDomainCreate = "domain.create"
	evDomainVerify = "domain.verify"
	evDomainUpdate = "domain.update"
	evDomainDelete = "domain.delete"
)

// DomainUpdatable are the properties that PATCH /domains/{id} can change here. (Learn says that the values of supportedServices that the API can add or remove are
// Email, OfficeCommunicationsOnline and Yammer.)
var DomainUpdatable = []string{"isDefault", "supportedServices"}

var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

func (w *World) verifiedDomainList() []any {
	l, _ := w.Organization["verifiedDomains"].([]any)
	return l
}

// findVerified gives the entry of a verified domain in the organization.
func (w *World) findVerified(name string) Object {
	for _, d := range w.verifiedDomainList() {
		if m, ok := d.(Object); ok && strings.EqualFold(str(m["name"]), name) {
			return m
		}
	}
	return nil
}

func (w *World) isPending(name string) bool {
	return slices.ContainsFunc(w.PendingDomains, func(p string) bool { return strings.EqualFold(p, name) })
}

// domainView makes the object of /domains for a domain, as Graph gives it. availability is the value of availabilityStatus (nil, except for verify).
func (w *World) domainView(name string) (Object, bool) {
	if v := w.findVerified(name); v != nil {
		services := []any{}
		for _, s := range strings.Split(str(v["capabilities"]), ",") {
			if s = strings.TrimSpace(s); s != "" {
				services = append(services, s)
			}
		}
		root := true
		for _, d := range w.verifiedDomainList() {
			if m, ok := d.(Object); ok && !strings.EqualFold(str(m["name"]), name) && strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(str(m["name"]))) {
				root = false // a subdomain of another domain of the tenant
			}
		}
		return Object{
			"authenticationType": str(v["type"]), "availabilityStatus": nil, "id": str(v["name"]), "isAdminManaged": true,
			"isDefault": v["isDefault"] == true, "isInitial": v["isInitial"] == true, "isRoot": root, "isVerified": true,
			"supportedServices": services, "passwordValidityPeriodInDays": 2147483647, "passwordNotificationWindowInDays": 14, "state": nil,
		}, true
	}
	if i := slices.IndexFunc(w.PendingDomains, func(p string) bool { return strings.EqualFold(p, name) }); i >= 0 {
		return Object{
			"authenticationType": "Managed", "availabilityStatus": nil, "id": w.PendingDomains[i], "isAdminManaged": true,
			"isDefault": false, "isInitial": false, "isRoot": false, "isVerified": false,
			"supportedServices": []any{}, "passwordValidityPeriodInDays": 2147483647, "passwordNotificationWindowInDays": 14, "state": nil,
		}, true
	}
	return nil, false
}

// ListDomains gives the domains of the tenant: the verified ones in the order of the organization, then the ones to verify.
func (w *World) ListDomains() []Object {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []Object
	for _, d := range w.verifiedDomainList() {
		if m, ok := d.(Object); ok {
			if o, ok := w.domainView(str(m["name"])); ok {
				out = append(out, o)
			}
		}
	}
	for _, p := range w.PendingDomains {
		if o, ok := w.domainView(p); ok {
			out = append(out, o)
		}
	}
	return out
}

// GetDomain finds a domain by its name.
func (w *World) GetDomain(id string) (Object, bool) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.domainView(id)
}

// CreateDomain adds a domain to the tenant, not verified yet. The ID is the only property that can be set, and it is required.
func (w *World) CreateDomain(props map[string]any, a Actor) (Object, *apiError) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for k := range props {
		if k != "id" {
			// A guess: Learn says that the id is the only property that can be given. The text of the error was not checked.
			return nil, badRequest("The property '%s' of a domain cannot be set when it is created. Only id can.", k)
		}
	}
	raw, present := props["id"]
	name, isText := raw.(string)
	if !present || raw == nil || (isText && name == "") {
		return nil, badRequest("A value is required for property 'id' of resource 'Domain'.") // a guess
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if !isText || !domainName.MatchString(name) || len(name) > 253 {
		return nil, badRequest("Invalid value specified for property 'id' of resource 'Domain'.") // a guess
	}
	if _, exists := w.domainView(name); exists {
		return nil, badRequest("Another object with the same value for property id already exists.") // a guess
	}
	w.PendingDomains = append(w.PendingDomains, name)
	w.record(Event{Type: evDomainCreate, Actor: a, Domain: name})
	o, _ := w.domainView(name)
	return o, nil
}

// verify makes a pending domain a verified one. The domain has no services yet: the client sets them with PATCH.
func (w *World) verify(name string) {
	i := slices.IndexFunc(w.PendingDomains, func(p string) bool { return strings.EqualFold(p, name) })
	if i < 0 {
		return
	}
	name = w.PendingDomains[i]
	w.PendingDomains = slices.Delete(w.PendingDomains, i, i+1)
	if len(w.PendingDomains) == 0 {
		w.PendingDomains = nil
	}
	list := w.verifiedDomainList()
	w.Organization["verifiedDomains"] = append(list, Object{"name": name, "type": "Managed", "isDefault": false, "isInitial": false, "capabilities": ""})
}

// VerifyDomain says that the ownership of the domain is proven. There is no DNS to ask, so it always is. The answer has availabilityStatus, which Graph gives
// only for this call (AvailableImmediately, or EmailVerifiedDomainTakeoverScheduled).
func (w *World) VerifyDomain(id string, a Actor) (Object, *apiError) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.domainView(id); !ok {
		return nil, notFound("domain", id)
	}
	if w.isPending(id) {
		w.verify(id)
		w.record(Event{Type: evDomainVerify, Actor: a, Domain: strings.ToLower(id)})
	}
	o, _ := w.domainView(id)
	o["availabilityStatus"] = "AvailableImmediately"
	return o, nil
}

// UpdateDomain changes a domain: isDefault (to true: the default domain moves to this one), and supportedServices.
func (w *World) UpdateDomain(id string, props map[string]any, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	cur, ok := w.domainView(id)
	if !ok {
		return notFound("domain", id)
	}
	set := map[string]any{}
	for name, v := range props {
		if !slices.Contains(DomainUpdatable, name) {
			return badRequest("The property '%s' of a domain cannot be updated here. These can: %s.", name, strings.Join(DomainUpdatable, ", ")) // a guess
		}
		switch name {
		case "isDefault":
			b, isBool := v.(bool)
			switch {
			case !isBool:
				return badRequest("The property 'isDefault' must be true or false.")
			case b && cur["isVerified"] != true:
				return badRequest("Only a verified domain can be the default domain.") // a guess
			case !b && cur["isDefault"] == true:
				return badRequest("The default domain cannot stop being the default. Make another domain the default one.") // a guess
			}
			set[name] = b
		case "supportedServices":
			list, isList := v.([]any)
			if !isList {
				return badRequest("The property 'supportedServices' must be a list of texts.")
			}
			for _, s := range list {
				if t, isText := s.(string); !isText || t == "" {
					return badRequest("The property 'supportedServices' must be a list of texts.")
				}
			}
			set[name] = list
		}
	}
	if len(set) == 0 {
		return nil
	}
	w.applyDomainSet(cur["id"].(string), set)
	w.record(Event{Type: evDomainUpdate, Actor: a, Domain: str(cur["id"]), Set: set})
	return nil
}

// applyDomainSet sets isDefault and supportedServices on a verified domain. A pending domain has neither to change.
func (w *World) applyDomainSet(name string, set map[string]any) {
	v := w.findVerified(name)
	if v == nil {
		return
	}
	if b, ok := set["isDefault"].(bool); ok && b {
		for _, d := range w.verifiedDomainList() {
			if m, ok := d.(Object); ok {
				m["isDefault"] = false
			}
		}
		v["isDefault"] = true
	}
	if list, ok := set["supportedServices"].([]any); ok {
		parts := make([]string, 0, len(list))
		for _, s := range list {
			parts = append(parts, str(s))
		}
		v["capabilities"] = strings.Join(parts, ", ")
	}
}

// DeleteDomain removes a domain. The initial domain and the default domain cannot be removed, and neither can a domain that users have in their names.
func (w *World) DeleteDomain(id string, a Actor) *apiError {
	w.mu.Lock()
	defer w.mu.Unlock()
	cur, ok := w.domainView(id)
	if !ok {
		return notFound("domain", id)
	}
	name := str(cur["id"])
	switch {
	case cur["isInitial"] == true:
		return badRequest("The initial domain cannot be deleted.") // a guess
	case cur["isDefault"] == true:
		return badRequest("The default domain cannot be deleted. Make another domain the default one first.") // a guess
	}
	for _, u := range w.Users {
		if strings.HasSuffix(strings.ToLower(str(u["userPrincipalName"])), "@"+strings.ToLower(name)) {
			return badRequest("The domain '%s' is used by %s, so it cannot be deleted.", name, str(u["userPrincipalName"])) // a guess
		}
	}
	w.removeDomain(name)
	w.record(Event{Type: evDomainDelete, Actor: a, Domain: name})
	return nil
}

func (w *World) removeDomain(name string) {
	w.PendingDomains = slices.DeleteFunc(w.PendingDomains, func(p string) bool { return strings.EqualFold(p, name) })
	if len(w.PendingDomains) == 0 {
		w.PendingDomains = nil
	}
	list := w.verifiedDomainList()
	w.Organization["verifiedDomains"] = slices.DeleteFunc(slices.Clone(list), func(d any) bool {
		m, ok := d.(Object)
		return ok && strings.EqualFold(str(m["name"]), name)
	})
}

// VerificationDNSRecords gives the records that the owner adds to the DNS of the domain before it is verified: one TXT record, as Microsoft 365 asks for.
// The same for a verified domain (Graph gives them after the verification too). The values are made from the name, so they do not change.
func (w *World) VerificationDNSRecords(id string) ([]Object, *apiError) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	cur, ok := w.domainView(id)
	if !ok {
		return nil, notFound("domain", id)
	}
	name := str(cur["id"])
	return []Object{{
		"@odata.type": "#microsoft.graph.domainDnsTxtRecord",
		"id":          "00000000-0000-0000-0000-" + fmt.Sprintf("%012x", fnv32(name)),
		"isOptional":  false, "label": name, "recordType": "Txt", "supportedService": "Email", "ttl": 3600,
		"text": "MS=ms" + fmt.Sprintf("%08d", fnv32(name)%100000000),
	}}, nil
}

func fnv32(s string) uint32 {
	h := uint32(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ uint32(s[i])) * 16777619
	}
	return h
}

// ---- the history of domains ----

func domainEventText(e Event) (string, bool) {
	switch e.Type {
	case evDomainCreate:
		return fmt.Sprintf("Added the domain %s", e.Domain), true
	case evDomainVerify:
		return fmt.Sprintf("Verified the domain %s", e.Domain), true
	case evDomainUpdate:
		return fmt.Sprintf("Changed the domain %s: %s", e.Domain, setText(e.Set)), true
	case evDomainDelete:
		return fmt.Sprintf("Deleted the domain %s", e.Domain), true
	}
	return "", false
}

func (w *World) applyDomainEvent(e Event) bool {
	switch e.Type {
	case evDomainCreate:
		if _, exists := w.domainView(e.Domain); !exists {
			w.PendingDomains = append(w.PendingDomains, e.Domain)
		}
	case evDomainVerify:
		w.verify(e.Domain)
	case evDomainUpdate:
		w.applyDomainSet(e.Domain, deepCopy(e.Set))
	case evDomainDelete:
		w.removeDomain(e.Domain)
	default:
		return false
	}
	return true
}
