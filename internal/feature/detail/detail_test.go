package detail

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

type fixture struct {
	featuretest.Host
	page              Page
	guard             cmdkernel.Guard
	current           Panel
	source            Source
	request           *Transition
	before, after     Reading
	captures, layouts int
	deny              bool
}

func host() *fixture {
	return &fixture{page: Page{Window: true, Conditions: Conditions{Readable: true, HasFile: true, HasSides: true}, Position: Position{Comparison: gitread.Comparison{New: "head", Old: "base"}, Path: "a", Revision: "head", SourcePath: "a", Selection: 1}}, guard: cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "a"}, PageIncarnation: 2}}
}
func (h *fixture) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Host: h, Base: &h.Host, Feature: Feature()}
}
func (h *fixture) Place() (string, cmdkernel.Guard) { return "here", h.guard }
func (h *fixture) DetailPage() Page                 { return h.page }
func (h *fixture) CaptureDetail()                   { h.captures++ }
func (h *fixture) BeginTransition(_ *cmdexec.Execution, t *Transition, before, after Reading) bool {
	if h.deny {
		return false
	}
	h.request, h.before, h.after = t, before, after
	return true
}
func (h *fixture) SetLayout(_ *cmdexec.Execution, s State, before, after feature.PresentationSummary) bool {
	if h.deny || before != h.page.State.Layout(h.page.Preview) || after != s.Layout(h.page.Preview) {
		return false
	}
	h.page.State = s
	h.layouts++
	return true
}
func (h *fixture) MessageSource(MessageRequest) (Source, error) { return h.source, nil }
func (h *fixture) OpenMessage(_ *cmdexec.Execution, v Opening) error {
	if !v.Matches(h.guard) {
		return errors.New("wrong tab")
	}
	h.current = v.NewPanel()
	return nil
}

func TestPageAndPanelHaveIndependentRecords(t *testing.T) {
	counts := map[string]int{"staged": 3}
	parts := []gitread.Comparison{{Old: "a", New: "b"}}
	s := State{}.WithFocused(true).WithHidden(true).WithParent(2).WithParts(parts).WithPart(3).WithInfo(true).WithNotice("wait").WithCounts(counts).At(5, 8)
	counts["staged"] = 8
	parts[0].New = "c"
	s.Counts()["staged"] = 2
	s.Parts()[0].Old = "x"
	if s.Parts()[0].New != "b" || s.Parts()[0].Old != "a" || s.Counts()["staged"] != 3 {
		t.Fatal("mutable content")
	}
	shown := s.Shown()
	if shown.Focused() || !shown.Hidden() || shown.Counts() != nil || shown.Notice() != "wait" || !shown.Info() || shown.Parent() != 2 || shown.Part() != 3 || shown.X() != 5 || shown.Y() != 8 {
		t.Fatal(shown)
	}
	saved := s.Save()
	if saved != (Saved{DetailFocus: true, Parent: 2, StashPart: 3, InfoOpen: true, DetailsHidden: true}) {
		t.Fatal(saved)
	}
	restored := Restore(saved).Positioned(RestorePosition(s.Scroll().Save()))
	if restored.Save() != saved || restored.X() != 5 || restored.Y() != 8 || restored.Notice() != "" || restored.Parts() != nil || restored.Counts() != nil {
		t.Fatal(restored)
	}
	commit := gitread.Commit{OID: "a", Parents: []string{"b"}, Message: "body"}.WithIdentity(gitread.CommitIdentity{Committer: "A", CommitTime: 11})
	panel := Panel{}.WithCommit(commit).WithOpen(true).WithSession(3).At(4, 9)
	commit.Parents[0] = "mutated"
	panel.Commit().Parents[0] = "mutated"
	record := panel.Save()
	next := panel.Restored(record)
	record.MessageCommit.Parents[0] = "changed"
	if panel.Commit().Parents[0] != "b" || next.Commit().Parents[0] != "b" || !next.Open() || next.Session() != 4 || next.X() != 4 || next.Y() != 9 || next.Commit().Identity().Committer != "A" {
		t.Fatal(panel, next)
	}
	if next.Summary() != panel.Summary() || next.Summary().Key == "" || next.Summary().Commit != "a" || !next.Fact().Visible {
		t.Fatal(panel.Summary(), next.Summary())
	}
}
func TestDetailModeAndVersionReplaceOnlyTheirRequest(t *testing.T) {
	h := host()
	c := h.commands()
	c.Run(t, "detail.mode", `{"mode":"changes"}`)
	if h.request != nil {
		t.Fatal("re-read unchanged list")
	}
	c.Run(t, "detail.mode", `{"mode":"tree"}`)
	if h.request == nil || !h.request.ModeChange() || h.request.Mode() != 1 || h.request.Side() != 0 || h.after.PendingMode != "tree" || h.before.PendingMode != "" || h.page.Position.Mode != 0 {
		t.Fatal(h.request, h.after)
	}
	c.Run(t, "file.side", `{"side":"old"}`)
	if h.request.ModeChange() || h.request.Side() != 1 || h.request.Mode() != 0 || h.after.PendingSide != "old" || h.after.Side != "new" || h.page.Position.Side != 0 {
		t.Fatal(h.request, h.after)
	}
	c.Refuses(t, "file.side", `{"side":"ours"}`, "不支持")
	h.page.Position.Scope = "conflicts"
	for n, name := range []string{"worktree", "base", "ours", "theirs"} {
		if SideName("conflicts", n) != name || Sides("conflicts", "")[n] != name {
			t.Fatal(n, name)
		}
	}
	c.Run(t, "file.side", `{"side":"theirs"}`)
	if h.request.Side() != 3 || h.after.PendingSide != "theirs" {
		t.Fatal(h.request, h.after)
	}
	h.page.Window = false
	c.Refuses(t, "file.side", `{"side":"base"}`, "窗口")
	h.page.Window = true
	h.page.Conditions.Working = true
	c.Refuses(t, "detail.mode", `{"mode":"tree"}`, "工作区")
	h.page.Unavailable = "offline"
	c.Refuses(t, "detail.mode", `{"mode":"tree"}`, "offline")
	c.Refuses(t, "file.side", `{"side":"base"}`, "offline")
	c.Refuses(t, "layout.detail", `{"expanded":true}`, "offline")
}
func TestTransitionRechecksPageAndSelection(t *testing.T) {
	for _, change := range []func(*fixture){
		func(h *fixture) { h.guard.PageIncarnation++ }, func(h *fixture) { h.page.Position.Selection++ },
		func(h *fixture) { h.page.Position.Comparison.Old = "other" }, func(h *fixture) { h.page.Position.Path = "other" },
		func(h *fixture) { h.page.Position.Full = true }, func(h *fixture) { h.page.Position.Revision = "other" },
		func(h *fixture) { h.page.Position.Side = 1 }, func(h *fixture) { h.deny = true },
	} {
		h := host()
		c := h.commands()
		v, err := c.Prepare("detail.mode", `{"mode":"tree"}`)
		if err != nil {
			t.Fatal(err)
		}
		e := c.Start(t, "detail.mode", v)
		if target := ReadingFact.In(e.Kernel.Result.Target); target == nil || target.Mode != "tree" || target.Side != "new" || target.Path != "a" {
			t.Fatal(target)
		}
		change(h)
		if v.Apply(h, e) == nil || h.request != nil {
			t.Error("stale request", h.page)
		}
	}
}
func TestFocusAndMessageUseTheirOwnOwner(t *testing.T) {
	h := host()
	c := h.commands()
	h.page.State = State{}.WithHidden(true)
	c.Refuses(t, "layout.detail", `{}`, "请指定")
	if h.layouts != 0 || !h.page.State.Hidden() {
		t.Fatal("missing flag changed detail layout")
	}
	c.Run(t, "layout.detail", `{"expanded":true}`)
	c.Run(t, "layout.detail", `{"expanded":true}`)
	if h.layouts != 1 || !h.page.State.Focused() || h.page.State.Hidden() {
		t.Fatal(h.page.State, h.layouts)
	}
	h.page.Conditions.NeedsCommit = true
	c.Refuses(t, "layout.detail", `{"expanded":false}`, "选择提交")
	h.page.Conditions.Focused = true
	c.Run(t, "layout.detail", `{"expanded":false}`)
	if h.page.State.Focused() || h.page.State.Hidden() {
		t.Fatal(h.page.State)
	}
	oid := strings.Repeat("a", 40)
	h.source = Source{Panel: Panel{}.WithSession(3).At(1, 2), Guard: h.guard, Row: gitread.Commit{OID: oid, Message: "text", Parents: []string{"old"}}}
	c.Refuses(t, "message.open", `{"target":"bad"}`, "尚未读取")
	v, err := c.Prepare("message.open", `{"target":"`+oid+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	e := c.Start(t, "message.open", v)
	h.source.Row.Parents[0] = "changed"
	if v.Apply(h, e) != nil || h.current.Commit().Parents[0] != "old" || h.current.Session() != 4 || h.current.X() != 0 || h.current.Y() != 0 {
		t.Fatal(h.current)
	}
	if g := v.(*Opening).TaskGuard(9); len(g.Requests) != 1 || g.Requests[0].Generation != 9 || g.Requests[0].Lane != "auxiliary-job" {
		t.Fatal(g)
	}
	same := h.current.At(7, 8).Showing(h.current.Commit(), h.guard)
	before, after, changed := same.Targets()
	if changed || feature.PanelFact.In(before).Session != 4 || after.Revision != oid || same.NewPanel().Y() != 8 {
		t.Fatal(before, after)
	}
	e.Kernel.FinishBody(nil)
	if !reflect.DeepEqual(*v.(*Opening), Opening{}) {
		t.Fatal("terminal retained message")
	}
}
func TestDetailAdmissionPriorities(t *testing.T) {
	good := Conditions{Readable: true, HasFile: true, HasSides: true}
	for _, v := range []struct {
		conditions   Conditions
		id, contains string
	}{
		{Conditions{}, "layout.detail", "不支持"}, {Conditions{Readable: true, Restoring: true}, "detail.mode", "不支持"},
		{Conditions{Readable: true, NeedsCommit: true, Working: true}, "detail.mode", "选择提交"},
		{Conditions{Readable: true, Working: true}, "detail.mode", "暂存范围"},
		{Conditions{Readable: true, HasFile: true}, "file.side", "可切换"},
		{Conditions{Readable: true, HasSides: true}, "file.side", "可切换"},
		{Conditions{Readable: true, HasFile: true, Notice: true}, "file.view", "可查看"},
		{Conditions{Readable: true, Busy: true}, "file.select", "等待"},
		{Conditions{Readable: true, FileBusy: true, HasFile: true}, "file.view", "等待"},
	} {
		if !strings.Contains(v.conditions.Disabled(v.id), v.contains) {
			t.Error(v)
		}
	}
	good.FileBusy = true
	if good.Disabled("file.select") != "" || good.Disabled("layout.detail") != "" {
		t.Fatal(good)
	}
}
func TestReadRequestKeepsSourceAndAppliedSide(t *testing.T) {
	pair := gitread.Comparison{Old: "old", New: "new"}
	plan := Read{Mode: 1, ReadingTarget: readtarget.ReadingTarget{Comparison: pair, Side: 1}}
	tips := []string{"first"}
	r := plan.ForList(List{Tips: tips, Path: "a", Changing: true, Filter: "path", Follow: true})
	tips[0] = "changed"
	if r.Kind != Tree || r.Operation() != "load-tree" || !slices.Equal(r.ListRequest.Tips, []string{"first"}) || !r.ListRequest.Follow || r.ListRequest.FilterPath != "path" {
		t.Fatal(r)
	}
	file := gitread.File{Path: "a"}
	if next := r.ForSide(0, 0, file); next.Kind != Side || next.Mode != 0 || next.File != file || next.Side != 0 || next.Comparison != pair || !next.PreserveOnFileError || next.ListRequest.RestorePath != "a" || r.Side != 1 || r.PreserveOnFileError {
		t.Fatal(next, r)
	}
	known := TreeCache{Comparison: pair, Changes: map[string]gitread.File{"a": {Path: "a"}}}
	r = r.ForTree("key", "current", true, known)
	if !r.Whole || !r.TreeRequest.ExactPath || r.Side != 1 || r.TreeRequest.Path != "a" || r.TreeRequest.CachedChanges == nil || r.TreeRequest.Comparison == nil || *r.TreeRequest.Comparison != pair {
		t.Fatal(r)
	}
	if r.Notice(Result{}) != "当前文件在此视图中不可见" {
		t.Fatal(r.Notice(Result{}))
	}
	known.StatisticsError = "failed"
	if r.ForTree("key", "current", false, known).TreeRequest.CachedChanges != nil {
		t.Fatal("cached failed stats")
	}
	if r.Matches(nil, nil, Result{}, false) {
		t.Fatal("wrong tree")
	}
	if got := plan.ForList(List{Shallow: true}); got.Kind != Shallow || got.Comparison.Old != "old" || !strings.Contains(got.Notice(Result{}), "浅克隆") {
		t.Fatal(got)
	}
	if got := plan.ForList(List{Only: true, Filter: "a"}); got.Kind != Changes || got.Operation() != "load-commit" {
		t.Fatal(got)
	}
	repo := &gitread.Repo{Head: "new"}
	binding := gitread.NewBinding(gitread.Executor{})
	plan.Kind = Side
	plan.File = gitread.File{Path: "a"}
	result := Result{SelectedFile: plan.File, Content: &filecontent.Content{Revision: "old", Path: "a", Binding: binding, Repo: repo}}
	if !plan.Matches(repo, binding, result, true) || plan.Operation() != "select-file" {
		t.Fatal(plan, result)
	}
	invalid := result
	invalid.SelectedFile.Path = "b"
	if plan.Matches(repo, binding, invalid, true) || plan.Matches(repo, nil, result, true) {
		t.Fatal("mismatched result")
	}
	before := Reading{Side: "new", PendingSide: "old"}
	effect := plan.Effect(repo, cmdkernel.Owner{}, before, result)
	if got := ReadingFact.In(effect.After); effect.Kind != "reading.applied" || got.SourceRevision != "old" || got.Side != "old" || got.PendingSide != "" {
		t.Fatal(effect, got)
	}
	result.ContentError = errors.New("missing")
	if plan.KeepPrior(result).Status() != "content-failed" {
		t.Fatal(result)
	}
	plan.PreserveOnFileError = true
	failed := plan.KeepPrior(result)
	effect = plan.Effect(repo, cmdkernel.Owner{}, before, failed)
	if got := ReadingFact.In(effect.After); failed.Status() != "failed" || effect.Kind != "reading.failed" || got.Side != "new" || got.PendingSide != "" {
		t.Fatal(effect)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(failed.Verified(ctx, repo), context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}
