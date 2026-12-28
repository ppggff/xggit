package compare

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
	"xggit/internal/workspacesnapshot"
)

var (
	oidA, oidB, oidC = strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	empty            = strings.Repeat("e", 40)
)

func commit(oid, message string) gitread.Commit { return gitread.Commit{OID: oid, Message: message} }

// fixed is a page that was opened for the comparison of A with B, of which B is
// open with one of its files.
func fixed() Page {
	return Page{
		Fixed: true, Target: gitread.Comparison{Old: oidA, New: oidB}, EmptyTree: empty,
		Commit: commit(oidB, "second"), Path: "b.txt", OldPath: "a.txt",
		State: State{}.WithEnds([2]gitread.Commit{commit(oidA, "first"), commit(oidB, "second")}),
	}
}

func visiting(p Page) Page {
	p.State = p.State.WithVisit(Visit{Target: readtarget.ReadingTarget{Comparison: p.Target}, Commit: p.Commit, Ends: p.Commits(), Path: p.Path, OldPath: p.OldPath})
	p.Target, p.Commit, p.Path, p.OldPath = gitread.Comparison{Old: oidC, New: oidA}, commit(oidA, "first"), "other.txt", ""
	return p
}

func TestOnlyTwoCommitsAreAComparisonOfTheirOwn(t *testing.T) {
	history := Page{Lists: true, Pair: true, Target: gitread.Comparison{Old: oidA, New: oidB}, EmptyTree: empty}
	with := func(p Page, change func(*Page)) Page { change(&p); return p }
	for name, c := range map[string]struct {
		page            Page
		explicit, table bool
	}{
		"opened for it":      {fixed(), true, true},
		"two selected":       {history, true, false},
		"only these two":     {with(history, func(p *Page) { p.State.only = true }), true, true},
		"one selected":       {with(history, func(p *Page) { p.Pair = false; p.State.only = true }), false, false},
		"a scope":            {with(fixed(), func(p *Page) { p.Target.Scope = "staged" }), false, false},
		"a name on one side": {with(fixed(), func(p *Page) { p.Target.New = "main" }), false, false},
		"a name on another":  {with(fixed(), func(p *Page) { p.Target.Old = "main" }), false, false},
		"nothing before":     {with(fixed(), func(p *Page) { p.Target.Old = empty }), false, false},
		"nothing after":      {with(fixed(), func(p *Page) { p.Target.New = empty }), false, false},
		"a commit of it":     {visiting(fixed()), false, true},
		"a commit of two":    {visiting(with(history, func(p *Page) { p.State.only = true })), false, true},
	} {
		if c.page.Explicit() != c.explicit || c.page.Table() != c.table {
			t.Error(name, c.page.Explicit(), c.page.Table())
		}
	}
}

func TestAVisitKeepsTheComparisonUnderIt(t *testing.T) {
	p := fixed()
	pair, commits, ok := p.Compared()
	path, old := p.File()
	if !ok || pair != p.Target || commits[0].OID != oidA || commits[1].OID != oidB || path != "b.txt" || old != "a.txt" {
		t.Fatal(pair, commits, ok, path, old)
	}
	v := visiting(p)
	if got, ends, ok := v.Compared(); !ok || got != pair || !reflect.DeepEqual(ends, commits) {
		t.Error("another comparison", got, ends, ok)
	}
	if path, old := v.File(); path != "b.txt" || old != "a.txt" {
		t.Error("another file", path, old)
	}
	if !v.State.Visiting() || p.State.Visiting() {
		t.Error("the visit changed the page it came from")
	}
	back := v.State.WithoutVisit()
	if under, ok := back.Visit(); ok || under.Commit.OID != "" || back.Visiting() {
		t.Error("still there", under)
	}
	details := v.State.WithOnly(true).WithFind(workspacesnapshot.AppListFind{Query: "q"}).OfDetails()
	if !details.Visiting() || !reflect.DeepEqual(details.Ends(), v.State.Ends()) || details.Only() || details.Find().Query != "" {
		t.Error("the details keep more than they are drawn from", details)
	}
}

func TestCommitsAreTakenFromWhatIsKnown(t *testing.T) {
	p := fixed()
	p.State = State{}
	if got := p.Commits(); got[0].OID != "" || got[1].Message != "second" {
		t.Error("the open commit is known", got)
	}
	p.State = p.State.WithEnds([2]gitread.Commit{commit(oidA, "read"), commit(oidB, "read")})
	if got := p.Commits(); got[0].Message != "read" || got[1].Message != "read" {
		t.Error("what was read for the comparison comes first", got)
	}
	p.State = p.State.WithEnds([2]gitread.Commit{commit(oidB, "read"), commit(oidC, "read")})
	if got := p.Commits(); got[0].OID != "" || got[1].Message != "read" {
		t.Error("they may be left over from another direction", got)
	}
}

func TestSavedChoicesComeBack(t *testing.T) {
	all := Saved{true, true, true, true, true, true}
	history := Page{Lists: true, Pair: true, Target: gitread.Comparison{Old: oidA, New: oidB}, EmptyTree: empty}
	if got := history.Restored(all); !got.Only() || got.Compact() || !got.Metadata() || !got.Listed() || !got.Shows(Shared) || !got.Shows(OfFile) {
		t.Error("history", got.Save())
	}
	history.State = history.Restored(all)
	if !history.Save().ComparisonOnly {
		t.Error("two selected commits stay alone in the list")
	}
	history.Pair = false
	if history.Save().ComparisonOnly || history.Restored(all).Only() {
		t.Error("one commit is no comparison")
	}
	p := fixed()
	p.State = p.State.WithTimeline(&Timeline{})
	got := p.Restored(all)
	if got.Only() || !got.Compact() || got.Timeline() == nil || got.Ends()[0].OID != oidA {
		t.Error("comparison", got.Save())
	}
	p.State = got
	if saved := p.Save(); saved != (Saved{false, true, true, true, true, true}) {
		t.Error(saved)
	}
	if v := visiting(Page{Lists: true, Pair: true, Target: p.Target, EmptyTree: empty, State: State{only: true}}); !v.Save().ComparisonOnly {
		t.Error("a commit that is looked at leaves the list as it is")
	}
	for _, v := range []Saved{{}, all, {ComparisonOnly: true}, {ComparisonCompact: true}, {ComparisonMetadata: true}, {ComparisonHistoryOpen: true}, {ComparisonCommon: true}, {ComparisonFileHistory: true}} {
		if Restore(v).Save() != v {
			t.Error(v, Restore(v).Save())
		}
	}
	typed := SavedInputs{workspacesnapshot.AppListFind{Query: "find", Enabled: true}, "left", "right"}
	s := State{compact: true}.WithInputs(RestoreInputs(typed))
	if s.Inputs().Save() != typed || s.Find() != typed.ComparisonFind || !s.Compact() {
		t.Error(s.Inputs().Save())
	}
	if !s.WithOnly(true).Only() || s.WithOnly(true).WithOnly(false).Only() {
		t.Error("only the two commits")
	}
	if s = s.WithFind(workspacesnapshot.AppListFind{Query: "next"}); s.Inputs().Save() != (SavedInputs{workspacesnapshot.AppListFind{Query: "next"}, "left", "right"}) {
		t.Error(s.Inputs().Save())
	}
}

func TestPanelsBelongToWhatThePageShows(t *testing.T) {
	names := []string{Metadata, Compact, Items, Between, Shared, OfFile}
	open := fixed()
	open.Described = true
	history := Page{Lists: true, Pair: true, Target: open.Target, EmptyTree: empty}
	with := func(p Page, change func(*Page)) Page { change(&p); return p }
	for _, c := range []struct {
		page   Page
		panel  string
		show   bool
		refuse string
	}{
		{open, Metadata, true, ""},
		{with(open, func(p *Page) { p.Described = false }), Metadata, true, "请先展开比较信息"},
		{with(open, func(p *Page) { p.Pending = true }), Metadata, false, "请先展开比较信息"},
		{visiting(open), Metadata, true, "请先展开比较信息"},
		{open, Compact, true, ""},
		{visiting(open), Compact, true, ""},
		{history, Compact, true, "没有可读取的比较历史"},
		{history, Items, true, ""},
		{with(history, func(p *Page) { p.Pair = false }), Items, true, "恰好两个提交"},
		{with(history, func(p *Page) { p.Pair = false }), Items, false, ""},
		{open, Items, false, "恰好两个提交"},
		{visiting(with(history, func(p *Page) { p.State.only = true })), Items, false, "请先返回比较"},
		{open, Between, true, ""},
		{history, Between, true, "没有可读取的比较历史"},
		{with(open, func(p *Page) { p.Target.Scope = "staged" }), Between, true, "没有可读取的比较历史"},
		{open, Shared, true, ""},
		{open, OfFile, true, ""},
		{with(open, func(p *Page) { p.Path = "" }), OfFile, true, "没有可读取的比较历史"},
		{with(open, func(p *Page) { p.Path = "" }), OfFile, false, ""},
	} {
		c.page.State = c.page.State.WithTimeline(&Timeline{err: "broken"})
		got, err := c.page.Showing(c.panel, c.show)
		if c.refuse != "" {
			if err == nil || !strings.Contains(err.Error(), c.refuse) || !reflect.DeepEqual(got, c.page.State) {
				t.Error(c.panel, c.show, "want", c.refuse, "got", err)
			}
			continue
		}
		if err != nil || got.Shows(c.panel) != c.show {
			t.Error(c.panel, c.show, err, got.Save())
		}
		for _, other := range names {
			want := c.page.State.Shows(other) || c.panel == OfFile && other == Between
			if other != c.panel && got.Shows(other) != want {
				t.Error(c.panel, "changes", other)
			}
		}
		if again := c.panel == Between || c.panel == Shared || c.panel == OfFile; (got.Timeline() == nil) != again {
			t.Error(c.panel, "a list that could not be read is tried again when it is asked for", got.Timeline())
		}
	}
	open.State = open.State.WithTimeline(&Timeline{})
	if got, err := open.Showing(Shared, true); err != nil || got.Timeline() == nil {
		t.Error("the list was read already", err)
	}
	if (State{}).Shows("files") {
		t.Error("another panel")
	}
	v := State{open: true, file: true}.Describe(feature.PresentationSummary{Kind: "panel", ComparisonCommon: true})
	if v.Kind != "panel" || !v.ComparisonHistory || v.ComparisonCommon || !v.ComparisonFile {
		t.Error(v)
	}
	if v := (State{shared: true}).Describe(feature.PresentationSummary{}); v.ComparisonHistory || !v.ComparisonCommon || v.ComparisonFile {
		t.Error(v)
	}
}

// timelineOf is a list of one commit on each side and one that both have, which
// was read for what the page wants.
func timelineOf(t *testing.T, p Page) *Timeline {
	t.Helper()
	q, ok := p.Wanted(func() string { return "source" })
	if !ok {
		t.Fatal("nothing to read")
	}
	v := &Timeline{query: q, history: gitread.ComparisonHistory{OldCount: 1, NewCount: 1, Rows: []gitread.ComparisonHistoryRow{
		{Commit: commit(oidB, "second"), Side: "new"}, {Commit: commit(oidA, "first"), Side: "old"}, {Commit: commit(oidC, "base"), Side: "common"},
	}}}
	v.build()
	return v
}

func listing(p Page) Page {
	p.State.open = true
	return p
}

func TestAListIsWantedWhileItIsOpen(t *testing.T) {
	source := func() string { return "source" }
	p := listing(fixed())
	q, ok := p.Wanted(source)
	if !ok || q != (Query{old: oidA, next: oidB, source: "source"}) {
		t.Fatal(q, ok)
	}
	p.State.file = true
	if q, ok = p.Wanted(source); !ok || q != (Query{old: oidA, next: oidB, path: "b.txt", oldPath: "a.txt", source: "source"}) {
		t.Fatal(q, ok)
	}
	if got, ok := visiting(p).Wanted(source); !ok || got != q {
		t.Error("a commit that is looked at changes the list", got, ok)
	}
	pending := visiting(p)
	pending.Pending = true
	if _, ok := pending.Wanted(source); !ok {
		t.Error("the details of a commit do not hold up the list")
	}
	for name, change := range map[string]func(*Page){
		"a history":      func(p *Page) { p.Fixed, p.Pair = false, true },
		"closed":         func(p *Page) { p.State.open = false },
		"being restored": func(p *Page) { p.Restoring = true },
		"about to leave": func(p *Page) { p.Pending = true },
		"another scope":  func(p *Page) { p.Target.Scope = "staged" },
		"no file":        func(p *Page) { p.Path = "" },
	} {
		p := p
		change(&p)
		if q, ok := p.Wanted(func() string { t.Error(name, "asks for the source"); return "" }); ok || q != (Query{}) {
			t.Error(name, q, ok)
		}
	}
	found := timelineOf(t, p)
	if !found.Answers(q) || found.Answers(Query{old: oidA, next: oidB, source: "source"}) || (*Timeline)(nil).Answers(Query{}) {
		t.Error("answers")
	}
	for range (*Timeline)(nil).Sides() {
		t.Error("no list has no sides")
	}
	if got := maps.Collect(found.Sides()); !maps.Equal(got, map[string]string{oidB: "new", oidA: "old", oidC: "common"}) {
		t.Error(got)
	}
	for oid := range found.Sides() {
		if oid != oidB {
			t.Error("the order of the list", oid)
		}
		break
	}
}

func TestObservingTheList(t *testing.T) {
	p := fixed()
	if v := p.Observe(); v == nil || v.Status != "closed" || v.Open {
		t.Fatal(v)
	}
	history := p
	history.Fixed, history.Pair = false, true
	scoped := p
	scoped.Target.Scope = "staged"
	if history.Observe() != nil || scoped.Observe() != nil {
		t.Error("no comparison of two commits")
	}
	p = listing(p)
	p.State.shared, p.State.compact = true, true
	if v := p.Observe(); *v != (Observation{Compact: true, Open: true, ShowCommon: true, Status: "loading"}) {
		t.Error(v)
	}
	read := timelineOf(t, p)
	p.State = p.State.WithTimeline(read)
	if v := p.Observe(); v.Status != "ready" || v.OldCount != 1 || v.NewCount != 1 || v.Limited || v.Shallow || v.Path != "" {
		t.Error(v)
	}
	if v := visiting(p).Observe(); v.Status != "ready" {
		t.Error("a commit that is looked at", v)
	}
	for name, other := range map[string]Query{"old": {old: oidC, next: oidB}, "new": {old: oidA, next: oidC}, "path": {old: oidA, next: oidB, path: "b.txt"}} {
		v := *read
		v.query = other
		q := p
		q.State = q.State.WithTimeline(&v)
		if got := q.Observe(); got.Status != "loading" || got.OldCount != 0 {
			t.Error("a list of another", name, got)
		}
	}
	at, over := *read, *read
	at.history.OldCount, at.history.NewCount, at.history.Shallow = 1, gitread.ComparisonHistoryLimit-1, true
	over.history.OldCount, over.history.NewCount = 1, gitread.ComparisonHistoryLimit
	p.State = p.State.WithTimeline(&at)
	if v := p.Observe(); v.Limited || !v.Shallow {
		t.Error(v)
	}
	p.State = p.State.WithTimeline(&over)
	if v := p.Observe(); !v.Limited {
		t.Error(v)
	}
	broken := *read
	broken.err = "broken"
	p.State = p.State.WithTimeline(&broken)
	if v := p.Observe(); v.Status != "failed" || v.Error != "broken" {
		t.Error(v)
	}
	p.State.file = true
	if v := p.Observe(); v.Status != "loading" || v.Path != "b.txt" || !v.FilterFile {
		t.Error(v)
	}
	p.Path = ""
	if v := p.Observe(); v.Status != "no-file" || v.Path != "" {
		t.Error(v)
	}
}

func ids(r Rows) (out []string) {
	for _, row := range r.Layout.Rows {
		out = append(out, row.Commit.OID)
	}
	return out
}

func TestRowsOfTheTwoCommits(t *testing.T) {
	never := func(string) (int, *gitread.Commit) { t.Error("a comparison has its own order"); return 0, nil }
	p := fixed()
	r := p.Rows("base", never)
	if !r.Fixed || r.Mode != "endpoints" || r.Partial || r.Shared != nil || !slices.Equal(ids(r), []string{oidB, oidA}) {
		t.Fatal(r.Mode, r.Partial, ids(r))
	}
	if r.Find(oidA).Message != "first" || r.Find(oidC).OID != "" || r.Find("").OID != "" {
		t.Error("find")
	}
	keys := map[string]string{r.Key: "both"}
	distinct := func(name string, p Page, base string) Rows {
		r := p.Rows(base, func(string) (int, *gitread.Commit) { return -1, nil })
		if other, ok := keys[r.Key]; ok {
			t.Error(name, "has the key of", other)
		}
		keys[r.Key] = name
		return r
	}
	distinct("another history", p, "next")
	for name, ends := range map[string][2]gitread.Commit{
		"unread old": {{}, commit(oidB, "")}, "unread new": {commit(oidA, ""), {}}, "neither": {},
		"summary of old": {{OID: oidA, SummaryOnly: true}, commit(oidB, "")}, "summary of new": {commit(oidA, ""), {OID: oidB, SummaryOnly: true}},
	} {
		q := p
		q.Commit, q.State = gitread.Commit{}, q.State.WithEnds(ends)
		if r := distinct(name, q, "base"); !slices.Equal(ids(r), []string{oidB, oidA}) {
			t.Error(name, ids(r))
		}
	}
	swapped := p
	swapped.Target.Old, swapped.Target.New = p.Target.New, p.Target.Old
	if r := distinct("swapped", swapped, "base"); !slices.Equal(ids(r), []string{oidA, oidB}) {
		t.Error(ids(r))
	}
	same := p
	same.Target.New = oidA
	if r := distinct("the same twice", same, "base"); !slices.Equal(ids(r), []string{oidA}) {
		t.Error(ids(r))
	}
}

func TestTwoOfAHistoryKeepItsOrder(t *testing.T) {
	p := fixed()
	p.Fixed, p.Lists, p.Pair, p.State.only = false, true, true, true
	for name, c := range map[string]struct {
		rows map[string]int
		want []string
		own  bool
	}{
		"old first": {map[string]int{oidA: 1, oidB: 4}, []string{oidA, oidB}, true},
		"new first": {map[string]int{oidA: 4, oidB: 1}, []string{oidB, oidA}, true},
		"no old":    {map[string]int{oidB: 1}, []string{oidB, oidA}, false},
		"no new":    {map[string]int{oidA: 1}, []string{oidB, oidA}, false},
		"one row":   {map[string]int{oidA: 1, oidB: 1}, []string{oidB, oidA}, false},
	} {
		r := p.Rows("base", func(oid string) (int, *gitread.Commit) {
			row, ok := c.rows[oid]
			if !ok {
				return 0, nil
			}
			listed := commit(oid, "listed")
			return row, &listed
		})
		if r.Fixed || !slices.Equal(ids(r), c.want) || (r.Find(oidA).Message == "listed") != c.own {
			t.Error(name, r.Fixed, ids(r), r.Find(oidA).Message)
		}
	}
}

func TestRowsBetweenTheTwoCommits(t *testing.T) {
	never := func(string) (int, *gitread.Commit) { t.Error("not of the history"); return 0, nil }
	p := listing(fixed())
	waiting := p.Rows("base", never)
	if waiting.Mode != "difference:" || !waiting.Partial || len(waiting.Layout.Rows) != 0 || waiting.Layout.Lanes != 1 || !waiting.Fixed {
		t.Fatal(waiting)
	}
	p.State = p.State.WithTimeline(timelineOf(t, p))
	own := p.Rows("base", never)
	if own.Partial || !slices.Equal(ids(own), []string{oidB, oidA}) || own.Shared != nil || own.Key == waiting.Key {
		t.Error(own.Partial, ids(own), own.Shared)
	}
	shared := p
	shared.State.shared = true
	all := shared.Rows("base", never)
	if all.Mode != "difference::shared" || !slices.Equal(ids(all), []string{oidB, oidA, oidC}) || !maps.Equal(all.Shared, map[string]bool{oidC: true}) || all.Key == own.Key {
		t.Error(all.Mode, ids(all), all.Shared)
	}
	ofFile := p
	ofFile.State.shared, ofFile.State.file = true, true
	ofFile.State = ofFile.State.WithTimeline(timelineOf(t, ofFile))
	if r := ofFile.Rows("base", never); r.Mode != "difference:b.txt" || !slices.Equal(ids(r), []string{oidB, oidA}) || r.Shared != nil {
		t.Error(r.Mode, ids(r))
	}
	limited := *p.State.timeline
	limited.history.OldCount = gitread.ComparisonHistoryLimit + 1
	p.State = p.State.WithTimeline(&limited)
	if r := p.Rows("base", never); !r.Partial || r.Key == own.Key || len(r.Layout.Rows) != 2 {
		t.Error("only a part of the list was read", r.Partial)
	}
	history := p
	history.Fixed, history.Pair, history.State.only = false, true, true
	if r := history.Rows("base", func(string) (int, *gitread.Commit) { return 0, nil }); r.Mode != "endpoints" {
		t.Error("a history does not list what lies between", r.Mode)
	}
}

func TestACommitThatIsComparedIsNeverOnlyShared(t *testing.T) {
	v := &Timeline{query: Query{old: oidA, next: oidB}, history: gitread.ComparisonHistory{Rows: []gitread.ComparisonHistoryRow{
		{Commit: commit(oidB, ""), Side: "common"}, {Commit: commit(oidA, ""), Side: "common"}, {Commit: commit(oidC, ""), Side: "new"},
	}}}
	v.build()
	if len(v.shared) != 0 || len(v.exclusive.Rows) != 3 || len(v.common.Rows) != 3 {
		t.Error(v.shared, len(v.exclusive.Rows), len(v.common.Rows))
	}
}

func TestOptionsOfAPage(t *testing.T) {
	p := fixed()
	p.State.metadata, p.State.only = true, true
	v := p.Options()
	if !v.SwapAvailable || v.InspectedCommit != "" || !v.Metadata || !v.OnlyItems || v.History == nil || !reflect.DeepEqual(v.Endpoints, []Endpoint{{"old", oidA, "first"}, {"new", oidB, "second"}}) || v.Parts != nil || v.ParentCount != 0 {
		t.Error(v)
	}
	q := visiting(p)
	q.Commit.Parents, q.Configured.Parent = []string{oidB, oidC}, 2
	if v := q.Options(); v.SwapAvailable || v.InspectedCommit != oidA || v.Endpoints[0].OID != oidA || v.Endpoints[1].OID != oidB || v.Parent != 2 || v.ParentCount != 2 {
		t.Error(v)
	}
	merge := Page{Commit: gitread.Commit{OID: oidA, Parents: []string{oidB, oidC}}, Configured: feature.ConfigurationSummary{Parent: 1}}
	if v := merge.Options(); v.Parent != 1 || v.ParentCount != 2 || v.Endpoints != nil || v.History != nil || v.SwapAvailable || v.Metadata {
		t.Error(v)
	}
	for name, change := range map[string]func(*Page){
		"one parent": func(p *Page) { p.Commit.Parents = p.Commit.Parents[:1] },
		"a pair":     func(p *Page) { p.Pair = true },
		"compared":   func(p *Page) { p.Fixed = true },
	} {
		p := merge
		change(&p)
		if v := p.Options(); v.Parent != 0 || v.ParentCount != 0 {
			t.Error(name, v)
		}
	}
	stash := merge
	stash.Parts = make([]gitread.Comparison, 3)
	for part, want := range map[int]string{-1: "", 0: "all", 2: "unstaged", 3: ""} {
		stash.Configured.Part = part
		if v := stash.Options(); v.Part != want || !slices.Equal(v.Parts, Parts[:3]) || v.ParentCount != 0 {
			t.Error(part, v)
		}
	}
	stash.Parts = make([]gitread.Comparison, 5)
	if v := stash.Options(); !slices.Equal(v.Parts, Parts) {
		t.Error(v.Parts)
	}
}

// repository has two branches of one commit each, of which only one touches
// b.txt, on a common base.
func repository(t *testing.T) (repo *gitread.Repo, base, old, next string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=T", "-c", "user.email=t@x", "-c", "commit.gpgsign=false"}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text, message string) string {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		git("add", name)
		git("commit", "-qm", message)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main")
	base = write("a.txt", "a\n", "base")
	old = write("a.txt", "old\n", "old side")
	git("checkout", "-q", "-b", "other", base)
	next = write("b.txt", "b\n", "new side")
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return repo, base, old, next
}

func TestReadingWhatIsCompared(t *testing.T) {
	repo, base, old, next := repository(t)
	q := Query{old: old, next: next}
	v, err := q.Read(t.Context(), repo, nil)
	if err != nil || !v.Answers(q) || v.history.OldCount != 1 || v.history.NewCount != 1 || len(v.exclusive.Rows) != 2 || len(v.common.Rows) != 3 || !v.shared[base] {
		t.Fatal(err, v)
	}
	q.path = "b.txt"
	if v, err = q.Read(t.Context(), repo, nil); err != nil || v.history.OldCount != 0 || v.history.NewCount != 1 {
		t.Error("only the commits of one file", err, v.history)
	}
	q.oldPath = "a.txt"
	if v, err = q.Read(t.Context(), repo, nil); err != nil || v.history.OldCount != 1 || v.history.NewCount != 1 {
		t.Error("its earlier name counts too", err, v.history)
	}
	if v, err = q.Read(t.Context(), repo, errors.New("no program")); err == nil || !v.Answers(q) || v.err != "no program" || len(v.history.Rows) != 0 {
		t.Error("a repository that cannot be asked", err, v)
	}
	q.old = "main"
	if v, err = q.Read(t.Context(), repo, nil); err == nil || v.err != err.Error() || !v.Answers(q) {
		t.Error("a failure answers as well", err, v)
	}

	pair := gitread.Comparison{Old: old, New: next}
	ends := ReadFixedEnds(t.Context(), repo, pair, gitread.Commit{})
	if ends[0].Subject() != "old side" || ends[1].Subject() != "new side" {
		t.Error(ends)
	}
	known := gitread.Commit{OID: next, Message: "known"}
	if ends = ReadFixedEnds(t.Context(), repo, pair, known); ends[0].Subject() != "old side" || ends[1].Message != "known" {
		t.Error("read again", ends)
	}
	for name, c := range map[string]struct {
		repo *gitread.Repo
		pair gitread.Comparison
	}{"no repository": {nil, pair}, "a name": {repo, gitread.Comparison{Old: "main", New: next}}, "nothing before": {repo, gitread.Comparison{Old: repo.EmptyTree, New: next}}} {
		if got := ReadFixedEnds(t.Context(), c.repo, c.pair, known); got[0].OID != "" || got[1].OID != "" {
			t.Error(name, got)
		}
	}
	summary := [2]gitread.Commit{{OID: old, Message: "known"}, {OID: next, SummaryOnly: true}}
	if ends = ReadEnds(t.Context(), repo, pair, summary); ends[0].Message != "known" || ends[1].SummaryOnly || ends[1].Subject() != "new side" {
		t.Error("a summary is completed", ends)
	}
	same := gitread.Comparison{Old: old, New: old}
	if ends = ReadEnds(t.Context(), repo, same, [2]gitread.Commit{}); ends[0].OID != old || ends[1].OID != old {
		t.Error("one commit on both sides", ends)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if ends = ReadEnds(canceled, repo, pair, summary); !ends[1].SummaryOnly || ends[1].OID != next {
		t.Error("one that cannot be read stays as it was", ends)
	}
	whole := [2]gitread.Commit{{OID: old}, {OID: next}}
	if ends = ReadEnds(t.Context(), nil, pair, whole); fmt.Sprint(ends) != fmt.Sprint(whole) {
		t.Error("nothing is missing", ends)
	}
}

func TestCheckpointUnderComparisonVisitKeepsTheVisitedTarget(t *testing.T) {
	current := readtarget.ReadingTarget{SinglePath: "row"}
	original := readtarget.ReadingTarget{SinglePath: "old", Side: 1}
	var s State
	if s.PersistentTarget(current) != current || s.WithVisit(Visit{Target: original}).PersistentTarget(current) != original {
		t.Fatal("comparison inspection replaced its checkpoint")
	}
}
