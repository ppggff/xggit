package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/keyboardcommand"
	"xggit/internal/keyboardui"
)

func TestGlobalShortcutOriginalDocumentRejectsReplacedContent(t *testing.T) {
	a, p, wait := readingFixture(t)
	f := a.projectShortcuts()
	client := keyboardcommand.NewClient(func(key string) bool { return a.consumeShortcut(f, key) })
	tt := ui.NewTester(func(c *ui.Context) { keyboardui.RegisterShortcuts(c, f.model, client) }, 900, 500)
	old := p.currentPath
	next := "other.txt"
	if old == next {
		next = "README.md"
	}
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: next})
	if p.currentPath == old {
		t.Fatal("fixture did not actually replace file")
	}
	roots := len(a.commands.order)
	tt.Key(ui.Cmd, ui.Key4)
	if len(a.commands.order) != roots || a.keyboard.pending != "" || p.currentPath != next {
		t.Fatal("old shortcut targeted replacement document", a.keyboard, a.error)
	}
}

func TestLogNativeFocusSnapshotInstallDoesNotAdvanceBusinessSerial(t *testing.T) {
	a, _ := logDetailTester(t)
	key := "diagnostic/detail/" + a.diagnostic.detailSection
	a.resume = &workspaceRuntime{restoreFocus: key, inputs: map[string]inputPosition{}, restoreInputs: map[string]inputPosition{}}
	serial, roots := a.diagnostic.bodyFocusSerial, len(a.commands.order)
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.diagnosticDetailView(c); a.endWorkspaceFrame(c) }, 1100, 800)
	settleKeyboard(tt)
	reading, ok := a.diagnosticNativeBody()
	if !ok || !reading.Focused || a.diagnostic.bodyFocusSerial != serial || len(a.commands.order) != roots || a.resume.restoreFocus != "" {
		t.Fatal("native log restore replayed semantic focus or failed installation", reading.Focused, a.keyboardSnapshot(), a.error)
	}
}
