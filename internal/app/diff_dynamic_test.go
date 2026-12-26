package app

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func dynamicFixture(t *testing.T, layout editor.DiffLayout) (*App, *page) {
	a, _, p := operationFixture(t)
	full, compact := fullDiffFixture(t), compactDiffFixture(t)
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Layout: layout}})
	setBodyFullPatchFixture(p, full)
	setBodyHeadersFixture(p, compact.Hunks)
	p.fileBody = p.fileBody.WithHeaders(filecontent.NewDiffHeaders(compact))
	a.prefs.Layout = int(layout)
	a.configurePageDiff(p)
	installFileBodyFixture(p, full)
	installBodyFixtureDocument(p, filebodyview.NewDocument(filebodyview.DocumentValues{SourcePath: "fixture.txt", HasPatch: true, FullPatch: true}, full, compact.Hunks), false, p.fileBodyReadingValue())
	return a, p
}
func TestDynamicDiffRangesButtonsMergeRestore(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			a, p := dynamicFixture(t, layout)
			tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 1000, 600)
			state := a.diffUIState(p)
			if len(state.VisibleHunks) != 2 || state.VisibleHunks[0].Header != "@@ -78,7 +78,7 @@ func first()" {
				t.Fatal(state)
			}
			text, ok := tt.Find(state.VisibleHunks[0].Header)
			if !ok {
				t.Fatal("header missing", tt.Texts())
			}
			arrow, ok := tt.Find("展开上方 20 行")
			if !ok {
				t.Fatal("arrow missing")
			}
			if math.Abs(float64((text.Y+text.H/2)-(arrow.Y+arrow.H/2))) > 2 {
				t.Fatal("header and actions not on one row", text, arrow)
			}
			if err := tt.Click("展开上方 20 行"); err != nil {
				t.Fatal(err)
			}
			h := a.diffUIState(p).VisibleHunks[0]
			if h.Range.OldStart != 57 || h.Header != "@@ -58,27 +58,27 @@" {
				t.Fatal(h)
			}
			tt.Frame()
			if result := a.ExecuteUICommand(a.pageCommandRequest("diff.expand", `{"region":"81","direction":"down","edge":"below"}`)); result.Status != "completed" {
				t.Fatal(result)
			}
			h = a.diffUIState(p).VisibleHunks[0]
			if h.Range.OldEnd != 104 || h.Range.NewEnd != 104 {
				t.Fatal(h)
			}
			result := a.ExecuteUICommand(a.pageCommandRequest("diff.expand", `{"region":"81","direction":"all"}`))
			if result.Status != "completed" {
				t.Fatal(result)
			}
			hstate := a.diffUIState(p)
			if len(hstate.VisibleHunks) != 1 || hstate.VisibleHunks[0].Range.OldEnd != 164 {
				t.Fatal(hstate)
			}
			saved := p.fileBodyReadingValue().Diff
			data, _ := json.Marshal(saved)
			var restored stdreader.DiffReadingState
			json.Unmarshal(data, &restored)
			_, q := dynamicFixture(t, layout)
			restoreBodyDiffFixture(q, restored)
			if got := bodyDiffViewForTest(t, a, q).Visible; len(got) != 1 || got[0].OldStart != 57 || got[0].OldEnd != 164 {
				t.Fatal(got)
			}
			if r := a.invokeDiffReading(p, "diff.context", "test", cmdexec.Args{Context: "full"}); r.Status != "completed" {
				t.Fatal(r)
			}
			if h := a.diffUIState(p).VisibleHunks; len(h) != 1 || h[0].Header != "@@ -1,240 +1,240 @@" {
				t.Fatal(h)
			}
		})
	}
}

func TestDynamicDiffHeadersOnlyUseExactGitRanges(t *testing.T) {
	metadata := filecontent.NewDiffHeaders(compactDiffFixture(t))
	original := stdreader.DiffHunkRange{OldStart: 77, OldEnd: 84, NewStart: 77, NewEnd: 84}
	if got := metadata.Header(original); got != "@@ -78,7 +78,7 @@ func first()" {
		t.Fatal(got)
	}
	for _, changed := range []stdreader.DiffHunkRange{
		{OldStart: 57, OldEnd: 84, NewStart: 57, NewEnd: 84},
		{OldStart: 77, OldEnd: 104, NewStart: 77, NewEnd: 104},
		{OldStart: 77, OldEnd: 164, NewStart: 77, NewEnd: 164},
		{OldStart: 77, OldEnd: 84, NewStart: 78, NewEnd: 85},
	} {
		if got := metadata.Header(changed); got != changed.Header("") {
			t.Fatal("resized range retained a function", got)
		}
	}
	// An original empty side uses the preceding line, just as Git emits it.
	for _, h := range []editor.PatchHunk{
		{OldStart: 0, OldLines: 0, NewStart: 1, NewLines: 2, Section: "addition"},
		{OldStart: 1, OldLines: 2, NewStart: 0, NewLines: 0, Section: "deletion"},
	} {
		m := filecontent.NewDiffHeaders(editor.FilePatch{Hunks: []editor.PatchHunk{h}})
		span := stdreader.DiffHunkRange{OldStart: 0, OldEnd: h.OldLines, NewStart: 0, NewEnd: h.NewLines}
		if got := m.Header(span); got != span.Header(h.Section) {
			t.Fatal(got)
		}
	}
}

func TestDynamicDiffHeaderControlsKeepWheel(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		for _, label := range []string{"@@ -78,7 +78,7 @@ func first()", "展开上方 20 行", "展开上方全部隐藏行", "展开下方 20 行", "展开下方全部隐藏行"} {
			for _, wheel := range []bool{false, true} {
				t.Run(fmt.Sprint(layout, label, wheel), func(t *testing.T) {
					a, p := dynamicFixture(t, layout)
					tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 1000, 160)
					tt.Frame()
					r, ok := tt.Find(label)
					if !ok {
						t.Fatal("missing", label, tt.Texts())
					}
					if wheel {
						tt.Wheel(r.X+r.W/2, r.Y+r.H/2, 0, 80)
						tt.Advance(time.Second)
					} else {
						tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 80)
					}
					tt.Frame()
					reading := p.fileBodyReadingValue().Diff
					if reading.Sides[1].Y <= 0 {
						t.Fatal("wheel blocked")
					}
					if layout == editor.DiffSplit && reading.Sides[0].Y != reading.Sides[1].Y {
						t.Fatal("lost sync")
					}
					if len(reading.Revealed) != 0 {
						t.Fatal("wheel invoked expansion")
					}
					if a.diffUIState(p).HeaderError != "" {
						t.Fatal("unexpected backend")
					}
				})
			}
		}
	}
}

func TestDynamicDiffOneLineGapRestores(t *testing.T) {
	a, _, p := operationFixture(t)
	var lines []string
	for i := 0; i < 5; i++ {
		if i == 1 || i == 3 {
			lines = append(lines, "-old", "+new")
		} else {
			lines = append(lines, " same")
		}
	}
	full := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 5, NewStart: 1, NewLines: 5, Lines: lines}}}
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{}})
	setBodyFullPatchFixture(p, full)
	p.fileBody = p.fileBody.WithHeaders(&filecontent.DiffHeaders{})
	if r := a.invokeDiffReading(p, "diff.context", "test", cmdexec.Args{Context: "0"}); r.Status != "completed" {
		t.Fatal(r)
	}
	if got := bodyDiffViewForTest(t, a, p).Visible; len(got) != 2 || got[0].Header("") != "@@ -2 +2 @@" {
		t.Fatal(got)
	}
	if result := a.invokeDiffReading(p, "diff.expand", "test", cmdexec.Args{Region: "2", Direction: "all"}); result.Status != "completed" {
		t.Fatal("missing single-line gap", result)
	}
	saved := p.fileBodyReadingValue().Diff
	d := &stdreader.DiffState{DynamicHunks: true, DiffState: editor.DiffState{ContextLines: -1}}
	d.SetFullPatch(full)
	d.RestoreReading(saved)
	if got := d.VisibleHunks(); len(got) != 1 || got[0].OldStart != 1 || got[0].OldEnd != 4 {
		t.Fatal(got, saved)
	}
}

func TestReservedDriverNameNoLongerDisablesExpansion(t *testing.T) {
	a, p, wait := readingFixture(t)
	if err := os.WriteFile(filepath.Join(p.repo.Path, ".gitattributes"), []byte("*.md diff=set\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "-C", p.repo.Path, "config", "diff.set.xfuncname", "^(special .*)").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	p.fileBody = p.fileBody.WithFull(true)
	p.fileBody = p.fileBody.WithContext("full", p.fileBody.Full())
	readRun(t, a, wait, "page.refresh", cmdexec.Args{})
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "README.md"})
	if p.fileBody.Headers() == nil || !p.bodyDocumentValue().Values().FullPatch {
		t.Fatal("driver inspection still blocked expansion")
	}
	if len(bodyDiffViewForTest(t, a, p).Headers) == 0 {
		t.Fatal("original Git headers lost")
	}
	readRun(t, a, wait, "diff.context", cmdexec.Args{Context: "0"})
	readRun(t, a, wait, "diff.expand", cmdexec.Args{Direction: "all"})
	state := a.diffUIState(p)
	if state.Fallback != "" || state.HeaderLoading || state.HeaderError != "" || !state.Expanded {
		t.Fatal(state)
	}
}

func TestDynamicDiffEmptySidesUseGitCoordinates(t *testing.T) {
	for _, added := range []bool{true, false} {
		h := editor.PatchHunk{OldStart: 0, OldLines: 0, NewStart: 1, NewLines: 2, Lines: []string{"+one", "+two"}}
		want := "@@ -0,0 +1,2 @@"
		if !added {
			h = editor.PatchHunk{OldStart: 1, OldLines: 2, NewStart: 0, NewLines: 0, Lines: []string{"-one", "-two"}}
			want = "@@ -1,2 +0,0 @@"
		}
		for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
			d := &stdreader.DiffState{DynamicHunks: true, DiffState: editor.DiffState{Layout: layout}}
			d.SetFullPatch(editor.FilePatch{Hunks: []editor.PatchHunk{h}})
			if hs := d.VisibleHunks(); len(hs) != 1 || hs[0].Header("") != want {
				t.Fatal(added, layout, hs)
			}
			tt := ui.NewTester(func(c *ui.Context) { stdreader.DiffView(c, d).Fill() }, 800, 200)
			if _, ok := tt.Find(want); !ok {
				t.Fatal("empty-side header missing", want)
			}
		}
	}
}
