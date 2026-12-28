package app

import (
	"encoding/json"
	"testing"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/filetreeview"
	"xggit/internal/historyview"
)

func TestRestoredPreviewIsShown(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.refreshTheme()
	themeRun(t, a, "theme.editor", themeExample{Target: "accent-dark"})
	themeRun(t, a, "theme.edit", themeExample{Role: "ui.Background", Color: "#102030"})
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var w workspaceState
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &w.Panels}}
	b.refreshTheme()
	b.restorePanels()
	if b.colors.Theme().Background != ui.Hex("#102030") {
		t.Fatal("the draft is previewed but not shown", colors.Hex(b.colors.Theme().Background))
	}
}

func TestRowsTakeNewColors(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "history.filters.clear", cmdexec.Empty{})
	themeRun(t, a, "theme.editor", themeExample{Target: "accent-dark"})
	var history historyview.Snapshot
	var files filetreeview.Snapshot
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		history = a.projectHistory(c, a.current(), p).model
		files = a.projectFileTree(c, a.current(), p).model
	}, 900, 500)
	tt.Frame()
	badge := func() ui.Color {
		for i := range p.timeline.Graph().Rows {
			if row := history.Row(i); len(row.Badges) > 0 {
				return row.Badges[0].Color
			}
		}
		t.Fatal("no reference in the history")
		return ui.Color{}
	}
	status := func() ui.Color {
		for _, key := range files.Keys() {
			if node, _ := files.Node(key); node.StatusColor != (ui.Color{}) {
				return node.StatusColor
			}
		}
		t.Fatal("no file with a status")
		return ui.Color{}
	}
	badge()
	status()
	color := ui.Hex("#123456")
	for _, role := range []string{"ref.branch.text", "ref.worktree.text", "ref.tag.text", "ref.remote.text", "ref.tracking.text", "status.modified", "status.added", "status.deleted", "status.renamed", "status.file"} {
		themeRun(t, a, "theme.edit", themeExample{Role: role, Color: "#123456"})
	}
	tt.Frame()
	if badge() != color || status() != color {
		t.Fatal("rows keep the colors of the theme before", badge(), status())
	}
}

func TestWindowStartsInTheColorOfItsToolbar(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.refreshTheme()
	themeRun(t, a, "theme.editor", themeExample{Target: "accent-dark"})
	themeRun(t, a, "theme.edit", themeExample{Role: "region.toolbar", Color: "#123456"})
	if got := a.windowBackground(); got != "#123456" {
		t.Fatal(got)
	}
}

// Whether a file can be asked for is said when the command runs.
func TestThemeFilesAreOfferedWithoutAWindow(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.win, a.uiPost = nil, nil
	for _, id := range []string{"theme.import", "theme.export"} {
		d, _ := findCommand(id)
		if reason := a.commandDisabled(d); reason != "" {
			t.Error(id, reason)
		}
		if r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`)); r.Status != "rejected" || r.Error.Code != "invalid_target" {
			t.Errorf("%s %+v", id, r)
		}
	}
}
