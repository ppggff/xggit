package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/keyboard"
	"xggit/internal/operation"
	"xggit/internal/stdreader"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestFocusCommandPublishesRequestAndPersistsReveal(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	a.prefs.SidebarHidden = true
	undoCanceled := 0
	a.current().undoRun.cancel = func() { undoCanceled++ }
	r := a.invokeCommand("ui.focus", "test", panelExample{Page: p.ID(), Target: "sidebar"})
	facts := presentationFacts(r, "focus.requested")
	if r.Status != "completed" || r.Target == nil || r.Target.Owner.PageID != p.ID() || len(facts) != 1 || feature.PresentationFact.In(facts[0].Before).Visible || !feature.PresentationFact.In(facts[0].After).Visible || feature.PresentationFact.In(facts[0].After).Serial != 1 || a.keyboard.Waiting().Target != "sidebar" || undoCanceled != 0 {
		t.Fatal("focus did not publish its fixed request", r)
	}
	data, err := os.ReadFile(prefPath())
	var stored prefs
	if err != nil || json.Unmarshal(data, &stored) != nil || stored.SidebarHidden {
		t.Fatal("revealed app preference was not saved before publication", err)
	}
	settleKeyboard(tt)
	if a.keyboard.Waiting().Key != "" || a.keyboard.Waiting().Identity != "" || a.UIState().Focus.Region != "sidebar" || a.keyboard.Serial() != 1 {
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
	r := a.invokeCommand("ui.focus", "test", panelExample{Page: p.ID(), Target: "sidebar"})
	if r.Status != "failed" || !strings.HasPrefix(r.Error.Message, "保存设置失败：") || len(r.Receipts) != 0 || !a.prefs.SidebarHidden || a.keyboard.Waiting().Key != "" || a.keyboard.Serial() != 0 {
		t.Fatal("failed save published layout or native focus request", r)
	}
}

func TestFocusRequestCannotReachReplacementBody(t *testing.T) {
	for _, scenario := range []string{"replace", "changed-content", "mode"} {
		t.Run(scenario, func(t *testing.T) {
			a, _, p, _ := keyboardFixture(t)
			r := a.invokeCommand("ui.focus", "test", panelExample{Page: p.ID(), Target: "content"})
			if r.Status != "completed" || a.keyboard.Waiting().Identity == "" {
				t.Fatal(r)
			}
			switch scenario {
			case "replace":
				setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("old replacement"), New: editor.NewBuffer("new replacement")}})
			case "changed-content":
				setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("old"), New: editor.NewBuffer("changed content")}})
			case "mode":
				p.installPageState(p.WithPreview(1))
			}
			// Consume directly with deliberately inert bindings: the stale request
			// must be dropped before any native focus function can run.
			a.beginKeyboardInputs()
			probe := ui.NewTester(func(c *ui.Context) { a.updateKeyboardFocus(c) }, 200, 100)
			probe.Frame()
			if a.UIState().Focus.Error != "" || a.keyboard.Waiting().Key != "" || a.keyboard.Waiting().Identity != "" {
				t.Fatal("old request reached a native target or retained identity", a.keyboard)
			}
		})
	}
}

// Whatever reloads what a region shows makes an older request void.
func TestFocusIdentityFollowsWhatTheRegionShows(t *testing.T) {
	a, _, p, _ := keyboardFixture(t)
	for _, tc := range []struct {
		target string
		change func()
	}{
		{"content", func() { p.detailJob.Seq++ }},
		{"content", func() { p.fileJob.Seq++ }},
		{"search-context", func() { selectRows(p, 1) }},
		{"search-context", func() { p.installPageState(p.WithPath(p.CurrentPath() + "x")) }},
		{"search-context", func() { p.searchJob.Seq++ }},
	} {
		before := a.workspaceFocusIdentity(tc.target, "key")
		tc.change()
		if before == "" || a.workspaceFocusIdentity(tc.target, "key") == before {
			t.Error(tc.target, before)
		}
	}
}

func TestFocusPreparedExecutionCannotPublishAfterCloseOrCancel(t *testing.T) {
	for _, scenario := range []string{"close", "cancel"} {
		a, s, p, _ := keyboardFixture(t)
		h := availabilityContext{App: a, owner: s, page: p}.keyboardHost()
		v, err := keyboard.Feature().Commands[0].Prepare(h, []byte(`{"target":"history"}`))
		if err != nil {
			t.Fatal(err)
		}
		prepared := prepareFeatureIntent("ui.focus", h, v.Intent, commandInvocation{})
		e, err := prepared.start(cmdexec.Result{RequestID: operation.Token(), CommandID: "ui.focus"})
		if err != nil {
			t.Fatal(err)
		}
		a.commands.active = e
		if scenario == "close" {
			s.pages = workspacenav.Tabs[*page]{}
		} else {
			e.Kernel.Cancel("canceled", "test")
		}
		if err := prepared.apply(a, e); err == nil || len(e.Kernel.Snapshot().Receipts) != 0 || a.keyboard.Serial() != 0 || a.keyboard.Waiting().Key != "" {
			t.Fatal("invalidated focus published", scenario, err)
		}
	}
}
