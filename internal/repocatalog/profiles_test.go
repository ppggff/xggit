package repocatalog

import (
	"reflect"
	"testing"
)

func TestNamedProfileReferencesAndAtomicInvalidChanges(t *testing.T) {
	c := New()
	if err := c.ImportLegacy(legacyFixture()); err != nil {
		t.Fatal(err)
	}
	c.Managed = true
	conn := ConnectionProfile{ID: NewProfileID("connection"), Name: "Shared", Host: "host"}
	if err := c.PutConnection(conn); err != nil {
		t.Fatal(err)
	}
	ref, _, source, _ := c.Lookup("ssh://host/repo")
	entry := c.Entries[ref.EntryID]
	source.SSH.ConnectionID = conn.ID
	entry.Sources[source.ID] = source
	c.Entries[entry.ID] = entry
	before := c.Clone()
	changed := conn
	changed.Host = "other"
	if c.PutConnection(changed) == nil || !reflect.DeepEqual(before, c) {
		t.Fatal("referenced endpoint rebound")
	}
	changed = conn
	changed.Name = "Renamed"
	if err := c.PutConnection(changed); err != nil {
		t.Fatal(err)
	}
	if c.RemoveConnection(conn.ID) == nil {
		t.Fatal("referenced connection deleted")
	}
	p := ExecutionProfile{ID: NewProfileID("execution"), Name: "Git", Backend: LocalGit, Adapter: "local", Git: "/bin/git"}
	if err := c.PutExecution(p); err != nil {
		t.Fatal(err)
	}
	before = c.Clone()
	bad := p
	bad.Git = "sh -c bad"
	if c.PutExecution(bad) == nil || !reflect.DeepEqual(before, c) {
		t.Fatal("invalid program mutated state")
	}
	if err := c.RemoveExecution(p.ID); err != nil {
		t.Fatal(err)
	}
	if c.RemoveExecution(LocalDefaultExecution) == nil {
		t.Fatal("app default removed")
	}
}
func TestSourceRebindRetainsIdentityAndRejectsOtherEntries(t *testing.T) {
	c := New()
	c.ImportLegacy(legacyFixture())
	base, _, old, _ := c.Lookup("/repo")
	candidate := Source{Kind: LocalGit, Local: &LocalLocation{Path: "/replacement"}, ExecutionID: LocalDefaultExecution, CanonicalIdentity: "/replacement/.git", TargetObserved: true, WorktreeLocations: []string{"/replacement", "/replacement"}}
	ref, err := c.BindSource(base.EntryID, candidate, []string{"/replacement"})
	if err != nil {
		t.Fatal(err)
	}
	if ref.EntryID != base.EntryID || ref.SourceID == base.SourceID || len(c.Entries[base.EntryID].Sources) != 2 || c.Entries[base.EntryID].DefaultSourceID != ref.SourceID {
		t.Fatal("identities not separated")
	}
	if r, ok := c.Resolve(old.ID); !ok || r != base {
		t.Fatal("old source lost")
	}
	if len(c.Entries[ref.EntryID].Sources[ref.SourceID].WorktreeLocations) != 1 {
		t.Fatal("duplicate locators")
	}
	before := c.Clone()
	candidate.CanonicalIdentity = "/offline/.git"
	candidate.Local.Path = "/offline"
	if _, err := c.BindSource(base.EntryID, candidate, []string{"/offline"}); err == nil || !reflect.DeepEqual(before, c) {
		t.Fatal("other entry merged or partial commit")
	}
}

func TestImplicitExecutionDoesNotOverwriteEditedHashProfile(t *testing.T) {
	c := New()
	p := ExecutionProfile{Name: "Original", Backend: LocalGit, Adapter: "local", Git: "/original/git"}
	id := c.InternExecution(p)
	changed := c.Executions[id]
	changed.Git = "/edited/git"
	c.Executions[id] = changed
	next := c.InternExecution(p)
	if next == id || c.Executions[id].Git != "/edited/git" || c.Executions[next].Git != p.Git {
		t.Fatal("implicit choice overwrote shared config")
	}
}
