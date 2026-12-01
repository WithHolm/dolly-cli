package api

import "net/http"

// DomainsBackend is what the domains need from the data: the domains of the tenant, verified or not.
type DomainsBackend interface {
	ListDomains() []Object
	GetDomain(id string) (Object, bool)
	// CreateDomain adds a domain that is not verified yet. The body has the id, and nothing else.
	CreateDomain(props Object, a Actor) (Object, *Error)
	// VerifyDomain proves the ownership of the domain and gives the domain.
	VerifyDomain(id string, a Actor) (Object, *Error)
	UpdateDomain(id string, props Object, a Actor) *Error
	DeleteDomain(id string, a Actor) *Error
	VerificationDNSRecords(id string) ([]Object, *Error)
}

// Domains is the resource for /domains. It is checked against the real Graph with GET (the sample tenant): the properties, the 404, $select and $top, and that it
// refuses $filter, $orderby, $skip, and /$count, and leaves $count=true out of the answer, as /organization does. The writes are from the pages of Learn.
func Domains(b DomainsBackend) Resource { return domains{b} }

type domains struct{ b DomainsBackend }

// domainQuery refuses what Graph refuses on /domains (checked with the real Graph). It takes $count=true out of the call, because Graph leaves it out of the answer.
func domainQuery(req *http.Request) *Error {
	q := req.URL.Query()
	switch {
	case q.Has("$filter"):
		return Unsupported("Filtered searches against this resource are not supported.")
	case q.Has("$orderby"):
		return Unsupported("Sorting is not suported for Domain queries.") // the real Graph has this typo
	case q.Has("$skip"):
		return BadRequest("'$skip' is not supported by the service.")
	}
	if q.Has("$count") {
		q.Del("$count")
		req.URL.RawQuery = q.Encode()
	}
	return nil
}

func (d domains) Register(r *Router) {
	env := r.Env()
	s := r.Scope("/domains", "Domains")

	s.Handle("GET", "", "List the domains of the tenant, verified or not. Graph does not take $filter, $orderby, or $skip here, and it leaves $count out.", []string{"$select", "$top"},
		func(w http.ResponseWriter, req *http.Request) {
			if e := domainQuery(req); e != nil {
				WriteError(w, e)
				return
			}
			ServeList(w, req, env, d.b.ListDomains(), ListOptions{Context: "domains", Resource: "domain"})
		})
	s.Handle("POST", "", "Add a domain to the tenant. The body has the id, the name of the domain, and nothing else. The domain is not verified: use verify. Gives 201 with the domain.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			props, e := ReadJSON(req)
			if e == nil {
				var o Object
				if o, e = d.b.CreateDomain(props, env.Actor(req)); e == nil {
					out := Object{"@odata.context": contextURL("domains", nil, true)}
					for k, v := range o {
						out[k] = v
					}
					WriteJSON(w, http.StatusCreated, out)
					return
				}
			}
			WriteError(w, e)
		})
	s.Handle("GET", "/$count", "Graph does not count the domains. It gives the error Request_UnsupportedQuery.", nil,
		func(w http.ResponseWriter, _ *http.Request) {
			WriteError(w, Unsupported("Raw count (/$count) is not supported because it is used with the unsupported entity 'Domain'. Refer to https://aka.ms/graph-docs/advanced-queries for more information"))
		})
	s.Handle("GET", "/{id}", "Get a domain, by its name.", []string{"$select"},
		func(w http.ResponseWriter, req *http.Request) {
			item, ok := d.b.GetDomain(req.PathValue("id"))
			if !ok {
				WriteError(w, NotFound("domain", req.PathValue("id")))
				return
			}
			WriteJSON(w, http.StatusOK, one("domains", item, req, nil, nil, "domain"))
		})
	s.Handle("PATCH", "/{id}", "Change a domain: isDefault (true makes it the default domain) and supportedServices. Gives 204.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			props, e := ReadJSON(req)
			if e == nil {
				e = d.b.UpdateDomain(req.PathValue("id"), props, env.Actor(req))
			}
			respond(w, e)
		})
	s.Handle("DELETE", "/{id}", "Delete a domain. The initial domain, the default domain, and a domain that a user has in the user principal name cannot be deleted. Gives 204.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			respond(w, d.b.DeleteDomain(req.PathValue("id"), env.Actor(req)))
		})
	s.Handle("POST", "/{id}/verify", "Verify the ownership of the domain. dollycli has no DNS to ask, so it always succeeds. The optional body forceTakeover is accepted and does nothing. Gives 200 with the domain, and availabilityStatus is AvailableImmediately.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			o, e := d.b.VerifyDomain(req.PathValue("id"), env.Actor(req))
			if e != nil {
				WriteError(w, e)
				return
			}
			out := Object{"@odata.context": contextURL("domains", nil, true)}
			for k, v := range o {
				out[k] = v
			}
			WriteJSON(w, http.StatusOK, out)
		})
	s.Handle("GET", "/{id}/verificationDnsRecords", "The DNS records that prove the ownership of the domain: a TXT record.", nil,
		func(w http.ResponseWriter, req *http.Request) {
			recs, e := d.b.VerificationDNSRecords(req.PathValue("id"))
			if e == nil && req.URL.Query().Has("$orderby") {
				e = Unsupported("Sorting is not suported for Domain queries.") // checked with the real Graph, with its typo
			}
			if e != nil {
				WriteError(w, e)
				return
			}
			ServeList(w, req, env, recs, ListOptions{Context: "domains('" + req.PathValue("id") + "')/verificationDnsRecords", NoConsistency: true})
		})
}
