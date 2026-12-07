package repocatalog

import (
	"reflect"
	"testing"
)

func TestObservedRegistrationUsesExplicitProfilesWithoutLegacyReconciliation(t *testing.T) {
	c := New()
	connection := ConnectionProfile{ID: "chosen-connection", Host: "host", Name: "chosen"}
	execution := ExecutionProfile{ID: "chosen-execution", Name: "chosen", Backend: SSHGit, Adapter: "ssh-native", Git: "/chosen/git"}
	if err := c.PutConnection(connection); err != nil {
		t.Fatal(err)
	}
	if err := c.PutExecution(execution); err != nil {
		t.Fatal(err)
	}
	source := Source{Kind: SSHGit, SSH: &SSHLocation{ConnectionID: connection.ID, Path: "/repo"}, ExecutionID: execution.ID, TargetObserved: true, CanonicalIdentity: "ssh://host/repo/.git", WorktreeLocations: []string{"ssh://host/repo"}}
	ref, err := c.RegisterObserved(source, []string{"ssh://host/repo", "ssh://host/alias"})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Connections) != 1 || len(c.Executions) != 1 || c.LegacyImported || len(c.Entries) != 1 {
		t.Fatal("single-source registration reconciled unrelated defaults or implicit legacy profiles")
	}
	installed := c.Entries[ref.EntryID].Sources[ref.SourceID]
	if installed.SSH.ConnectionID != connection.ID || installed.ExecutionID != execution.ID || !installed.TargetObserved || len(installed.WorktreeLocations) != 2 {
		t.Fatal("explicit source bindings lost", installed)
	}
	source.SSH.Path = "/outside"
	source.WorktreeLocations[0] = "outside"
	if c.Entries[ref.EntryID].Sources[ref.SourceID].SSH.Path != "/repo" || c.Entries[ref.EntryID].Sources[ref.SourceID].WorktreeLocations[0] == "outside" {
		t.Fatal("registered source aliases caller's mutable data")
	}
	source = cloneSource(installed)
	before := c.Clone()
	if again, err := c.RegisterObserved(source, []string{"ssh://host/repo", "ssh://host/alias"}); err != nil || again != ref || !reflect.DeepEqual(before, c) {
		t.Fatal("same observation is not idempotent", err)
	}
}
func TestObservedRegistrationPreservesProvisionalAliasesAndUnrelatedPrograms(t *testing.T) {
	c := New()
	if err := c.ImportLegacy(legacyFixture()); err != nil {
		t.Fatal(err)
	}
	original, _ := c.Resolve("/repo")
	linked, _ := c.Resolve("/linked")
	defaultGit := c.Executions[LocalDefaultExecution]
	chosen := ExecutionProfile{ID: "explicit-local", Name: "chosen", Backend: LocalGit, Adapter: "local", Git: "/chosen/git"}
	if err := c.PutExecution(chosen); err != nil {
		t.Fatal(err)
	}
	programs := c.Clone().Executions
	source := Source{Kind: LocalGit, Local: &LocalLocation{Path: "/repo"}, ExecutionID: chosen.ID, TargetObserved: true, CanonicalIdentity: "/repo/.git"}
	ref, err := c.RegisterObserved(source, []string{"/repo", "/linked"})
	if err != nil {
		t.Fatal(err)
	}
	if ref != original || len(c.Entries) != 3 || c.Executions[LocalDefaultExecution] != defaultGit || !reflect.DeepEqual(programs, c.Executions) {
		t.Fatal("observation replaced identities/defaults or unrelated programs")
	}
	if got, _ := c.Resolve(linked.EntryID); got != original {
		t.Fatal("provisional entry identity lost")
	}
	if got, _ := c.Resolve(linked.SourceID); got != original {
		t.Fatal("provisional source identity lost")
	}
	if c.Entries[ref.EntryID].Sources[ref.SourceID].ExecutionID != chosen.ID {
		t.Fatal("selected program not installed")
	}
	before := c.Clone()
	source.CanonicalIdentity = "/changed/.git"
	if _, err := c.RegisterObserved(source, []string{"/repo"}); err == nil || !reflect.DeepEqual(before, c) {
		t.Fatal("changed identity rebound or leaked partial data")
	}
}
func TestObservedRegistrationRejectsManagedMergeAndMissingContracts(t *testing.T) {
	c := New()
	if err := c.ImportLegacy(legacyFixture()); err != nil {
		t.Fatal(err)
	}
	linked, _, _, _ := c.Lookup("/linked")
	entry := c.Entries[linked.EntryID]
	entry.Managed = true
	entry.Name = "own metadata"

	c.Entries[entry.ID] = entry
	original, _, _, _ := c.Lookup("/repo")
	other := c.Entries[original.EntryID]
	other.Managed = true
	other.Name = "independent metadata"
	c.Entries[other.ID] = other
	source := Source{Kind: LocalGit, Local: &LocalLocation{Path: "/repo"}, ExecutionID: LocalDefaultExecution, TargetObserved: true, CanonicalIdentity: "/repo/.git"}
	before := c.Clone()
	if _, err := c.RegisterObserved(source, []string{"/repo", "/linked"}); err == nil || !reflect.DeepEqual(before, c) {
		t.Fatal("managed merge discarded metadata or leaked partial mutation")
	}
	for _, candidate := range []Source{{}, {Kind: LocalGit, Local: &LocalLocation{Path: "/repo"}, ExecutionID: LocalDefaultExecution, CanonicalIdentity: "/repo/.git"}, {Kind: LocalGit, Local: &LocalLocation{Path: "/repo"}, ExecutionID: "missing", TargetObserved: true, CanonicalIdentity: "/repo/.git"}} {
		if _, err := c.RegisterObserved(candidate, []string{"/new"}); err == nil || !reflect.DeepEqual(before, c) {
			t.Fatal("missing observation/binding contract accepted")
		}
	}
	if _, err := c.RegisterObserved(source, nil); err == nil || !reflect.DeepEqual(before, c) {
		t.Fatal("missing locator accepted")
	}
}

func TestObservedRegistrationKeepsManagedProvisionalIdentity(t *testing.T) {
	c := New()
	if err := c.ImportLegacy(legacyFixture()); err != nil {
		t.Fatal(err)
	}
	original, _ := c.Resolve("/repo")
	linked, _ := c.Resolve("/linked")
	name := "managed linked name"
	if _, err := c.Manage(linked.EntryID, &name, nil, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	source := Source{Kind: LocalGit, Local: &LocalLocation{Path: "/repo"}, ExecutionID: LocalDefaultExecution, TargetObserved: true, CanonicalIdentity: "/repo/.git"}
	ref, err := c.RegisterObserved(source, []string{"/repo", "/linked"})
	if err != nil {
		t.Fatal(err)
	}
	if ref != linked || c.Entries[ref.EntryID].Name != name || len(c.Entries) != 3 {
		t.Fatal("observed alias discarded managed identity or metadata")
	}
	if old, ok := c.Resolve(original.EntryID); !ok || old != linked {
		t.Fatal("dropped provisional entry was not retained as an alias")
	}
	if old, ok := c.Resolve(original.SourceID); !ok || old != linked {
		t.Fatal("dropped provisional source was not retained as an alias")
	}
}
