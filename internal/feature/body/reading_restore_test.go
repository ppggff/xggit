package body

import (
	"testing"
	"xggit/internal/filecontent"
	"xggit/internal/markdownview"
	"xggit/internal/pagekind"
	"xggit/internal/stdreader"
)

func TestCheckpointTargetKeepsCaptureAndInstallConditionsDistinct(t *testing.T) {
	site := CheckpointTarget{Path: "p", Revision: "abc", Mode: 1}
	if !site.MayCapture(site) || !site.MayRestore(site) {
		t.Fatal(site)
	}
	unknown := site
	unknown.Revision = ""
	if !site.MayCapture(unknown) || site.MayRestore(unknown) || !unknown.MayRestore(site) {
		t.Fatal("unknown revision")
	}
	for _, change := range []func(*CheckpointTarget){
		func(v *CheckpointTarget) { v.Path = "other" },
		func(v *CheckpointTarget) { v.Target.Side = 1 },
		func(v *CheckpointTarget) { v.Target.Scope = "working" },
		func(v *CheckpointTarget) { v.Mode = 2 },
		func(v *CheckpointTarget) { v.Revision = "def" },
		func(v *CheckpointTarget) { v.Target.Comparison.New = "other" },
	} {
		next := site
		change(&next)
		if site.MayRestore(next) || site.MayCapture(next) {
			t.Fatal(next)
		}
	}
	a := site
	a.Kind = pagekind.Artifact
	a.Artifact = "a"
	b := a
	b.Artifact = "b"
	if !a.MayRestore(a) || a.MayRestore(b) || a.MayRestore(site) {
		t.Fatal("mismatched artifact")
	}
}

func TestPendingReadingDetachedAndLateContextDoesNotResetTheViewport(t *testing.T) {
	pose := stdreader.ReadingState{X: 4, Y: 5, Folds: [][2]int{{1, 3}}}
	diff := stdreader.DiffReadingState{Revealed: [][2]int{{2, 7}}, Y: 6, Sides: [2]stdreader.ReadingState{pose, pose}}
	saved := SavedReading{Documents: Documents{Code: &pose, Diff: &diff, SourceDigest: "source", DiffDigest: "diff"}, Preview: Preview{ImageX: 10, Zoom: 4, MarkdownY: 9, TOCOpen: true, DiagramModes: map[string]string{"x": "source"}}}
	current := SavedReading{Preview: Preview{ImageX: 3, Zoom: 2}}
	got := current.WithPending(saved)
	got.Code.Folds[0][0] = 9
	got.Diff.Sides[0].Folds[0][0] = 8
	got.Diff.Revealed[0][0] = 6
	got.DiagramModes["x"] = "other"
	if pose.Folds[0][0] != 1 || diff.Revealed[0][0] != 2 || saved.DiagramModes["x"] != "source" || got.Zoom != 2 || got.ImageX != 3 || !got.TOCOpen {
		t.Fatal(got)
	}
	clear := got.WithoutFile()
	if clear.Code != nil || clear.SourceDigest != "" || clear.TOCOpen || clear.MarkdownY != 0 || clear.ImageX != 0 || clear.Zoom != 2 {
		t.Fatal(clear)
	}
	if New().RestoredContext(Saved{}, &diff) != &diff {
		t.Fatal("no explicit context")
	}
	full := State{context: "full"}
	adjusted := full.RestoredContext(Saved{DiffContext: "3"}, &diff)
	if adjusted == &diff || !adjusted.ExpandUnchanged || diff.ExpandUnchanged || adjusted.Y != 6 || full.RestoredContext(full.Save(), &diff) != &diff {
		t.Fatal(adjusted)
	}
}
func TestOutlineUsesCurrentComponentAndSourceIdentity(t *testing.T) {
	raw := Preview{MarkdownY: 2, TOCFilter: "typed"}
	native := markdownview.Reading{Version: 5, X: 4, Y: 9}
	v := SavedReading{}.WithOutline(raw, 34, 5, "34", native, true)
	for _, old := range []SavedReading{v.WithOutline(raw, 34, 6, "34", native, true), v.WithOutline(raw, 34, 5, "3", native, true), v.WithOutline(raw, 34, 5, "34", native, false)} {
		if old.MarkdownY != 2 {
			t.Fatal(old)
		}
	}
	v.SourceDigest = "old"
	state := New().WithModel(textModel(t)).WithOutline(NewOutline(&filecontent.Outline{}, 34))
	site := CheckpointTarget{Revision: "WORKTREE"}
	stale, _ := state.RestoredReading(v, site, site, RestoreView{SourceDigest: "new", LiveViewport: false, Surface: "source"}, Viewport{})
	live, _ := state.RestoredReading(v, site, site, RestoreView{SourceDigest: "new", LiveViewport: true, Surface: "source"}, Viewport{})
	same, _ := state.RestoredReading(v, site, site, RestoreView{SourceDigest: "old", LiveViewport: false, Surface: "source"}, Viewport{})
	if stale.Preview().MarkdownY != 0 || live.Preview().MarkdownY != 9 || same.Preview().MarkdownY != 9 || stale.Preview().TOCFilter != "typed" {
		t.Fatal("viewport policy")
	}
	if !state.RestorablePreview(0, "a", false) || !state.RestorablePreview(1, "a", false) || !state.RestorablePreview(2, "p.md", true) || state.RestorablePreview(3, "p.md", true) {
		t.Fatal("preview admission")
	}
}
