package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/compare"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

// savedAsFields is what the workspace file keeps of a page, field by field.
func savedAsFields(t *testing.T, p *page) map[string]any {
	t.Helper()
	saved := capturePage(p)
	slices.Sort(saved.Selected) // a set
	raw, err := json.Marshal(checkpoints.page.Encoded(saved))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Looking at one commit starts with a fresh list of files. Going back brings
// the reading of the comparison back as it was left.
func TestGoingBackToAComparisonRestoresItsReading(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	old, next := p.timeline.Commits()[1], p.timeline.Commits()[0]
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{old.OID, next.OID}})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: compare.Items, Visible: cmdexec.Bool(true)})
	p.info = p.info.WithInfo(true).WithHidden(true)
	p.fileBody = p.fileBody.WithContext("7", true)
	p.files = p.files.CollapseAll().Opening("docs").WithOptions(p.files.Options().WithFilter("READ")).Arranged(false, true)
	p.files = p.files.Opening("only while filtering")
	p.files = p.files.WithLeft(p.Comparison(), &workspacesnapshot.AppFilesModeReading{Mode: 1, Path: "docs/guide.txt"})
	diff := p.fileBody.Reading().Diff
	diff.Y = 29
	restoreBodyDiffFixture(p, diff)
	if !slices.Equal(p.files.KeptOpen(), []string{"docs"}) {
		t.Fatal("the search of the tree is not on")
	}
	before, path := savedAsFields(t, p), p.CurrentPath()

	readRun(t, a, wait, "comparison.inspect", compareExample{Target: old.OID})
	if p.files.Options().Filter() != "" || p.files.OpenCount() != 0 || p.files.Collapsed() || len(p.files.KeptOpen()) != 0 || p.info.Hidden() || p.files.Left(1, p.Comparison()) != nil {
		t.Error("the commit is shown with the file list of the comparison")
	}
	if !p.timeline.Selected().Has(old.OID) || p.timeline.Selected().Len() != 1 {
		t.Error("the commit that is shown is not the selected one", p.timeline.Selected())
	}
	during := savedAsFields(t, p)
	for k := range before {
		if !reflect.DeepEqual(before[k], during[k]) {
			t.Error("the workspace file keeps the visit instead of the comparison:", k, before[k], during[k])
		}
	}
	p.info = p.info.WithInfo(false).WithParent(1)
	p.fileBody = p.fileBody.WithContext("3", false)

	r := a.ExecuteUICommand(a.pageCommandRequest("comparison.inspect", ""))
	if domainOwnerOf(a.commands.Execution(r.RequestID)) != a.current() {
		t.Error("the command does not belong to the repository whose page it reads")
	}
	if !p.detail.Next().Selected {
		t.Error("the details of the commit are taken for those of the comparison")
	}
	if done := wait(r); done.Status != "completed" {
		t.Fatal(done)
	}
	after := savedAsFields(t, p)
	before["DetailsHidden"] = false // they are what the command asks for
	for k := range before {
		if !reflect.DeepEqual(before[k], after[k]) {
			t.Error("not restored:", k, before[k], after[k])
		}
	}
	if p.info.Parent() != 0 || p.CurrentPath() != path || p.fileBody.Reading().Diff.Y != 29 {
		t.Error("the file is not where it was left", p.info.Parent(), p.CurrentPath(), p.fileBody.Reading().Diff.Y)
	}
}

func TestComparisonCommandsAskTheirPage(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	s, old, next := a.current(), p.timeline.Commits()[1], p.timeline.Commits()[0]
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{old.OID, next.OID}})
	h := comparisonHost{pageHost{featureHost{a}, s, p}}
	if v := h.Page(); v.Covered || v.Closed || !v.Window || v.Restoring || v.Pending || v.Failed || v.Working || v.Stash || v.Blocked != "" || v.Kept != p.CurrentPath() || v.Kept == "" || v.Configured.Parent != 1 {
		t.Fatalf("an ordinary page: %+v", v)
	}
	if v := (comparisonHost{pageHost{featureHost{a}, s, nil}}).Page(); v.Window {
		t.Error("no page")
	}
	if v := (comparisonHost{pageHost{featureHost{a}, nil, p}}).Page(); v.Window {
		t.Error("no repository")
	}
	other := newPage(p.repo, "other", p.Kind())
	s.pages.Append(other)
	repository := a.repositoryCommandKey(s)
	for _, tc := range []struct {
		name     string
		host     comparisonHost
		page     string
		change   func()
		restored func()
		want     string
	}{
		{"in front", h, "", nil, nil, ""},
		{"named", h, p.ID(), nil, nil, ""},
		{"another is named", h, other.ID(), nil, nil, "比较需要在当前页面查看"},
		{"an unknown one is named", h, "gone", nil, nil, "目标页面已关闭或不支持此阅读操作"},
		{"behind another", h, "", func() { s.pages.Select(other) }, func() { s.pages.Select(p) }, "比较需要在当前页面查看"},
		{"without a repository", h, "", func() { s.unavailable = savedPlaceholder(savedSession{}) }, func() { s.unavailable = unavailableSession{} }, "仓库暂不可用，请重试"},
		{"no page", comparisonHost{pageHost{featureHost{a}, s, nil}}, "", nil, nil, "当前页面不支持此阅读操作"},
		{"no session", comparisonHost{pageHost{featureHost{a}, nil, p}}, "", nil, nil, "当前页面不支持此阅读操作"},
	} {
		if tc.change != nil {
			tc.change()
		}
		for _, repository := range []string{"", repository} {
			if repository != "" && (tc.page == "" || tc.host.page == nil || tc.host.owner == nil) {
				continue
			}
			got := ""
			if err := tc.host.Front(repository, tc.page); err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Errorf("%s: %q, not %q", tc.name, got, tc.want)
			}
		}
		if tc.restored != nil {
			tc.restored()
		}
	}
	s.unavailable = savedPlaceholder(savedSession{})
	if !h.Page().Closed {
		t.Error("the repository is not available")
	}
	s.unavailable = unavailableSession{}
	p.detailJob.Err = "failed"
	if !h.Page().Failed {
		t.Error("the details were not read")
	}
	p.detailJob.Err = ""
	p.detail.PendingDetail = p.detail.ExpectSelection(true)
	if v := h.Page(); v.Kept != "" {
		t.Error("the file on screen belongs to an earlier choice", v.Kept)
	}
	other.installPageState(other.WithComparison(p.Comparison()))
	other.detail.PendingDetail = other.detail.ExpectSelection(true)
	if v := other.comparisonReading(); !v.Pending {
		t.Error("the details have yet to be read")
	}
	p.detail.PendingDetail = p.detail.ExpectSelection(false)
	for kind, want := range map[pagekind.Kind][2]bool{pagekind.Working: {true, false}, pagekind.Stash: {false, true}} {
		q := newPage(p.repo, "q", kind)
		if v := q.comparisonReading(); v.Working != want[0] || v.Stash != want[1] {
			t.Error(kind, v.Working, v.Stash)
		}
	}
}

func TestConfiguringReadsTheDetailsAnew(t *testing.T) {
	a, p, _ := historyReadFixture(t)
	pair := gitread.Comparison{Old: p.timeline.ID(1), New: p.timeline.ID(0)}
	for _, tc := range []struct {
		name    string
		kind    pagekind.Kind
		change  func(*page, *feature.ConfigurationSummary)
		swapped bool
		want    bool
	}{
		{"swapped", pagekind.Compare, func(_ *page, v *feature.ConfigurationSummary) {
			v.Comparison.Old, v.Comparison.New = pair.New, pair.Old
		}, true, true},
		{"white space", pagekind.Compare, func(_ *page, v *feature.ConfigurationSummary) { v.Comparison.IgnoreSpace = true }, false, false},
		{"another scope", pagekind.Working, func(_ *page, v *feature.ConfigurationSummary) { v.Scope = "staged" }, false, true},
		{"the same scope", pagekind.Working, func(_ *page, v *feature.ConfigurationSummary) { v.Comparison.IgnoreSpace = true }, false, false},
		{"another part", pagekind.Stash, func(_ *page, v *feature.ConfigurationSummary) { v.Part, v.Parent, v.Scope = 1, 2, "x" }, false, false},
	} {
		q := newPage(p.repo, "q", tc.kind)
		q.installPageState(q.WithComparison(pair).WithPath("README.md"))
		q.installPageState(q.WithScope("unstaged"))
		next := readingConfiguration(q)
		tc.change(q, &next)
		comparisonHost{pageHost{featureHost{a}, a.current(), q}}.ShowConfigured(next, tc.swapped)
		if q.detail.Next().Selected != tc.want || q.detail.Next().Path != "README.md" || readingConfiguration(q) != next {
			t.Error(tc.name, q.detail.Next().Selected, q.detail.Next().Path, readingConfiguration(q), next)
		}
	}
}

func TestEndsNameTheCommitOfAPinnedComparison(t *testing.T) {
	_, p, _ := historyReadFixture(t)
	old, next := p.timeline.Commits()[1], p.timeline.Commits()[0]
	pinned := func(kind pagekind.Kind) *page {
		q := newPage(p.repo, "q", kind)
		q.installPageState(q.WithComparison(gitread.Comparison{Old: old.OID, New: next.OID}))
		return q
	}
	ends := func(q *page) [2]string { v := q.compare.Ends(); return [2]string{v[0].OID, v[1].OID} }
	q := pinned(pagekind.Compare)
	q.installComparisonEnds([2]gitread.Commit{old, next})
	if ends(q) != [2]string{old.OID, next.OID} || q.CommitID() != next.OID {
		t.Error("both are known", ends(q), q.CommitID())
	}
	if q.comparisonCommit(old.OID).OID != old.OID || q.comparisonCommit(next.OID).OID != next.OID || q.comparisonCommit("").OID != "" || q.comparisonCommit("other").OID != "" {
		t.Error("the commits are not found by their names")
	}
	q.installComparisonEnds([2]gitread.Commit{})
	if ends(q) != [2]string{old.OID, next.OID} {
		t.Error("nothing was read, yet what is known is lost", ends(q))
	}
	for name, pair := range map[string][2]gitread.Commit{"only the old": {old, {}}, "only another": {{}, old}, "another": {next, old}} {
		q = pinned(pagekind.Compare)
		if q.installComparisonEnds(pair); ends(q) != [2]string{pair[0].OID, pair[1].OID} || q.CommitID() != "" {
			t.Error(name, ends(q), q.CommitID())
		}
	}
	q = pinned(pagekind.Compare)
	q.compare = q.compare.WithVisit(compare.Visit{Target: q.ReadingTarget()})
	if q.installComparisonEnds([2]gitread.Commit{old, next}); q.CommitID() != "" {
		t.Error("the commit that is looked at is replaced")
	}
	q = pinned(pagekind.History)
	if q.installComparisonEnds([2]gitread.Commit{old, next}); q.CommitID() != "" {
		t.Error("the commit of a history is replaced")
	}
}

// The list between the two commits is read without a command. It belongs to
// what is on screen, and to nothing that has taken its place meanwhile.
func TestReadingTheListOfAComparisonFollowsTheScreen(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	s := a.current()
	base := gitread.Comparison{Old: p.timeline.ID(1), New: p.timeline.ID(0)}
	open := func(comparison gitread.Comparison) *page {
		q := newPage(p.repo, "comparison", pagekind.Compare)
		q.installPageState(q.WithComparison(comparison))
		state, err := q.comparison().Showing(compare.Between, true)
		if err != nil {
			t.Fatal(err)
		}
		q.compare = state
		s.pages.Append(q)
		s.pages.Select(q)
		return q
	}
	settle := func() {
		t.Helper()
		for a.comparisonHistoryRead.job.Busy {
			fileSelectionApply(t, queue)
		}
	}
	read := &a.comparisonHistoryRead

	q := open(base)
	a.maintainComparisonHistoryRead()
	first := read.job.Seq
	if !read.job.Busy || read.page != q {
		t.Fatal("the list on screen is not read")
	}
	if a.maintainComparisonHistoryRead(); read.job.Seq != first {
		t.Error("it is read twice at once")
	}
	settle()
	if !readTimeline(q) {
		t.Fatal("the list was not shown")
	}
	if a.maintainComparisonHistoryRead(); read.job.Seq != first || read.job.Busy {
		t.Error("it is read again although it is there")
	}

	for name, change := range map[string]func(q *page){
		"another page":   func(*page) { s.pages.Select(p) },
		"left and back":  func(q *page) { s.pages.Select(p); s.pages.Select(q) },
		"repository":     func(q *page) { copied := *q.repo; q.repo = &copied },
		"the other way":  func(q *page) { q.installPageState(q.WithComparison(gitread.Comparison{Old: base.New, New: base.Old})) },
		"no longer open": func(q *page) { q.compare, _ = q.comparison().Showing(compare.Between, false) },
	} {
		q := open(base)
		a.maintainComparisonHistoryRead()
		if !read.job.Busy {
			t.Fatal("not read", name)
		}
		change(q)
		settle()
		if readTimeline(q) {
			t.Error("a list read before is shown", name)
		}
	}

	q = open(base)
	a.maintainComparisonHistoryRead()
	seq := read.job.Seq
	next := open(gitread.Comparison{Old: base.New, New: base.Old})
	if a.maintainComparisonHistoryRead(); read.page != next || read.job.Seq == seq || !read.job.Busy {
		t.Error("the list of the page before is still waited for")
	}
	settle()
	if readTimeline(q) || !readTimeline(next) {
		t.Error("the lists are mixed up", readTimeline(q), readTimeline(next))
	}
	next.installPageState(next.WithComparison(base))
	if a.maintainComparisonHistoryRead(); !read.job.Busy {
		t.Error("the page compares something else, and its list is not read")
	}
	next.installPageState(next.WithComparison(gitread.Comparison{Old: base.New, New: base.Old}))
	if a.maintainComparisonHistoryRead(); read.job.Busy {
		t.Error("the page is back at the list it has, and the read of the other goes on")
	}
	last := open(base)
	if a.maintainComparisonHistoryRead(); read.page != last {
		t.Error("another page with the same comparison waits for the first one")
	}
	settle()
	if !readTimeline(last) {
		t.Error("the list of the second page was not shown")
	}
	open(base)
	a.maintainComparisonHistoryRead()
	s.pages.Select(p)
	if a.maintainComparisonHistoryRead(); read.page != nil || read.job.Busy {
		t.Error("it is read for a page that shows no list")
	}
}

func readTimeline(p *page) bool { return p.compare.Timeline() != nil }

// Changing what a page behind another compares leaves alone what is being
// opened in front. The page is read under the command either way, which keeps
// nothing of the page once it has ended.
func TestConfiguringElsewhereKeepsWhatIsOpening(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	s := a.current()
	q := newPage(p.repo, "working", pagekind.Working)
	q.installPageState(q.WithWorkingScope("unstaged"))
	s.pages.Append(q)
	for _, front := range []bool{true, false} {
		scope := "staged"
		if s.pages.Select(q); !front {
			s.pages.Select(p)
			scope = "all"
		}
		s.recentJob.Busy = true
		r := a.ExecuteUICommand(a.pageCommandRequest("comparison.configure", string(cmdexec.EncodeArgs(compareExample{Page: q.ID(), Repository: a.repositoryCommandKey(s), Scope: scope}))))
		if s.recentJob.Busy == front {
			t.Error("what is being opened: in front", front, "still read", s.recentJob.Busy)
		}
		s.recentJob.Busy = false
		e := a.commands.Execution(r.RequestID)
		v := lifecycleOf(e)
		if v == nil || v.owner != s || v.origin != q || !v.originGuard.Matches(e.Kernel.Guard) || domainOwnerOf(e) != s {
			t.Fatal("the command does not say which page it reads", v)
		}
		if done := finishHistorySelection(t, a, queue, r); done.Status != "completed" || q.Scope() != scope {
			t.Fatal(done, q.Scope())
		}
		if v.owner != nil || v.origin != nil || domainOwnerOf(e) != nil {
			t.Error("a command that has ended keeps its page")
		}
	}
}

// A receipt tells how the list of the comparison is shown when its panels are
// switched, and only then.
func TestShowingTheListOfAComparisonIsDescribed(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1), p.timeline.ID(0)}})
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	shown := func(panel string, visible bool) string {
		r := readRun(t, a, wait, "layout.panel", panelExample{Panel: panel, Visible: cmdexec.Bool(visible)})
		if len(r.Receipts) == 0 || len(r.Receipts[0].Effects) == 0 {
			t.Fatal(panel, "changed nothing", r)
		}
		e := r.Receipts[0].Effects[0]
		before, after := feature.PresentationFact.In(e.Before), feature.PresentationFact.In(e.After)
		return fmt.Sprint(before.ComparisonHistory, before.ComparisonCommon, before.ComparisonFile, " ", after.ComparisonHistory, after.ComparisonCommon, after.ComparisonFile)
	}
	open := a.current().current().compare.Shows(compare.Between)
	if got := shown(compare.Between, !open); got != fmt.Sprint(open, false, false, " ", !open, false, false) {
		t.Error("the list:", got)
	}
	if !a.current().current().compare.Shows(compare.Between) {
		shown(compare.Between, true)
	}
	if got := shown(compare.Shared, true); got != "true false false true true false" {
		t.Error("the shared commits:", got)
	}
	if got := shown("files", false); got != "false false false false false false" {
		t.Error("another panel describes the list:", got)
	}
	if got := shown(compare.OfFile, true); got != "true true false true false true" && got != "true true false true true true" {
		t.Error("the open file:", got)
	}
}

func TestReadingAComparisonCancelsAnUndo(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	old, next := p.timeline.Commits()[1], p.timeline.Commits()[0]
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{old.OID, next.OID}})
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	s, canceled := a.current(), 0
	s.undoRun.cancel = func() { canceled++ }
	defer func() { s.undoRun.cancel = nil }()
	for i, command := range []struct{ id, args string }{
		{"comparison.inspect", `{"target":"` + old.OID + `"}`}, {"comparison.inspect", `{}`}, {"comparison.swap", `{}`}, {"comparison.configure", `{"ignoreSpace":true}`},
	} {
		if r := wait(a.ExecuteUICommand(a.pageCommandRequest(command.id, command.args))); r.Status != "completed" || canceled != i+1 {
			t.Fatal(command, r.Status, r.Error, canceled)
		}
	}
	if r := wait(a.ExecuteUICommand(a.pageCommandRequest("about.link", `{"target":"none"}`))); canceled != 4 {
		t.Fatal("a command that reads no page canceled it", r.Status)
	}
}

// Going to the latest commit lists the whole history again. What was left keeps
// its own list, even while a commit of the comparison was looked at.
func TestLeavingAVisitKeepsTheListOfTheComparison(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	dir := recordingRepository(t)
	r := startBehaviorRun(t, newBehaviorRecorder(t, dir), dir)
	run := func(id string, args cmdexec.Payload) {
		t.Helper()
		result := r.a.ExecuteUICommand(r.a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
		r.settle()
		if latest, ok := r.a.UICommandResult(result.RequestID); ok {
			result = latest
		}
		if result.Status != "completed" {
			t.Fatal(id, result.Status, result.Error)
		}
	}
	p := r.a.current().current()
	run("history.select", historyChoiceInput{Mode: "replace", Page: p.ID(), Commits: []string{p.timeline.ID(2), p.timeline.ID(3)}, ProjectionToken: historyProjectionToken(p), SelectionToken: historySelectionToken(p)})
	run("layout.panel", panelExample{Panel: compare.Items, Visible: cmdexec.Bool(true)})
	run("comparison.inspect", compareExample{Target: p.Comparison().Old})
	run("history.latest", cmdexec.Empty{})
	kept := false
	for _, v := range r.a.current().navigation.All() {
		kept = kept || v.saved != nil && len(v.saved.Selected) == 2 && v.saved.ComparisonOnly
	}
	r.stop()
	if !kept {
		t.Fatal("going back would list the whole history")
	}
	r = startBehaviorRun(t, newBehaviorRecorder(t, dir))
	defer r.stop()
	run("navigation.back", cmdexec.Empty{})
	if p := r.a.current().current(); !p.compare.Shows(compare.Items) || p.timeline.Selected().Len() != 2 {
		t.Fatal("lost the comparison after restart", p.comparison().Save(), p.timeline.Selected().Len())
	}
}

func TestVisitingAFixedComparisonKeepsItsNewLayout(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	old, next := p.timeline.Commits()[1], p.timeline.Commits()[0]
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{old.OID, next.OID}})
	readRun(t, a, wait, "comparison.pin", cmdexec.Empty{})
	p = a.current().current()
	readRun(t, a, wait, "comparison.inspect", compareExample{Target: old.OID})
	readRun(t, a, wait, "layout.panel", panelExample{Panel: compare.Compact, Visible: cmdexec.Bool(true)})
	if saved := capturePage(p); !saved.ComparisonCompact || saved.ComparisonOnly {
		t.Fatal(saved.savedComparison)
	}
}
