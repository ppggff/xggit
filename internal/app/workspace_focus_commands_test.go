package app

import "xggit/internal/stdreader"

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestFocusCommandPublishesRequestAndPersistsReveal(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	a.prefs.SidebarHidden = true
	undoCanceled := 0
	a.current().undo.cancel = func() { undoCanceled++ }
	r := a.invokeCommand("ui.focus", "test", cmdexec.Args{Page: p.id, Target: "sidebar"})
	facts := presentationFacts(r, "focus.requested")
	if r.Status != "completed" || r.Target == nil || r.Target.Owner.PageID != p.id || len(facts) != 1 || presentationFact.In(facts[0].Before).Visible || !presentationFact.In(facts[0].After).Visible || presentationFact.In(facts[0].After).Serial != 1 || a.keyboard.pendingTarget != "sidebar" || undoCanceled != 0 {
		t.Fatal("focus did not publish its fixed request", r)
	}
	data, err := os.ReadFile(prefPath())
	var stored prefs
	if err != nil || json.Unmarshal(data, &stored) != nil || stored.SidebarHidden {
		t.Fatal("revealed app preference was not saved before publication", err)
	}
	settleKeyboard(tt)
	if a.keyboard.pending != "" || a.keyboard.pendingIdentity != "" || a.UIState().Focus.Region != "sidebar" || a.keyboard.serial != 1 {
		t.Fatal("native consumer did not settle one request", a.UIState().Focus)
	}
	again, _ := a.UICommandResult(r.RequestID)
	if len(presentationFacts(again, "focus.requested")) != 1 || undoCanceled != 0 {
		t.Fatal("native focus consumption created business effects or canceled Undo")
	}
}

func TestFocusPreferenceSaveFailureDoesNotRequestOrPublish(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	a.prefs.SidebarHidden = true
	path := filepath.Join(t.TempDir(), "file-blocks-state-directory")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", path)
	r := a.invokeCommand("ui.focus", "test", cmdexec.Args{Page: p.id, Target: "sidebar"})
	if r.Status != "failed" || len(r.Receipts) != 0 || !a.prefs.SidebarHidden || a.keyboard.pending != "" || a.keyboard.serial != 0 {
		t.Fatal("failed save published layout or native focus request", r)
	}
}

func TestFocusRequestCannotReachReplacementBody(t *testing.T) {
	for _, scenario := range []string{"replace", "changed-content", "mode"} {
		t.Run(scenario, func(t *testing.T) {
			a, _, p, _ := keyboardFixture(t)
			r := a.invokeCommand("ui.focus", "test", cmdexec.Args{Page: p.id, Target: "content"})
			if r.Status != "completed" || a.keyboard.pendingIdentity == "" {
				t.Fatal(r)
			}
			switch scenario {
			case "replace":
				setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("old replacement"), New: editor.NewBuffer("new replacement")}})
			case "changed-content":
				setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("old"), New: editor.NewBuffer("changed content")}})
			case "mode":
				p.preview = 1
			}
			// Consume directly with deliberately inert bindings: the stale request
			// must be dropped before any native focus function can run.
			a.beginKeyboardInputs()
			probe := ui.NewTester(func(c *ui.Context) { a.updateKeyboardFocus(c) }, 200, 100)
			probe.Frame()
			if a.keyboard.err != "" || a.keyboard.pending != "" || a.keyboard.pendingIdentity != "" {
				t.Fatal("old request reached a native target or retained identity", a.keyboard)
			}
		})
	}
}

func TestFocusPreparedExecutionCannotPublishAfterCloseOrCancel(t *testing.T) {
	for _, scenario := range []string{"close", "cancel"} {
		a, s, _, _ := keyboardFixture(t)
		v, err := a.resolveReadLifecycle("ui.focus", cmdexec.Args{Target: "history"})
		if err != nil {
			t.Fatal(err)
		}
		e, err := a.newReadLifecycleExecution(cmdexec.Result{RequestID: newCommandRequestID(), CommandID: "ui.focus"}, v)
		if err != nil {
			t.Fatal(err)
		}
		a.commands.active = e
		if scenario == "close" {
			s.pages = workspacenav.Tabs[*page]{}
		} else {
			e.Kernel.Cancel("canceled", "test")
		}
		if err := a.applyWorkspaceFocus(e, v); err == nil || len(e.Kernel.Snapshot().Receipts) != 0 || a.keyboard.serial != 0 || a.keyboard.pending != "" {
			t.Fatal("invalidated focus published", scenario, err)
		}
	}
}
