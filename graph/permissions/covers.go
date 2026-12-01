package permissions

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Which permission covers which. Microsoft's tables do not say it, and the portal needs it to give the fewest permissions that allow the calls of a client.
// Three sources, from the most to the least sure:
//
//   - page: P covers Q (for one kind of token) when every page of Learn that names Q names P too, and P is named on more pages than Q, and Q is named on at least
//     minEvidence pages. It is derived from operations.json, so it is what Microsoft's tables say, and no more. A permission that is named only on
//     the pages of another one is never taken to be covered by it for lack of evidence: that is why the minimum.
//   - name: ReadWrite covers Read and ReadBasic, and Read covers ReadBasic, for the same resource and scope (Directory.ReadWrite.All covers Directory.Read.All). Only
//     when both permissions are in the tables of that kind.
//   - manual: covers.json. "add" is a relation that the tables do not show, and "veto" takes one away (the tables of Learn list a permission on a page for a reason
//     that is true on that page only: Application.ReadWrite.OwnedBy on the pages of synchronization).
//
// A relation is of one kind of token: GroupMember.Read.All covers GroupMember.ReadBasic.All for a user who signs in, and not for an app.

//go:embed covers.json
var coversJSON []byte

// minEvidence is the fewest pages that name a permission for the pages to say anything about it.
const minEvidence = 3

// Cover says that one permission covers another.
type Cover struct {
	By      string `json:"by"`              // the permission that covers, as Microsoft writes it
	Covered string `json:"covered"`         // the permission that it covers
	Source  string `json:"source"`          // page, name, or manual
	Pages   int    `json:"pages,omitempty"` // page: on how many pages the covered permission is named (all of them name the covering one)
	Note    string `json:"note,omitempty"`
}

type manualCover struct {
	By      string `json:"by"`
	Covered string `json:"covered"`
	Kind    Kind   `json:"kind,omitempty"` // empty: both kinds
	Note    string `json:"note"`
}

type manualCovers struct {
	Add  []manualCover `json:"add"`
	Veto []manualCover `json:"veto"`
}

var (
	coversOnce sync.Once
	coversData map[Kind]map[string][]Cover // the kind, then the covering permission in lower case
)

// CoversOf gives the permissions that `permission` covers directly, for a kind of token.
func CoversOf(kind Kind, permission string) []Cover {
	coversOnce.Do(func() { coversData = deriveCovers() })
	return coversData[kind][strings.ToLower(permission)]
}

// AllCovers gives every relation of a kind, sorted. For the tests and the documents.
func AllCovers(kind Kind) []Cover {
	coversOnce.Do(func() { coversData = deriveCovers() })
	var out []Cover
	for _, list := range coversData[kind] {
		out = append(out, list...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].By != out[j].By {
			return out[i].By < out[j].By
		}
		return out[i].Covered < out[j].Covered
	})
	return out
}

// IncludesIn gives every permission that holding `permission` covers for a kind, in lower case, through the chains: the covers (page, name and manual), and the
// assumptions of implies.json.
func IncludesIn(kind Kind, permission string) []string {
	var out []string
	start := strings.ToLower(permission)
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		var next []string
		for _, c := range CoversOf(kind, cur) {
			next = append(next, c.Covered)
		}
		if a, ok := implied()[cur]; ok {
			next = append(next, a.Includes...)
		}
		for _, p := range next {
			if l := strings.ToLower(p); !seen[l] {
				seen[l] = true
				out = append(out, l)
				queue = append(queue, l)
			}
		}
	}
	return out
}

// WhyCovered says how `by` covers `covered` (directly or through a chain), for the portal: the first relation on the way.
func WhyCovered(kind Kind, by, covered string) (Cover, bool) {
	want := strings.ToLower(covered)
	for _, c := range CoversOf(kind, by) {
		if strings.EqualFold(c.Covered, covered) {
			return c, true
		}
	}
	if a, ok := implied()[strings.ToLower(by)]; ok {
		for _, p := range a.Includes {
			if strings.EqualFold(p, covered) {
				return Cover{By: by, Covered: covered, Source: "assumed", Note: a.Note}, true
			}
		}
	}
	for _, c := range CoversOf(kind, by) { // through a chain: the first step
		if slicesContainsFold(IncludesIn(kind, c.Covered), want) {
			return Cover{By: by, Covered: covered, Source: c.Source, Pages: c.Pages, Note: "through " + c.Covered}, true
		}
	}
	return Cover{}, false
}

func slicesContainsFold(list []string, l string) bool { return slices.Contains(list, l) }

// reversed is true when the names say the opposite: a permission of Read never covers one of ReadWrite for the same resource and scope. The pages list a
// lower permission as a higher alternative for some calls, and then the page rule would say it.
func reversed(by, covered string) bool {
	mb, mc := nameParts.FindStringSubmatch(by), nameParts.FindStringSubmatch(covered)
	return mb != nil && mc != nil && mb[1] == mc[1] && mb[3] == mc[3] && nameRank[mb[2]] < nameRank[mc[2]]
}

var nameRank = map[string]int{"ReadBasic": 0, "Read": 1, "ReadWrite": 2}

var nameParts = regexp.MustCompile(`^(.+)\.(ReadWrite|ReadBasic|Read)\.([A-Za-z]+)$`)

func deriveCovers() map[Kind]map[string][]Cover {
	out := map[Kind]map[string][]Cover{Delegated: {}, Application: {}}
	var manual manualCovers
	if err := json.Unmarshal(coversJSON, &manual); err != nil {
		panic("permissions/covers.json: " + err.Error())
	}
	ops, err := LoadOperations()
	if err != nil {
		return out // the data is built in and tested
	}
	for _, kind := range []Kind{Delegated, Application} {
		pages := map[string]map[string]bool{} // the permission in lower case, then the pages that name it
		spelled := map[string]string{}
		note := func(page string, n Need) {
			for _, alt := range append(append([]string{}, n.Least...), n.Higher...) {
				for _, p := range Alternatives(alt) {
					l := strings.ToLower(p)
					if pages[l] == nil {
						pages[l] = map[string]bool{}
						spelled[l] = p
					}
					pages[l][page] = true
				}
			}
		}
		for name, p := range ops.Pages {
			if !p.Table {
				continue
			}
			pick := func(d, a Need) Need {
				if kind == Delegated {
					return d
				}
				return a
			}
			note(name, pick(p.Delegated, p.Application))
			// A page with a table by type of object (Variants) says nothing here: its rows are alternatives for different objects, and the lists
			// of one row are not the lists of another. Counting them made the relations of the Teams pages wrong (Chat.Read.All "covering" Chat.ReadWrite.All).
		}
		have := map[string]map[string]bool{} // by -> covered -> done
		add := func(by, covered, source string, n int, text string) {
			b, c := strings.ToLower(by), strings.ToLower(covered)
			if b == c {
				return
			}
			if have[b] == nil {
				have[b] = map[string]bool{}
			}
			if have[b][c] {
				return
			}
			have[b][c] = true
			out[kind][b] = append(out[kind][b], Cover{By: by, Covered: covered, Source: source, Pages: n, Note: text})
		}
		vetoed := func(by, covered string) bool {
			for _, v := range manual.Veto {
				if (v.Kind == "" || v.Kind == kind) && strings.EqualFold(v.By, by) && strings.EqualFold(v.Covered, covered) {
					return true
				}
			}
			return false
		}
		// page
		for q, pq := range pages {
			if len(pq) < minEvidence {
				continue
			}
			for p, pp := range pages {
				if p == q || len(pp) <= len(pq) || strings.Contains(p, "ownedby") {
					continue
				}
				all := true
				for page := range pq {
					if !pp[page] {
						all = false
						break
					}
				}
				if all && !vetoed(spelled[p], spelled[q]) && !reversed(spelled[p], spelled[q]) {
					add(spelled[p], spelled[q], "page", len(pq), "")
				}
			}
		}
		// name
		for p := range pages {
			mp := nameParts.FindStringSubmatch(spelled[p])
			if mp == nil {
				continue
			}
			for q := range pages {
				mq := nameParts.FindStringSubmatch(spelled[q])
				if mq == nil || p == q || mp[1] != mq[1] || mp[3] != mq[3] || nameRank[mp[2]] <= nameRank[mq[2]] {
					continue
				}
				if !vetoed(spelled[p], spelled[q]) {
					add(spelled[p], spelled[q], "name", 0, "")
				}
			}
		}
		// manual
		for _, m := range manual.Add {
			if m.Kind == "" || m.Kind == kind {
				add(m.By, m.Covered, "manual", 0, m.Note)
			}
		}
		for _, list := range out[kind] {
			sort.Slice(list, func(i, j int) bool { return list[i].Covered < list[j].Covered })
		}
	}
	return out
}
