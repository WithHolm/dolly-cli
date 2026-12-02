package graph

import (
	"cmp"
	"embed"
	"io/fs"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/withholm/dolly-cli/graph/api"
	"github.com/withholm/dolly-cli/shared/docs"
)

// The text of the API page of the portal is in markdown files (docs/*.md, see docs/README.md). They are
// embedded in the program. The code adds what it knows: the summary of a call, the forms of $filter,
// the query options. A test checks that the files fit the routes.

//go:embed docs/*.md
var embeddedDocs embed.FS

// docSource keeps the pages. A folder that a person gave is read again at each request.
type docSource struct {
	mu    sync.Mutex
	fsys  fs.FS
	dir   string
	live  bool
	pages []docs.Page
}

func (d *docSource) init(custom fs.FS) {
	if custom != nil {
		d.fsys, d.dir, d.live = custom, ".", true
	} else {
		d.fsys, d.dir = embeddedDocs, "docs"
	}
	d.reload()
}

// reload reads the files. When they cannot be read, the last good pages stay, and the error is logged.
func (d *docSource) reload() {
	pages, err := docs.Load(d.fsys, d.dir)
	if err != nil {
		slog.Error("Dolly cannot read the documentation files. It keeps what it had.", "error", err)
		return
	}
	d.pages = pages
}

// DocPages gives the pages of the reference, in order.
func (s *Server) DocPages() []docs.Page {
	s.docs.mu.Lock()
	defer s.docs.mu.Unlock()
	if s.docs.live {
		s.docs.reload()
	}
	return s.docs.pages
}

// APIDocs gives what the API reference of the portal shows (GET /_dolly/api). Its examples use values from
// the data of this server, so each one finds something.
func (s *Server) APIDocs() map[string]any { return s.APIDocsWith(s.exampleValues()) }

// APIDocsWith gives the same, with these values in the examples. cmd/apidocs uses GraphExampleValues for
// the static reference site (see docs/api-reference-site.md).
func (s *Server) APIDocsWith(values ExampleValues) map[string]any {
	endpoints, unsupported := s.API()
	fillExamples(endpoints, values)
	if unsupported == nil {
		unsupported = []UnsupportedCall{}
	}
	models := buildModels(endpoints)
	return map[string]any{
		"endpoints": endpoints, "unsupported": unsupported, "options": QueryOptions,
		// the pages of the reference, from the markdown files
		"pages": fillPages(s.DocPages(), values),
		// what $filter and $search do: the forms that dolly answers, and what Graph says about the properties
		"filterForms": api.FilterFormsWith(values), "searchForm": api.SearchDocWith(values), "filterProperties": filterProperties(endpoints),
		// for a directory object, what each operator needs on each property, and what sorts: Microsoft's tables
		"filterRules": filterRules(endpoints),
		// the kinds of object, with the properties and the links (the model explorer)
		"models": models,
		// the types that their properties are made of: passwordProfile, assignedLicense, and the lists of values
		"types": buildTypes(models),
	}
}

// exampleValues takes the values of the examples from the users of this server: the two departments with the
// most people, the two most common titles in the first one, how a name starts, the domain of the mail, and a
// date that some users were made after. A value that the data does not have stays as in GraphExampleValues.
func (s *Server) exampleValues() ExampleValues {
	v := maps.Clone(GraphExampleValues)
	users := s.world.ListUsers()
	if len(users) == 0 {
		return v
	}
	str := func(u Object, k string) string { x, _ := u[k].(string); return x }
	top := func(key string, keep func(Object) bool) []string {
		n := map[string]int{}
		for _, u := range users {
			if x := str(u, key); x != "" && keep(u) {
				n[x]++
			}
		}
		keys := slices.Collect(maps.Keys(n))
		slices.SortFunc(keys, func(a, b string) int { return cmp.Or(n[b]-n[a], strings.Compare(a, b)) })
		return keys
	}
	all := func(Object) bool { return true }
	if d := top("department", all); len(d) >= 2 {
		v["department"], v["department2"] = d[0], d[1]
		if t := top("jobTitle", func(u Object) bool { return str(u, "department") == d[0] }); len(t) >= 2 {
			v["jobTitle"], v["jobTitle2"] = t[0], t[1]
		}
	}
	if name, _, _ := strings.Cut(str(users[0], "displayName"), " "); name != "" {
		v["name"] = name
	}
	if _, domain, ok := strings.Cut(str(users[0], "mail"), "@"); ok {
		v["domain"] = domain
	}
	dates := make([]string, 0, len(users))
	for _, u := range users {
		if d := str(u, "createdDateTime"); d != "" {
			dates = append(dates, d)
		}
	}
	if len(dates) > 0 {
		slices.Sort(dates)
		v["date"] = dates[len(dates)/2] // half of the users were made at this time or after
	}

	// the objects of the examples of calls: a group that takes members by hand (not by a rule), a member of it,
	// and a user that is not in it, so that "put a user in a group" works as written
	for _, g := range s.world.ListGroups() {
		if rule, _ := g["membershipRule"].(string); rule != "" {
			continue
		}
		id := str(g, "id")
		members, _ := s.world.Members(id, false)
		in := map[string]bool{}
		for _, m := range members {
			in[str(m, "id")] = true
		}
		for _, u := range users {
			if !in[str(u, "id")] {
				v["group-id"], v["user-id"] = id, str(u, "id")
				break
			}
		}
		if len(members) > 0 {
			v["member-id"] = str(members[0], "id")
		}
		break
	}
	return v
}

// fillPages gives the pages with the placeholders of their text filled ({domain} in the advanced query of the
// query options). The pages are shared, so each one is a copy. {base} and {token} stay: the page fills them.
func fillPages(pages []docs.Page, v ExampleValues) []docs.Page {
	out := slices.Clone(pages)
	for i := range out {
		for k, x := range v {
			out[i].Description = strings.ReplaceAll(out[i].Description, "{"+k+"}", x)
		}
	}
	return out
}

// fillExamples gives the endpoints with the placeholders of their examples filled. The notes of a call are
// shared by every answer, so a filled example is a copy. {base} stays: the page knows its own address.
func fillExamples(eps []EndpointInfo, v ExampleValues) {
	fill := func(s string) string {
		for k, x := range v {
			s = strings.ReplaceAll(s, "{"+k+"}", x)
		}
		return s
	}
	for i := range eps {
		n := eps[i].Notes
		if n == nil || n.Example == nil {
			continue
		}
		copied, x := *n, *n.Example
		x.Path, x.Body, x.Response = fill(x.Path), fill(x.Body), fill(x.Response)
		x.Headers = slices.Clone(x.Headers)
		for j := range x.Headers {
			x.Headers[j].Value = fill(x.Headers[j].Value)
		}
		copied.Example = &x
		eps[i].Notes = &copied
	}
}

// attachDocs adds to each operation the page that it is on, the section that it is in when its page
// only covers it, and its text.
func attachDocs(eps []EndpointInfo, pages []docs.Page) {
	type home struct {
		page    *docs.Page
		section string
	}
	byPart := map[string]home{}
	notes := map[string]*docs.Op{}
	for i := range pages {
		p := &pages[i]
		byPart[p.Resource] = home{page: p}
		for _, c := range p.Covers {
			byPart[c.Segment] = home{page: p, section: c.Section}
		}
		for j := range p.Ops {
			notes[p.Ops[j].Key] = &p.Ops[j]
		}
	}
	for i := range eps {
		e := &eps[i]
		part, _, _ := strings.Cut(strings.TrimPrefix(e.Path, BasePath+"/"), "/")
		if h, ok := byPart[part]; ok {
			e.Resource, e.Section = h.page.Resource, h.section
		} else {
			e.Resource = part // no page: the portal still shows it
		}
		e.Notes = notes[e.Method+" "+e.Path]
	}
}
