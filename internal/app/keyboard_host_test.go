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
	f := a.shortcutFrame()
	client := keyboardcommand.NewClient(func(key string) bool { return a.consumeShortcut(f, key) })
	tt := ui.NewTester(func(c *ui.Context) { keyboardui.RegisterShortcuts(c, f.model(), client) }, 900, 500)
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
	if len(a.commands.order) != roots || a.keyboard.Waiting().Key != "" || p.currentPath != next {
		t.Fatal("old shortcut targeted replacement document", a.keyboard, a.error)
	}
}

func TestLogNativeFocusSnapshotInstallDoesNotAdvanceBusinessSerial(t *testing.T) {
	a, _ := logDetailTester(t)
	key := "diagnostic/detail/" + a.logs.State.Section()
	a.resume = &workspaceRuntime{restoreFocus: key, inputs: map[string]inputPosition{}, restoreInputs: map[string]inputPosition{}}
	serial, roots := logFocus(a), len(a.commands.order)
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.logRecordView(c); a.endWorkspaceFrame(c) }, 1100, 800)
	settleKeyboard(tt)
	reading, ok := a.logs.DrawnText()
	if !ok || !reading.Focused || logFocus(a) != serial || len(a.commands.order) != roots || a.resume.restoreFocus != "" {
		t.Fatal("native log restore replayed semantic focus or failed installation", reading.Focused, a.keyboardSnapshot(), a.error)
	}
}
