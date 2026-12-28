package app

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/preferences"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func fullDiffFixture(t *testing.T) editor.FilePatch {
	t.Helper()
	var lines []string
	for i := 0; i < 240; i++ {
		if i == 80 || i == 160 {
			lines = append(lines, "-old", "+new")
		} else {
			lines = append(lines, fmt.Sprintf(" line %d\t  ", i))
		}
	}
	return editor.FilePatch{OldName: "sample.txt", NewName: "sample.txt", Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 240, NewLines: 240, Lines: lines}}}
}
func TestDiffContextExpansionCommandsAndRestore(t *testing.T) {
	a, _, p := operationFixture(t)
	p.installPageState(p.WithPath("sample.txt"))
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{}})
	if !setBodyFullPatchFixture(p, fullDiffFixture(t)) {
		t.Fatal("full patch rejected")
	}
	a.configurePageDiff(p)
	base := a.UIState()
	regions := bodyDiffViewForTest(t, a, p).Regions
	if len(regions) != 3 {
		t.Fatal(regions)
	}
	anchor := strconv.Itoa(regions[0].Start)
	result := a.ExecuteUICommand(a.pageCommandRequest("diff.expand", `{"direction":"up","region":"`+anchor+`"}`))
	if result.Status != "completed" || bodyDiffViewForTest(t, a, p).Regions[0].HiddenLines != regions[0].HiddenLines-20 {
		t.Fatal(result, bodyDiffViewForTest(t, a, p).Regions)
	}
	if a.UIState().Token == base.Token {
		t.Fatal("expansion missing from state")
	}
	saved := capturePage(p)
	bytes, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	var decoded savedPage
	if err = json.Unmarshal(bytes, &decoded); err != nil {
		t.Fatal(err)
	}
	restored := newPage(p.repo, "history", "history")
	applyPageInputs(restored, decoded)
	setBodyDiffFixture(restored, &stdreader.DiffState{DiffState: editor.DiffState{}})
	setBodyFullPatchFixture(restored, fullDiffFixture(t))
	a.configurePageDiff(restored)
	restoreReadingPreview(restored)
	if got := bodyDiffViewForTest(t, a, restored).Regions; len(got) != 3 || got[0].HiddenLines != regions[0].HiddenLines-20 {
		t.Fatal("expansion not restored", got)
	}
	for _, ctx := range []string{"0", "10", "full"} {
		if r := a.ExecuteUICommand(a.pageCommandRequest("diff.context", `{"context":"`+ctx+`"}`)); r.Status != "completed" {
			t.Fatal(r)
		}
		if a.pageDiffContext(p) != ctx {
			t.Fatal(ctx)
		}
	}
	if len(bodyDiffViewForTest(t, a, p).Regions) != 0 {
		t.Fatal("full context still collapsed")
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("diff.expand", `{"direction":"collapse"}`)); r.Status != "completed" || len(bodyDiffViewForTest(t, a, p).Regions) == 0 {
		t.Fatal(r)
	}
	token := a.UIState().Token
	if r := a.ExecuteUICommand(a.pageCommandRequest("diff.expand", `{"direction":"up","region":"99999"}`)); r.Status != "rejected" || a.UIState().Token != token {
		t.Fatal(r)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("editor.configure", `{"scope":"defaults","whitespace":true,"tabWidth":"8"}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	a.configurePageDiff(p)
	if !a.prefs.ShowWhitespace || a.prefs.TabSize != 8 || !a.UIState().Layout.ShowWhitespace {
		t.Fatal("display preferences missing")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.DiffContext = "20" })
	editForm(a, func(f *preferences.Form) { f.TabSize = 6 })
	a.applySettings()
	if a.prefs.DiffContext != "20" || a.prefs.TabSize != 6 || !a.prefs.ShowWhitespace {
		t.Fatal(a.prefs)
	}
}
func TestFullPatchBothLayoutsExpandThroughVisibleSeparator(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		a, _, p := operationFixture(t)
		setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Layout: layout}})
		setBodyFullPatchFixture(p, fullDiffFixture(t))
		a.configurePageDiff(p)
		installFileBodyFixture(p)
		before := bodyTextForTest(t, p, "old")
		tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 1000, 500)
		if _, ok := tt.Find("展开上方 20 行"); !ok {
			t.Fatal("missing partial expansion", layout)
		}
		if err := tt.Click("展开上方 20 行"); err != nil {
			t.Fatal(err)
		}
		if bodyDiffViewForTest(t, a, p).Regions[0].HiddenLines != 57 {
			t.Fatal(bodyDiffViewForTest(t, a, p).Regions)
		}
		a.prefs.ShowWhitespace = true
		a.configurePageDiff(p)
		tt.Frame()
		if !a.prefs.ShowWhitespace || bodyTextForTest(t, p, "old") != before || !strings.Contains(before, "\t  ") {
			t.Fatal("whitespace changes contents")
		}
		tt.Scroll(750, 100, 0, -100000)
		tt.Frame()
		if err := tt.Click("展开上方全部隐藏行"); err != nil {
			t.Fatal(err)
		}
		if bodyDiffViewForTest(t, a, p).Regions[0].HiddenLines == 57 {
			t.Fatal("line-count button did not expand the region", layout)
		}
		reading := p.fileBodyReadingValue().Diff
		restored := &stdreader.DiffState{DiffState: editor.DiffState{Layout: layout}}
		restored.SetFullPatch(fullDiffFixture(t))
		restored.RestoreReading(reading)
		if fmt.Sprint(restored.SnapshotReading().Revealed) != fmt.Sprint(reading.Revealed) {
			t.Fatal("expansion lost on restore", layout)
		}
	}
}

func TestDiffPreservesOriginalWhitespaceInBothLayouts(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		a, _, p := operationFixture(t)
		setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Layout: layout}})
		patch := editor.FilePatch{OldName: "a", NewName: "a", Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 2, NewStart: 1, NewLines: 2, Lines: []string{"-removed\t  space", "+added\t  space", " same"}}}}
		setBodyFullPatchFixture(p, patch)
		installFileBodyFixture(p)
		tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 800, 200)
		for _, enabled := range []bool{true, false} {
			result := a.ExecuteUICommand(a.pageCommandRequest("editor.configure", fmt.Sprintf(`{"scope":"defaults","whitespace":%t}`, enabled)))
			if result.Status != "completed" || a.UIState().Layout.ShowWhitespace != enabled {
				t.Fatal(result)
			}
			tt.Frame()
			for side, want := range map[string]string{"old": "removed\t  space", "new": "added\t  space"} {
				if got := strings.Split(bodyTextForTest(t, p, side), "\n")[0]; got != want {
					t.Fatalf("layout %v %s line %q, want %q", layout, side, got, want)
				}
			}
		}
	}
}
