package detail

import (
	"math"
	"strings"
	"testing"
	"time"

	"xggit/internal/detailui"
	"xggit/internal/detailview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

func TestDetailFrameControlsUseShownCommitAndLivePanel(t *testing.T) {
	id, old := strings.Repeat("f", 40), strings.Repeat("a", 40)
	co := gitread.Commit{OID: id, Parents: []string{old, strings.Repeat("b", 40)}, Author: "A", Message: "Title\nbody match", Time: 123}.WithIdentity(gitread.CommitIdentity{Email: "e", Committer: "A", CommitterEmail: "e", CommitTime: 123})
	text := func(s string) string { return s }
	swap := func() bool { return false }
	registered, parents, queries := 0, 0, 0
	b := Frame{
		Live:  LiveDetail{Kind: pagekind.History, SwapBlocked: swap, Notes: true},
		Shown: DisplayedDetail{Kind: pagekind.History, Commit: co, SwapBlocked: swap},
		Text:  text, Short: text, ScopeLabel: text, Parts: []string{"all", "staged", "unstaged", "untracked"}, HashLength: 7, Worktree: "repo", TextFormat: CommitText{Text: text, Source: func() (gitread.Query, workspacesnapshot.AppListFind) {
			queries++
			return gitread.Query{Kind: "提交信息", Text: "match"}, workspacesnapshot.AppListFind{Enabled: true, Query: "body"}
		}},
	}
	mount := Mount{MainPage: func() string { return "main" },
		RegisterComments: func() { registered++ }, Comments: func() (bool, bool) { return false, true },
		Control: func(label, icon, command string, args ControlInput, disabled bool) detailview.Control {
			if command == "history.locate" {
				parents++
				if args.Page != "main" || args.Worktree != "repo" {
					t.Fatal(args)
				}
			}
			return detailview.Control{Key: command, Label: label, Disabled: disabled}
		},
	}
	draw := func() detailview.Snapshot {
		w, v := b.Project(mount, detailview.Workspace{}, detailview.Values{}, true)
		if w.CommentsOpen != v.Values().CommentsOpen {
			t.Fatal("pane mismatch")
		}
		return v
	}
	snap := draw()
	v := snap.Values()
	if !v.CommentsFit || registered != 1 || parents != 2 || v.Info.Tooltip != "提交正文有命中，展开查看" || len(snap.Parents()) != 2 || len(snap.Menu("parent")) != 2 || len(snap.Choices("mode")) != 2 {
		t.Fatal(registered, parents, v.Info.Tooltip)
	}
	b.Live.State = b.Live.State.WithInfo(true).WithFocused(true)
	b.Live.Kind, b.Shown.Kind = pagekind.Compare, pagekind.Compare
	b.Live.Explicit, b.Shown.Explicit, b.Live.Metadata = true, true, true
	b.Live.QueryKind = "提交者"
	b.Shown.Comparison = gitread.Comparison{Old: old, New: id}
	b.Shown.Pair = func() [2]gitread.Commit { return [2]gitread.Commit{{}, co} }
	v = draw().Values()
	if v.Compared[0].Subject != "提交信息暂不可用" || v.ComparedInfo[1].Info.Committer != nil || v.Swap.Label != "↔" || queries != 1 {
		t.Fatal(v.Compared[0], queries)
	}
	b.Live.Kind, b.Shown.Kind = pagekind.Working, pagekind.Working
	b.Shown.Explicit = false
	b.Shown.Scope, b.Shown.Counts = "staged", map[string]int{"staged": 3}
	snap = draw()
	if got := snap.Choices("working"); len(got) != 5 || !got[0].Selected || got[0].Count != "3" || len(snap.Menu("working-overflow")) == 0 {
		t.Fatal(got)
	}
	b.Shown.Kind = pagekind.Stash
	b.Shown.State = b.Shown.State.WithParts(make([]gitread.Comparison, 4)).WithPart(2)
	b.Shown.Selected = 3
	if snap = draw(); len(snap.Choices("stash")) != 4 || snap.Text("empty") != "" {
		t.Fatal("stash")
	}
}

func TestDetailFrameDelayAndEmptyChanges(t *testing.T) {
	noop := func(x string) string { return x }
	b := Frame{Text: noop, Short: noop, Live: LiveDetail{Kind: pagekind.Revision, Notice: "notice", Pending: true, Restoring: true, RestorePath: "repo", OID: "a"}, Shown: DisplayedDetail{Kind: pagekind.History}}
	var w detailview.Workspace
	b.workspace(&w)
	if w.Notice != "notice" || w.RestorePath != "恢复页面：repo" {
		t.Fatal(w)
	}
	var mount Mount
	draw := func() detailview.Values { var v detailview.Values; b.describe(mount, &v); return v }
	if v := draw(); v.BodyPlaceholder == "" || !v.Disabled {
		t.Fatal(v)
	}
	b.Live.Busy, b.Shown.Loading, b.Shown.Previous = true, true, true
	if v := draw(); v.PendingLabel != "" || !v.Frozen {
		t.Fatal(v)
	}
	b.Live.Started = time.Now().Add(time.Hour)
	delay := time.Duration(0)
	mount.After = func(d time.Duration) { delay = d }
	if v := draw(); v.PendingLabel != "" || delay <= 0 {
		t.Fatal(v)
	}
	b.Live.Started = time.Now().Add(-time.Hour)
	if v := draw(); !strings.Contains(v.PendingLabel, "a") {
		t.Fatal(v)
	}
	b.Live.Explicit = true
	b.Live.Comparison = gitread.Comparison{Old: "old", New: "new"}
	if v := draw(); !strings.Contains(v.PendingLabel, "old → new") {
		t.Fatal(v)
	}
	b.Live = LiveDetail{Kind: pagekind.Working, State: State{}.WithHidden(true).WithInfo(true)}
	b.Shown = DisplayedDetail{Kind: pagekind.History, Commit: gitread.Commit{OID: "old"}, Selected: 1, State: State{}.WithNotice("此范围没有文件改动")}
	if v := draw(); v.EmptyChanges != "此提交没有文件变更" || !v.ListOnly || v.InfoOpen {
		t.Fatal(v)
	}
	n := 1
	if PanelAvailable(&n, true, nil) || !PanelAvailable(&n, false, func(v *int) bool { return v == &n }) {
		t.Fatal("page availability")
	}
}

func TestDetailResizeRequiresTheDisplayedCommit(t *testing.T) {
	shown := detailview.ReportTarget{InfoOpen: true, OID: "abc"}

	a := detailui.Action{Key: "resize", Panel: "commit-info", Source: "button", Size: 123.25}
	if v, scoped, err := ResizeControl(a, true, shown); err != nil || !scoped || v.Value != "123.25" || v.Page != "" || v.Repository != "" {
		t.Fatal(v, err)
	}
	if _, _, err := ResizeControl(a, false, shown); err == nil {
		t.Fatal("frozen display")
	}
	for _, s := range []float32{99, 10001, float32(math.NaN())} {
		a.Size = s
		if _, _, err := ResizeControl(a, true, shown); err == nil {
			t.Fatal(s)
		}
	}
	a.Size, a.Panel = 500, "files"
	if v, scoped, err := ResizeControl(a, false, shown); err != nil || scoped || v.Page != "" || v.Repository != "" {
		t.Fatal(err)
	}
}

func TestDetailReportsKeepWorkspaceAndDocumentScenesSeparate(t *testing.T) {
	v := detailview.Values{Scene: "detail", InfoOpen: true, OID: "commit"}
	m := detailview.New(v, nil, nil, nil, nil, nil)
	shown := m.ReportTarget()
	if shown.Scene != "detail" || shown.OID != "commit" || !shown.InfoOpen || shown.Disabled {
		t.Fatal(shown)
	}
	for _, scene := range []string{"workspace", "detail", "old"} {
		for _, token := range []string{"current", "old"} {
			report := detailui.Report{Scene: scene, Token: token}
			if AcceptReport(report, "workspace", "current", shown) != (scene != "old" && token == "current") {
				t.Fatal(report)
			}
			for _, source := range []string{"button", "menu", "other"} {
				action := detailui.Action{Scene: scene, Token: token, Source: source}
				if AcceptAction(action, "detail", "current") != (scene == "detail" && token == "current" && source != "other") {
					t.Fatal(action)
				}
			}
		}
	}
	action := detailui.Action{Key: "resize", Panel: "commit-info", Source: "button", Size: 200}
	for _, other := range []detailview.ReportTarget{{InfoOpen: true}, {OID: "commit"}, {InfoOpen: true, OID: "commit", Disabled: true}} {
		if _, _, err := ResizeControl(action, true, other); err == nil {
			t.Fatal(other)
		}
	}
	if v, scoped, err := ResizeControl(action, true, shown); err != nil || !scoped || v.Repository != "" || v.Page != "" {
		t.Fatal(v, err)
	}
}
