package app

import (
	"os/exec"
	"path/filepath"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/repocatalog"
)

func TestVerifyingEndsWithTheWindowThatAskedForIt(t *testing.T) {
	for _, c := range []struct {
		command string
		args    sourceExample
	}{
		{catalog.EditCommand, sourceExample{Git: "/usr/bin/git"}},
		{catalog.ConfigureSourceCommand, sourceExample{Git: "/usr/bin/git"}},
	} {
		for _, window := range []bool{true, false} {
			a, _, ref, _ := catalogActivationFixture(t)
			if window {
				openCatalogWindow(t, a)
			}
			q := fileSelectionQueue(a)
			c.args.Repository = ref.SourceID
			r := a.ExecuteUICommand(a.pageExportRequest(c.command, c.args))
			if r.Status != "accepted" || !a.catalog.Slot().Busy || a.catalog.Stoppable() != window {
				t.Error(c.command, window, r.Status, r.Error)
			}
			if r = waitReadLifecycle(t, a, q, r); r.Target == nil || feature.CatalogFact.In(*r.Target) == nil || feature.CatalogFact.In(*r.Target).EntryID != ref.EntryID || feature.LifecycleFact.In(*r.Target).Operation != c.command {
				t.Error("tells nothing about the repository", r.Target)
			}
		}
	}
}

func TestSavingTellsWhatItSaved(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	r := catalogRun(t, a, catalog.EditCommand, map[string]any{"repository": ref.EntryID, "target": "for-the-cli"})
	if got := r.Data.(catalogWriteResult); !got.CatalogChanged || got.EntryID != ref.EntryID || got.SourceID != ref.SourceID {
		t.Error(got)
	}
	if name := a.catalog.Snapshot().CLINames()[ref.EntryID]; name != "for-the-cli" {
		t.Error("no name for the CLI", name)
	}
}

func TestAddingARepositoryThatNobodyKnows(t *testing.T) {
	a, _, _, _ := catalogActivationFixture(t)
	path := filepath.Join(t.TempDir(), "unknown")
	if out, err := exec.Command("/usr/bin/git", "init", "-q", path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	before := len(a.catalog.Snapshot().Entries)
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest(catalog.AddCommand, browseExample{Kind: "local-git", Path: path})))
	if r.Status != "completed" || len(a.catalog.Snapshot().Entries) != before+1 {
		t.Fatal(r.Status, r.Error)
	}
	if got := r.Data.(catalogWriteResult); !got.Validated || !got.CatalogChanged || a.catalog.Snapshot().Entries[got.EntryID].Name != "unknown" {
		t.Error(got)
	}
}

func TestAddingUsesTheGitOfTheSettings(t *testing.T) {
	a, _, _, _ := catalogActivationFixture(t)
	a.prefs.GitExecutable = "/chosen/git"
	change, err := catalog.PrepareAdding(a.catalogHost(), catalog.Fields{Kind: cmdexec.Text("local-git"), Path: cmdexec.Text("/new")}, "")
	if err != nil {
		t.Fatal(err)
	}
	v, err := a.resolveCatalogWrite(change, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := v.catalogWrite.saving.Executor().Executable, a.gitExecutor().Executable; got != want || got != "/chosen/git" {
		t.Error(got, want)
	}
}

func TestOnlyPagesOfTheSourceAreReadAgain(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	count := func(ref repocatalog.Reference) int {
		targets, err := a.catalogReloads(ref)
		if err != nil {
			t.Fatal(err)
		}
		return len(targets)
	}
	if count(ref) != 1 || count(repocatalog.Reference{EntryID: ref.EntryID, SourceID: "other"}) != 0 {
		t.Error("another source", count(ref))
	}
	a.current().unavailable = savedPlaceholder(savedSession{})
	if count(ref) != 0 {
		t.Error("a repository that cannot be read")
	}
	a.current().unavailable = unavailableSession{}
}

func TestSavingStopsWhenTheCatalogHasChanged(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	change, err := catalog.PrepareProperties(a.catalogHost(), catalog.Properties{Repository: ref.SourceID, Fields: catalog.Fields{Name: cmdexec.Text("late")}})
	if err != nil {
		t.Fatal(err)
	}
	v, err := a.resolveCatalogWrite(change, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.catalogWriteValid(v.catalogWrite); err != nil {
		t.Error(err)
	}
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error { c.Sort = "name"; return nil }); err != nil {
		t.Fatal(err)
	}
	if a.catalogWriteValid(v.catalogWrite) == nil {
		t.Error("saves over another change")
	}
}
