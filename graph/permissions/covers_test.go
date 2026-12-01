package permissions_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/withholm/dolly-cli/graph/permissions"
)

func coverOf(kind permissions.Kind, by, covered string) (permissions.Cover, bool) {
	for _, c := range permissions.CoversOf(kind, by) {
		if strings.EqualFold(c.Covered, covered) {
			return c, true
		}
	}
	return permissions.Cover{}, false
}

// Directory.Read.All covers what the pages of Learn name it with, for both kinds.
func TestCovers_DirectoryReadCoversTheReadsOfThePages(t *testing.T) {
	for _, kind := range []permissions.Kind{permissions.Delegated, permissions.Application} {
		for _, q := range []string{"Application.Read.All", "GroupMember.Read.All", "GroupMember.ReadBasic.All"} {
			if c, ok := coverOf(kind, "Directory.Read.All", q); !ok || c.Source != "page" || c.Pages < 3 {
				t.Errorf("%s: Directory.Read.All -> %s: %+v %v", kind, q, c, ok)
			}
		}
	}
}

// A relation is dropped when a page names the covered permission and not the one that covers: the pages of the branding name the delegated User.Read.All without
// Directory.Read.All, so the pages no longer say it for a user who signs in. They still say it for an app.
func TestCovers_APageThatNamesOnlyTheCoveredOneTakesTheRelationAway(t *testing.T) {
	if _, ok := coverOf(permissions.Delegated, "Directory.Read.All", "User.Read.All"); ok {
		t.Error("delegated: the pages of the branding name User.Read.All without Directory.Read.All")
	}
	if c, ok := coverOf(permissions.Application, "Directory.Read.All", "User.Read.All"); !ok || c.Source != "page" {
		t.Errorf("application: %+v %v", c, ok)
	}
}

// The name rule gives what the pages do not: ReadWrite covers Read. A page relation never says the opposite.
func TestCovers_TheNameRuleAndTheDirection(t *testing.T) {
	if c, ok := coverOf(permissions.Application, "Directory.ReadWrite.All", "Directory.Read.All"); !ok || c.Source != "name" {
		t.Errorf("Directory.ReadWrite.All -> Directory.Read.All: %+v %v", c, ok)
	}
	for _, kind := range []permissions.Kind{permissions.Delegated, permissions.Application} {
		for _, c := range permissions.AllCovers(kind) {
			if c.Source == "page" && strings.Contains(strings.ToLower(c.By), "ownedby") {
				t.Errorf("%s: OwnedBy is for the own objects of an app and covers nothing: %+v", kind, c)
			}
			if c.By == "Directory.Read.All" && c.Covered == "Directory.ReadWrite.All" {
				t.Errorf("read covers write: %+v", c)
			}
		}
	}
}

// A relation is of one kind of token: the pages say it for a user who signs in, and not for an app.
func TestCovers_AreOfOneKind(t *testing.T) {
	if _, ok := coverOf(permissions.Delegated, "GroupMember.Read.All", "Group.ReadBasic.All"); !ok {
		t.Error("delegated: GroupMember.Read.All -> Group.ReadBasic.All is on the pages")
	}
	if _, ok := coverOf(permissions.Application, "GroupMember.Read.All", "Group.ReadBasic.All"); ok {
		t.Error("application: the pages do not say it")
	}
}

// covers.json: "add" is a relation that is marked manual, and "veto" takes one of the pages away.
func TestCovers_ManualAddAndVeto(t *testing.T) {
	if c, ok := coverOf(permissions.Delegated, "Group-NestingSupport.ReadWrite.All", "Group.Read.All"); !ok || c.Source != "manual" || c.Note == "" {
		t.Errorf("an added relation says that it is manual and why: %+v %v", c, ok)
	}
	if _, ok := coverOf(permissions.Delegated, "Files.ReadWrite", "Files.Read.All"); ok {
		t.Error("the veto holds")
	}
	if _, ok := coverOf(permissions.Application, "Files.ReadWrite.All", "Files.Read.All"); !ok {
		t.Error("the veto is of the delegated kind only")
	}
}

// The chains go through the covers and implies.json, in lower case, and a permission does not include itself.
func TestCovers_IncludesIn(t *testing.T) {
	got := permissions.IncludesIn(permissions.Application, "Directory.ReadWrite.All")
	for _, want := range []string{"directory.read.all", "user.read.all", "groupmember.readbasic.all"} {
		if !slices.Contains(got, want) {
			t.Errorf("Directory.ReadWrite.All includes %s: %v", want, got)
		}
	}
	if slices.Contains(got, "directory.readwrite.all") {
		t.Errorf("it includes itself: %v", got)
	}
	if !slices.Contains(permissions.IncludesIn(permissions.Application, "User.ReadUpdate.All"), "user.read.all") {
		t.Error("implies.json still counts")
	}
	if c, ok := permissions.WhyCovered(permissions.Application, "Directory.ReadWrite.All", "GroupMember.ReadBasic.All"); !ok || c.Source == "" {
		t.Errorf("through a chain: %+v %v", c, ok)
	}
}
