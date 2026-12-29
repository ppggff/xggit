package navigator

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

type item = Candidate[int, int]
type panel = Model[int, int]

func original(s string) string  { return s }
func stringOf(s string) *string { return &s }
func TestOpeningAndPresentationKeepRequestedIdentityAndLifetime(t *testing.T) {
	ctx := Context[int]{Owner: 7, Common: "repo", Worktree: "dir"}
	var loads []bool
	load := func(all bool) Source[int, int] {
		loads = append(loads, all)
		return Snapshot([]item{
			{Kind: "branch", ID: "a", Title: "topic", Default: true, Current: true},
			{Kind: "branch", ID: "b", Title: "work", Default: true},
			{Kind: "branch", ID: "c", Title: "unavailable", Default: true, Disabled: "busy"},
		}, CommitSource[int, int]{})
	}
	token := func() string { return "latest" }
	var n panel
	prepare := func(req Request) Change[int, int] {
		t.Helper()
		got, err := n.Prepare(req, token, ctx, original, load)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	fails := func(req Request, reason string) {
		t.Helper()
		_, err := n.Prepare(req, token, ctx, original, load)
		if err == nil || err.Error() != reason {
			t.Fatal(req, err)
		}
	}
	fails(Request{Input: Input{ProjectionToken: "old"}}, "请先打开快速跳转")
	opened := prepare(Request{Open: true})
	if opened.Kind != "panel.opened" || !opened.Applies || opened.Before.Visible || !opened.After.Visible || opened.After.Selected != "b" || !opened.After.FocusRequested || opened.After.Count != 3 || !slices.Equal(loads, []bool{false}) || n.Open() {
		t.Fatal(opened, loads)
	}
	n = opened.Next
	if n.InputSession() != 1 || n.Context() != 7 || n.Revision() != 1 || n.FocusSerial() != 1 || n.ReadingVersion() != 2 || n.RevealIndex() != 1 || n.Row() != 1 || n.Total() != 3 || n.Category() != "全部" || n.Query() != "" || !n.Focus() {
		t.Fatal(n)
	}
	if v := prepare(Request{Open: true}); v.Applies || v.Kind != "navigator.focus.requested" {
		t.Fatal("focus was already pending", v)
	}
	pos := stdwidgets.ListPosition{Row: 2, Offset: 4}
	if !n.Presented(pos, n.FocusSerial()+1).Focus() || !n.Presented(pos, 0).Focus() {
		t.Fatal("stale report consumed focus")
	}
	n = n.Presented(pos, n.FocusSerial())
	if n.Focus() || n.Position() != pos {
		t.Fatal(n)
	}
	if v := prepare(Request{Open: true}); !v.Applies || v.Next.FocusSerial() != 2 || !v.Next.Focus() || v.Next.InputSession() != 1 {
		t.Fatal(v)
	}
	fails(Request{}, "请提供跳转输入或类型")
	fails(Request{Input: Input{Category: "other"}}, "跳转类型无效")
	fails(Request{Input: Input{ProjectionToken: "old"}}, "跳转候选已变化，请重新查询")
	for _, r := range []Request{{Select: true, Target: "b", Direction: "next"}, {Select: true}, {Select: true, Direction: "bad"}} {
		fails(r, "请选择目标或方向")
	}
	for _, id := range []string{"c", "missing"} {
		fails(Request{Select: true, Target: id}, "跳转候选不可用")
	}
	move := prepare(Request{Select: true, Direction: "next"})
	if move.Kind != "navigator.selection.applied" || !move.Applies || move.Next.EffectiveSelection() != "a" || move.Next.RevealIndex() != 0 || move.Next.Revision() != 2 || move.Next.RevealSerial() != n.RevealSerial()+1 || move.Next.Position() != pos || n.SelectedID() != "b" {
		t.Fatal(move)
	}
	n = move.Next
	if prev := prepare(Request{Select: true, Direction: "previous"}); prev.Next.SelectedID() != "b" {
		t.Fatal(prev)
	}
	if direct := prepare(Request{Select: true, Target: "b"}); direct.Next.SelectedID() != "b" || direct.Next.RevealSerial() != n.RevealSerial() {
		t.Fatal(direct)
	}
	if same := prepare(Request{Select: true, Target: "a"}); same.Applies {
		t.Fatal(same)
	}
	change := prepare(Request{Input: Input{Query: stringOf("work"), Category: "branches", ProjectionToken: "latest"}})
	if !change.Applies || change.Kind != "navigator.input.applied" || change.Before.Selected != "a" || change.After.Selected != "b" || change.After.Category != "branches" || change.Next.Count() != 1 || change.Next.RevealIndex() != 0 || change.Next.Position() != (stdwidgets.ListPosition{}) || !slices.Equal(loads, []bool{false, true}) {
		t.Fatal(change, loads)
	}
	n = change.Next
	if v := prepare(Request{Input: Input{Query: stringOf("work")}}); v.Applies || len(loads) != 2 || !n.SourceIncludesCommits() {
		t.Fatal("unchanged query redid work")
	}
	m := n.Match(0)
	m.Highlight[0] = 99
	rows := n.Matches()
	rows[0].Item.ID = "forged"
	rows[0].Highlight[0] = 86
	if n.Candidate(0).ID != "b" || n.Match(0).Highlight[0] != 0 {
		t.Fatal("borrowed display data")
	}
	n = n.Failed("changed")
	if !n.Dirty() || n.Err() != "changed" {
		t.Fatal(n)
	}
	if v := prepare(Request{Input: Input{Query: stringOf("work")}}); !v.Applies || v.Next.Dirty() || v.Next.Err() != "" || len(loads) != 3 {
		t.Fatal(v, loads)
	}
	saved := n.WithSelection("missing").Save()
	restored := panel{}.Restored(saved, 9)
	if restored.Save() != saved || restored.InputSession() != 1 || !restored.Dirty() || restored.Focus() || restored.Count() != 0 || restored.Context() != 9 {
		t.Fatal(restored)
	}
	shown := restored.Presentation(ctx, original, load)
	if shown.EffectiveSelection() != "b" || shown.SelectedID() != "missing" || shown.Save() != saved || !shown.HasSourceHead() {
		t.Fatal("paint replaced a user selection", shown)
	}
	again := shown.Presentation(ctx, original, load)
	if again.ReadingVersion() != shown.ReadingVersion() || again.RevealSerial() != shown.RevealSerial() {
		t.Fatal("stable list moved")
	}
	rebound := again.Rebound(11)
	if rebound.Context() != 11 || rebound.InputSession() != again.InputSession() || !rebound.Dirty() || rebound.Matches() != nil || rebound.Revision() != again.Revision()+1 {
		t.Fatal(rebound)
	}
	closed := shown.Closed().Presentation(ctx, original, load)
	if closed.Open() || closed.Context() != 0 || closed.Query() != "work" || closed.Source().Rows() != nil || closed.HasSourceHead() || closed.SourceIncludesCommits() || closed.Source().Commits().Present() || closed.EffectiveSelection() != "" || closed.Revision() != shown.Revision()+1 {
		t.Fatal("closed model retained data", closed)
	}
	if v := panelFromEmpty(); v.Open() || v.Context() != 0 || v.Category() != "全部" {
		t.Fatal(v)
	}
}
func panelFromEmpty() panel { return panel{}.Restored(SavedPanel{}, 13) }

func TestRankBoundedSearchAndUnmatchedActions(t *testing.T) {
	ctx := Context[int]{Owner: 1, Common: "common", Worktree: "tree"}
	var rows []item
	for i := 0; i < 62; i++ {
		rows = append(rows, item{ID: fmt.Sprint(i), Kind: "commit", Title: "abcdef0 work", Target: fmt.Sprintf("%040x", i), Rank: i, Recent: i < 9, Star: i < 14})
	}
	model := func(q, category string) panel {
		return New[int, int](1, q, category).WithSource(Snapshot(rows, CommitSource[int, int]{}), true).Refresh(ctx, original)
	}
	if n := model("", "全部"); n.Count() != 10 || n.Total() != 10 {
		t.Fatal("default quota", n.Count())
	}
	if n := model("", "最近"); n.Count() != 9 {
		t.Fatal(n.Count())
	}
	if n := model("", "收藏"); n.Count() != 14 {
		t.Fatal(n.Count())
	}
	if n := model("abcd", "提交"); n.Count() != 50 || n.Total() != 62 {
		t.Fatal(n.Count(), n.Total())
	}
	hash := model("abcdef0", "提交")
	if hash.Count() != 50 || hash.Total() != 64 || hash.Candidate(1).Kind != "version-files" || hash.Candidate(1).Target != "abcdef0" || hash.Candidate(1).Owner != 1 {
		t.Fatal(hash.Count(), hash.Total())
	}
	if n := model("none here", "全部"); n.Total() != 2 || n.Candidate(0).Kind != "command" || n.Candidate(0).Owner != 1 {
		t.Fatal(n)
	}
	if n := model("work", "命令"); n.Count() != 0 || n.Row() != -1 || n.SelectedID() != "" {
		t.Fatal("hidden hit did not suppress fallback")
	}
	if n := model(">missing", "全部"); n.Count() != 0 {
		t.Fatal("explicit commands offered fallback")
	}
	if n := model("unknown", "标签"); n.Count() != 0 {
		t.Fatal(n)
	}
	if n := model("unknown", "命令"); n.Count() != 2 {
		t.Fatal(n)
	}
	if got := Suggestions([]item{{Kind: "commit", Target: "ABCDEF0"}}, "ABCDEF0", ctx, original); got != nil {
		t.Fatal("duplicate commit", got)
	}
	for _, q := range []string{"", "  ", ">abc", " >abc"} {
		if got := Suggestions([]item(nil), q, ctx, original); got != nil {
			t.Fatal(q, got)
		}
	}
	if got := Suggestions([]item(nil), "none", Context[int]{}, original); got != nil {
		t.Fatal(got)
	}
	if Hash("  Abc1234 ") != "Abc1234" || Hash("abc123") != "" || Hash(strings.Repeat("a", 65)) != "" || Hash("123456g") != "" || !IsHash(strings.Repeat("F", 64)) {
		t.Fatal("hash length or case")
	}
	if CategoryID("unknown") != "all" || CategoryID("收藏") != "favorites" || !ShowsKind("全部", "") || ShowsKind("收藏", " > abc") || ShowsKind("提交", "") || Icon("repo") != "folder" || Icon("page") != "worktree" || Icon("command") != "run" || Icon("blame") != "file" || Icon("branch") != "branch" {
		t.Fatal("presentation")
	}
	cats, ids, kinds := Categories(), CategoryIDs(), Kinds()
	cats[0], ids[0], kinds["repo"] = "x", "x", "x"
	if KindLabel("repo") != "仓库" || Categories()[0] != "全部" || CategoryIDs()[0] != "all" {
		t.Fatal("leaked lookup table")
	}
}

func TestSourcePublicationAndCompactSnapshots(t *testing.T) {
	b := NewBuilder[int, int](10)
	v := item{Kind: "page", Owner: 1, Page: 2, Common: "repo", Worktree: "work", Title: "kept"}
	v.ID = v.Key("other", "tab")
	b.Add(v)
	b.Add(item{ID: v.ID, Kind: "page", Page: 2, Recent: true, Rank: 8, Star: true, Default: true, Target: "captured", Path: "a", SourceID: "other", Title: "new"})
	b.BeginCommits(1, "repo", "work", "source", "project · ", 7, 50)
	c := gitread.Commit{OID: "abcdef012345", Message: "subject\n\nprivate contents", Author: "name"}
	b.AddCommit(c.OID, c.Subject(), c.Author, len(c.Message))
	source := b.Publish()
	c.Message = "new body"
	if source.Len() != 1 || source.Commits().Len() != 1 {
		t.Fatal(source)
	}
	merged := source.At(0)
	if merged.Title != "kept" || !merged.Default || !merged.Recent || !merged.Star || merged.SourceID != "other" || merged.Target != "captured" || merged.Path != "a" || merged.Rank != 8 {
		t.Fatal(merged)
	}
	rows := source.Rows()
	rows[0].Title = "changed"
	if source.At(0).Title != "kept" {
		t.Fatal("lent source slice")
	}
	if got := source.Commits().At(0); got.ID != ID("repo", "work", "commit", c.OID, "", "") || got.Title != "abcdef0 subject" || got.Detail != "project · "+c.OID+" · name" || got.SourceID != "source" {
		t.Fatal(got)
	}
	ctx := Context[int]{Owner: 1, Common: "repo", Worktree: "work"}
	for _, test := range []struct {
		query, category string
		count           int
	}{{"subject", "命令", 0}, {"subject", "全部", 1}, {"abcdef012345", "提交", 2}, {"unknown", "命令", 2}, {">subject", "命令", 0}} {
		n := New[int, int](1, test.query, test.category).WithSource(source, true).Refresh(ctx, original)
		if n.Count() != test.count {
			t.Fatal(test, n.Count())
		}
	}
	for _, v := range []item{{Kind: "repo", Owner: 1, Common: "repo"}, {Kind: "repo", Target: "repo"}} {
		if v.Key("", "") != ID("repo", "repo") {
			t.Fatal(v)
		}
	}
	if (item{RecentID: "recent"}).Key("", "") != ID("recent-page", "recent") {
		t.Fatal("recent key")
	}
	if CommandName("history.undo") != "undo" || CommandName("user.command") != "user.command" {
		t.Fatal("lost command meaning")
	}
	empty := b.Publish()
	if empty.Commits().Present() || empty.Rows() != nil {
		t.Fatal("builder retained published storage")
	}
}

type inputHost struct {
	featuretest.Host
	last  Request
	visit []string
	step  int
}

var reached = errors.New("reached host")

func (h *inputHost) Panel(r Request) (feature.Intent[Host], error) { h.last = r; return nil, reached }
func (h *inputHost) Visit(c, r, target string) (feature.Intent[Host], error) {
	h.visit = []string{c, r, target}
	return nil, reached
}
func (h *inputHost) CanStep(delta int) bool { return delta == h.step }

func TestCommandsPreserveAdmissionAndArguments(t *testing.T) {
	f := Feature()
	h := new(inputHost)
	if f.Name != "navigator" || len(f.States) != 1 || len(f.Parts) != 1 || len(f.Commands) != 6 || len(f.Rules) != 2 {
		t.Fatal("incomplete registration")
	}
	for i, r := range f.Rules {
		h.step = 0
		want := []string{"没有可返回的位置", "没有可前进的位置"}[i]
		if got := r.Unavailable(h, feature.Question{}); got != want {
			t.Fatal(got)
		}
		h.step = 2*i - 1
		if r.Unavailable(h, feature.Question{}) != "" {
			t.Fatal(r.ID)
		}
	}
	for _, c := range f.Commands {
		d := c.Definition()
		raw := "{}"
		switch d.ID {
		case "navigation.input":
			raw = `{"query":"","category":"tags","projectionToken":"t"}`
		case "navigation.select":
			raw = `{"target":"id","direction":"next","projectionToken":"v"}`
		case "navigation.recent.open":
			raw = `{"target":"id","repository":"r"}`
		}
		if _, err := c.Prepare(h, []byte(raw)); err != reached {
			t.Fatal(d.ID, err)
		}
		switch d.ID {
		case "navigation.open":
			if !h.last.Open {
				t.Fatal(d)
			}
		case "navigation.input":
			if h.last.Query == nil || *h.last.Query != "" || h.last.Category != "tags" || h.last.ProjectionToken != "t" {
				t.Fatal(h.last)
			}
		case "navigation.select":
			if !h.last.Select || h.last.Target != "id" || h.last.Direction != "next" || h.last.ProjectionToken != "v" {
				t.Fatal(h.last)
			}
		case "navigation.recent.open":
			if !reflect.DeepEqual(h.visit, []string{d.ID, "r", "id"}) {
				t.Fatal(h.visit)
			}
		default:
			if !reflect.DeepEqual(h.visit, []string{d.ID, "", ""}) {
				t.Fatal(h.visit)
			}
		}
		read := d.ID == "navigation.back" || d.ID == "navigation.forward" || d.ID == "navigation.recent.open"
		if read != d.Async || read != d.Candidate || read != (d.State == feature.StateWorkspace) {
			t.Fatal(d)
		}
		if _, err := c.Prepare(h, []byte(`{"another":true}`)); err == nil || err == reached {
			t.Fatal(d.ID, "unrecognized argument")
		}
	}
}

func TestOpeningRefreshAndSelectionHaveIndependentRevisions(t *testing.T) {
	ctx := Context[int]{Owner: 3}
	tok := func() string { return "current" }
	rows := []item{{ID: "1", Kind: "branch", Title: "same", Default: true}, {ID: "2", Kind: "branch", Title: "same", Default: true}, {ID: "3", Kind: "branch", Title: "same", Default: true}}
	load := func(bool) Source[int, int] { return Snapshot(rows, CommitSource[int, int]{}) }
	n := New[int, int](3, "", "全部").WithOpen(true).WithDirty(false).WithSource(load(false), false).Refresh(ctx, original)
	if !n.Open() || n.Dirty() || n.SelectedID() != "1" || n.RevealSerial() != 1 {
		t.Fatal(n)
	}
	n.inputSession, n.revision, n.focus, n.focusSerial, n.readingVersion, n.revealSerial = 9, 12, true, 47, 31, 64
	n.position = stdwidgets.ListPosition{Row: 1, Offset: 2}
	selectRow := func(n panel, direction string) panel {
		t.Helper()
		change, err := n.Prepare(Request{Select: true, Direction: direction}, tok, ctx, original, load)
		if err != nil {
			t.Fatal(err)
		}
		return change.Next
	}
	two := selectRow(n, "next")
	if two.Row() != 1 || selectRow(two, "previous").Row() != 0 || selectRow(two, "next").Row() != 2 || selectRow(n, "previous").Row() != 2 {
		t.Fatal("movement ignored direction or starting row")
	}
	restored := two.Restored(two.Save(), 4)
	if restored.Focus() || restored.FocusSerial() != 48 || restored.ReadingVersion() != 32 || restored.Revision() != 14 || restored.InputSession() != 10 || restored.Context() != 4 {
		t.Fatal(restored)
	}
	rebound := restored.Presentation(ctx, original, load)
	if rebound.Row() != 1 || rebound.EffectiveSelection() != "2" || rebound.RevealSerial() != two.RevealSerial() || rebound.Position() != (stdwidgets.ListPosition{}) {
		t.Fatal("reprojection did not retain visible selection", rebound)
	}
	for _, args := range []Input{{Category: "branches"}, {Query: stringOf("same")}} {
		v, err := two.Prepare(Request{Input: args}, tok, ctx, original, load)
		if err != nil || !v.Applies || v.Next.Row() != 0 || v.Next.InputSession() != 9 || v.Next.Revision() != 14 || v.Next.ReadingVersion() != 32 || v.Next.RevealSerial() != 66 || v.Next.RevealIndex() != 0 || v.Next.FocusSerial() != 47 || !v.Next.Focus() || v.Next.Position() != (stdwidgets.ListPosition{}) {
			t.Fatal(v, err)
		}
	}
	none := n.WithSource(Source[int, int]{}, true)
	if none.Matches() != nil {
		t.Fatal("stale results retained")
	}
	empty := none.Refresh(ctx, original)
	if empty.SelectedID() != "" || empty.Row() != -1 || empty.EffectiveSelection() != "" {
		t.Fatal(empty)
	}
	if _, err := empty.Prepare(Request{Select: true, Direction: "next"}, tok, ctx, original, load); err == nil {
		t.Fatal("empty list accepted movement")
	}
	for _, candidate := range []item{{ID: "current", Current: true, Default: true}, {ID: "disabled", Disabled: "busy", Default: true}} {
		disabled := n.WithSource(Snapshot([]item{candidate}, CommitSource[int, int]{}), false).Refresh(ctx, original)
		if disabled.SelectedID() != candidate.ID || disabled.Row() != 0 {
			t.Fatal("fallback lost", disabled)
		}
		if candidate.Disabled != "" {
			if _, err := disabled.Prepare(Request{Select: true, Direction: "previous"}, tok, ctx, original, load); err == nil {
				t.Fatal("disabled list selected")
			}
		}
	}
	for _, tc := range []struct {
		query, category string
		want            bool
	}{{" > hello", "全部", false}, {" > abcdef1", "提交", false}, {"", "提交", true}, {"", "全部", false}, {"needle", "分支", true}} {
		got := !tc.want
		m := New[int, int](1, tc.query, tc.category).Capture(func(need bool) Source[int, int] { got = need; return Source[int, int]{} })
		if got != tc.want || m.SourceIncludesCommits() != tc.want {
			t.Fatal(tc)
		}
	}
}

func TestRankUsesStableTiesQuotaCutoffAndDetachedHighlights(t *testing.T) {
	var rows []item
	for i := 60; i >= 0; i-- {
		rows = append(rows, item{ID: fmt.Sprintf("%03d", i), Kind: "branch", Title: "prefix abc abc", Default: true})
	}
	rows = append(rows, item{ID: "late", Title: "abc", Kind: "branch", Default: true})
	matches, count := Rank(rows, " abc ab ", "")
	if len(matches) != 50 || count != 62 || matches[0].Item.ID != "late" || matches[1].Item.ID != "000" || matches[49].Item.ID != "048" || matches[0].Score <= matches[1].Score || !slices.Equal(matches[0].Highlight, []int{0, 1, 2}) {
		t.Fatal(count, matches[0], matches[1], matches[49])
	}
	if rows[0].ID != "060" {
		t.Fatal("sorted original metadata")
	}
	in := []item{{ID: "d", Title: "same", Disabled: "offline"}, {ID: "p", Title: "same"}, {ID: "r", Title: "same", Recent: true}, {ID: "s", Title: "same", Star: true}, {ID: "b", Title: "same", Star: true, Recent: true}, {ID: "other", Title: "other", Keywords: "same"}}
	ranked, _ := Rank(in, "same", "全部")
	for i, id := range []string{"b", "r", "s", "p", "other", "d"} {
		if ranked[i].Item.ID != id {
			t.Fatal(i, ranked[i])
		}
	}
	normal := ranked[3].Score
	if ranked[0].Score != normal+30 || ranked[1].Score != normal+20 || ranked[2].Score != normal+10 || ranked[5].Score != normal-100000000 || ranked[4].Score <= 0 || ranked[4].Score > 300000 || len(ranked[4].Highlight) != 0 {
		t.Fatal(ranked)
	}
	out, _ := Rank([]item{{ID: "a", Title: "work", Kind: "command"}, {ID: "b", Title: "work", Kind: "page"}}, "  > work", "页面")
	if len(out) != 1 || out[0].Item.ID != "a" {
		t.Fatal(out)
	}
	mixed, _ := Rank([]item{{ID: "x", Title: "abc def", Detail: "note"}}, "def note abc", "全部")
	if len(mixed) != 1 || !slices.Equal(mixed[0].Highlight, []int{0, 1, 2, 4, 5, 6}) {
		t.Fatal(mixed)
	}
	empty, _ := Rank([]item{{ID: "x", Title: "hidden"}}, "", "全部")
	if len(empty) != 0 {
		t.Fatal("non-default choice in discovery")
	}
}

func TestRankCompactRowsRetainFullKeysAndChoiceBoundaries(t *testing.T) {
	b := NewBuilder[int, int](0)
	b.BeginCommits(3, "repo", "tree", "source", "prefix · ", 7, 60)
	var all []item
	for i := 59; i >= 0; i-- {
		b.AddCommit(fmt.Sprintf("%040x", i), "release", "person", len("release"))
	}
	source := b.Publish()
	for i := range source.Commits().Len() {
		all = append(all, source.Commits().At(i))
	}
	for _, query := range []string{"", "release", "prefix", "abcdefa", "unknown", "person", "00000", "0000000", "0000000000000000000000000000000000000001"} {
		for _, category := range []string{"全部", "提交", "命令", "标签", ""} {
			ctx := Context[int]{Owner: 3, Common: "repo", Worktree: "tree"}
			run := func(src Source[int, int]) panel {
				return New[int, int](3, query, category).WithSource(src, true).Refresh(ctx, original)
			}
			want, got := run(Snapshot(all, CommitSource[int, int]{})), run(source)
			if got.Total() != want.Total() || got.SelectedID() != want.SelectedID() || !reflect.DeepEqual(got.Matches(), want.Matches()) {
				t.Fatal(query, category, got.Total(), want.Total())
			}
		}
	}
	empty := NewBuilder[int, int](0)
	empty.BeginCommits(3, "", "", "", "", 0, 0)
	if empty.Publish().Commits().Present() {
		t.Fatal("empty compact list retained")
	}
	for _, ctx := range []Context[int]{{}, {Owner: 3, Unavailable: true}, {Owner: 3, Common: "repo", Worktree: "tree"}} {
		n := New[int, int](ctx.Owner, "abcdef0", "全部").Refresh(ctx, original)
		if ctx.Owner == 0 && n.Count() != 0 || ctx.Unavailable && n.Count() != 1 || ctx.Owner != 0 && !ctx.Unavailable && n.Count() != 2 {
			t.Fatal(ctx, n.Count())
		}
		for i := range n.Count() {
			v := n.Candidate(i)
			if v.ID != v.Key("", "") || v.Target != "abcdef0" {
				t.Fatal(v)
			}
		}
	}
}

func TestOpeningDisplayRefreshReusesOnlyAnUnchangedSource(t *testing.T) {
	rows := []item{{Title: "first", ID: "first", Default: true}, {Title: "other", ID: "other", Default: true}}
	ctx := Context[int]{Owner: 7}
	load := func(bool) Source[int, int] { return Snapshot(rows, CommitSource[int, int]{}) }
	n := New[int, int](7, "", "全部").WithOpen(true).Capture(load).Refresh(ctx, original)
	clean := n.WithDirty(true).WithDirty(false)
	if clean.Dirty() {
		t.Fatal(clean)
	}
	if got := n.Capture(func(bool) Source[int, int] { t.Fatal("stable source reread"); return Source[int, int]{} }); got.Count() != 2 {
		t.Fatal(got)
	}
	n.selectedID = "other"
	restored := n.Restored(n.Save(), 7)
	restored.lastQuery = "different"
	restored = restored.Restored(n.Save(), 7)
	if restored.lastQuery != restored.Query() || restored.lastCategory != restored.Category() {
		t.Fatal("saved query cannot recover its selection")
	}
	n.source = slices.Clone(n.source)
	n.source[1].Title = "updated"
	next := n.Refresh(ctx, original)
	if next.Candidate(1).Title != "updated" || next.ReadingVersion() != n.ReadingVersion()+1 || next.EffectiveSelection() != "other" {
		t.Fatal(next)
	}
	next.query = "first"
	next = next.Refresh(ctx, original)
	if next.Count() != 1 || next.Candidate(0).ID != "first" || next.lastQuery != "first" {
		t.Fatal(next)
	}
	next.category = "标签"
	if got := next.Refresh(ctx, original); got.Count() != 0 || got.lastCategory != "标签" || got.RevealSerial() != next.RevealSerial() {
		t.Fatal(got)
	}
	for _, kind := range []string{"", "收藏", "最近"} {
		if !ShowsKind(kind, "") {
			t.Fatal(kind)
		}
	}
	p := item{Page: 7, Owner: 1, Common: "repo"}
	if p.Key("tree", "page") != ID("page", "repo", "tree", "page") {
		t.Fatal("unstable live identity")
	}
	for _, cat := range []string{"标签", "最近", "命令", "页面"} {
		if got := New[int, int](7, "abcdef0", cat).Refresh(ctx, original); got.Count() != 0 {
			t.Fatal("commit leaked into", cat)
		}
	}
}

func TestRefreshSkipsDisabledFallbackAndPreservesDirtyOwner(t *testing.T) {
	ctx := Context[int]{Owner: 7}
	n := New[int, int](7, "", "全部").WithOpen(true).WithSource(Snapshot([]item{
		{ID: "here", Kind: "branch", Title: "main", Current: true, Default: true},
		{ID: "blocked", Kind: "branch", Title: "topic", Disabled: "busy", Default: true},
	}, CommitSource[int, int]{}), false).Refresh(ctx, original)
	if n.Count() != 2 || n.EffectiveSelection() != "here" || n.Row() != 0 {
		t.Fatal("selected a disabled alternative to the current page", n)
	}
	dirty := n.WithDirty(true)
	if n.Dirty() || !dirty.Dirty() || dirty.WithDirty(false).Dirty() {
		t.Fatal("invalidation must affect only the returned panel")
	}
	calls := 0
	shown := dirty.Presentation(ctx, original, func(bool) Source[int, int] {
		calls++
		return Snapshot([]item{{ID: "new", Kind: "branch", Title: "updated", Default: true}}, CommitSource[int, int]{})
	})
	if calls != 1 || shown.Dirty() || shown.EffectiveSelection() != "new" || shown.SelectedID() != "here" || !dirty.Dirty() {
		t.Fatal("a refreshed view changed the requested selection", calls, shown)
	}
}

func TestCompactCommitSnapshotExposesOnlyAValue(t *testing.T) {
	b := NewBuilder[int, int](1)
	b.BeginCommits(1, "repo", "tree", "src", "title", 7, 1)
	b.AddCommit("123456789", "", "", 0)
	source := b.Publish()
	published := source.Commits()
	if !published.Present() || reflect.TypeOf(published).Kind() != reflect.Struct {
		t.Fatal("commit source can be overwritten through the returned pointer")
	}
	published = CommitSource[int, int]{}
	if published.Present() || published.Len() != 0 || source.Commits().Len() != 1 || source.Commits().At(0).Target != "123456789" {
		t.Fatal("replacing the observed handle changed its owner")
	}
}

func TestNavigatorRanksTheActualPathEvenWhenTitlesMatch(t *testing.T) {
	rows := []item{
		{Kind: "repo", ID: "unrelated", Title: "repo", Detail: "/tmp/path-q/repo"},
		{Kind: "repo", ID: "subsequence", Title: "repo", Detail: "/tmp/path-l-o-n-g/repo"},
		{Kind: "repo", ID: "exact", Title: "repo", Detail: "/tmp/long/repo"},
	}
	matches, total := Rank(rows, "long", "全部")
	if total != 2 || len(matches) != 2 || matches[0].Item.ID != "exact" || matches[1].Item.ID != "subsequence" {
		t.Fatal("directory must affect both inclusion and rank", total, matches)
	}
}
