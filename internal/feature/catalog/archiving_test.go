package catalog

import (
	"errors"
	"testing"

	"xggit/internal/repocatalog"
)

func TestArchivingAnEntry(t *testing.T) {
	for _, c := range []struct {
		command, repository string
		archived            bool
		kind, phase         string
	}{
		{RemoveCommand, "alpha", true, "catalog.archived ", "archived"}, {RestoreCommand, "old", false, "catalog.restored ", "restored"},
		{RemoveCommand, "old", true, "", ""}, {RestoreCommand, "alpha", false, "", ""},
		{CloseCommand, "alpha", false, "", ""}, {CloseCommand, "old", true, "", ""},
	} {
		h := newHost(t)
		was := h.entry(c.repository).Archived
		v, err := PrepareArchiving(h, c.command, c.repository, "")
		if err != nil {
			t.Fatal(err)
		}
		if v.Command() != c.command || v.Reference().EntryID != c.repository || v.Archived() != was || v.Valid(h) != nil {
			t.Error(c, v)
		}
		before, after := v.Targets()
		fact, stage := told(before)
		wanted, request := told(after)
		if fact.Archived != was || stage.Phase != "registered" || wanted.Archived != c.archived || request.Phase != "requested" || request.Operation != c.command {
			t.Error(c, fact, stage, wanted, request)
		}
		w, archived, err := v.Save()
		if err != nil || archived != c.archived || kinds(w.Effects) != c.kind || w.Wrote != (c.kind != "") || h.entry(c.repository).Archived != c.archived {
			t.Error(c, kinds(w.Effects), archived, err)
		}
		if w.Wrote {
			_, from := told(w.Effects[0].Before)
			fact, stage := told(w.Effects[0].After)
			if from.Phase != "registered" || fact.Archived != c.archived || stage.Phase != c.phase {
				t.Error(c, from, fact, stage)
			}
		}
		if w.Install(h); !v.Saved() {
			t.Error("not installed")
		}
	}
}

func TestWhatArchivingCloses(t *testing.T) {
	h := newHost(t)
	main, other, beta := repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}, repocatalog.Reference{EntryID: "alpha", SourceID: "a-other"}, repocatalog.Reference{EntryID: "beta", SourceID: "b-main"}
	for command, want := range map[string][3]bool{CloseCommand: {true, false, false}, RemoveCommand: {true, true, false}, RestoreCommand: {false, false, false}} {
		v, err := PrepareArchiving(h, command, "alpha", h.token())
		if err != nil {
			t.Fatal(err)
		}
		if got := [3]bool{v.Closes(main), v.Closes(other), v.Closes(beta)}; got != want {
			t.Error(command, got)
		}
	}
}

func TestArchivingEndsWithTheCatalogItWasPreparedFor(t *testing.T) {
	h := newHost(t)
	for repository, token := range map[string]string{"gone": "", "alpha": "stale"} {
		if _, err := PrepareArchiving(h, RemoveCommand, repository, token); err == nil {
			t.Error("prepared", repository, token)
		}
	}
	v, err := PrepareArchiving(h, RemoveCommand, "alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	h.Closes = true
	if v.Valid(h) == nil {
		t.Error("archives while the application closes")
	}
	h.Closes = false
	h.change(t, func(c *repocatalog.Catalog) { c.Sort = "name" })
	if v.Valid(h) == nil {
		t.Error("archives in another catalog")
	}
	var write *WriteError
	if _, archived, err := v.Save(); !errors.As(err, &write) || archived {
		t.Error(archived, err)
	}
}
