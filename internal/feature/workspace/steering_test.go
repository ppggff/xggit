package workspace

import (
	"testing"
	"xggit/internal/feature"
)

func TestSteeringKeepsLocalReadsAndUndoInTheirRepository(t *testing.T) {
	c := CommandContext{Known: true, NeedsPage: true, NeedsRepository: true, Interrupt: feature.WithinPage, Admission: feature.AdmitResolved}
	local := c.Scope()
	if !local.Page || !local.Repository || local.Standalone {
		t.Fatal(local)
	}
	isolated := CommandContext{Known: true, NeedsRepository: true, Interrupt: feature.WithinRepository}
	if scope := isolated.Scope(); !scope.Repository || scope.Page || scope.Standalone {
		t.Fatal(scope)
	}
	c.Selection = true
	if c.Scope().Page {
		t.Fatal("selection may open a new tab")
	}
	if (CommandContext{}).Scope() != (CommandScope{}) {
		t.Fatal("unknown command")
	}
	v := Steering[int]{Owner: 1, Scope: local}
	if !v.AffectsUndo(1, 2) || v.AffectsUndo(2, 2) {
		t.Fatal(v)
	}
	if dst, ok := v.Replaces("select-commit", 2); !ok || dst != 1 {
		t.Fatal("local selection")
	}
	if dst, ok := v.Replaces("open-repository", 2); !ok || dst != 2 {
		t.Fatal("open replaces active repository")
	}
	if _, ok := v.Replaces("clipboard", 2); ok {
		t.Fatal("copy displaced a read")
	}
	v.Background = true
	if _, ok := v.Replaces("filter", 2); ok {
		t.Fatal("background displaced a read")
	}
	v = Steering[int]{Workspace: true, WorkspaceOwner: 1}
	if _, ok := v.Replaces("switch-repository", 2); ok || !v.AffectsUndo(1, 2) || v.AffectsUndo(2, 2) {
		t.Fatal(v)
	}
	v.Activates = true
	if !v.AffectsUndo(2, 2) || v.AffectsUndo(3, 2) {
		t.Fatal(v)
	}
	v.LocalRead = true
	v.ReadOwner = 2
	if v.AffectsUndo(1, 2) || !v.AffectsUndo(2, 2) {
		t.Fatal(v)
	}
	v.Scope = (CommandContext{Known: true}).Scope()
	if !v.Scope.Standalone || v.AffectsUndo(2, 2) {
		t.Fatal(v)
	}
}
