package app

import (
	"testing"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo/ui"

	"xggit/internal/keyboardcommand"
	"xggit/internal/keyboardui"
)

func TestGlobalShortcutOriginalDocumentRejectsReplacedContent(t *testing.T) {
	a, p, wait := readingFixture(t)
	f := a.shortcutFrame()
	client := keyboardcommand.NewClient(func(key string) bool { return a.consumeShortcut(f, key) })
	tt := ui.NewTester(func(c *ui.Context) { keyboardui.RegisterShortcuts(c, f.model(), client) }, 900, 500)
	old := p.CurrentPath()
	next := "other.txt"
	if old == next {
		next = "README.md"
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: next})
	if p.CurrentPath() == old {
		t.Fatal("fixture did not actually replace file")
	}
	roots := a.commands.Len()
	tt.Key(ui.Cmd, ui.Key4)
	if a.commands.Len() != roots || a.keyboard.Waiting().Key != "" || p.CurrentPath() != next {
		t.Fatal("old shortcut targeted replacement document", a.keyboard, a.error)
	}
}

func TestLogNativeFocusSnapshotInstallDoesNotAdvanceBusinessSerial(t *testing.T) {
	a, _ := logDetailTester(t)
	key := "diagnostic/detail/" + a.logs.State.Section()
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", map[string]inputPosition{}, key)}
	serial, roots := logFocus(a), a.commands.Len()
	tt := ui.NewTester(func(c *ui.Context) { a.beginWorkspaceFrame(); a.logRecordView(c); a.endWorkspaceFrame(c) }, 1100, 800)
	settleKeyboard(tt)
	reading, ok := a.logs.DrawnText()
	if !ok || !reading.Focused || logFocus(a) != serial || a.commands.Len() != roots || a.resume.input.Restoring() != "" {
		t.Fatal("native log restore replayed semantic focus or failed installation", reading.Focused, a.keyboardSnapshot(), a.error)
	}
}
