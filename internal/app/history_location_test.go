package app

import (
	"encoding/json"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/sidebar"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/workspacenav"
)

func locationFixture(t *testing.T) (*App, *page, chan func()) {
	t.Helper()
	a, p, q := historyReadFixture(t)
	s := a.current()
	s.refs = []gitread.Ref{{Name: "refs/heads/location", OID: p.timeline.ID(1), Kind: "branch"}, {Name: "refs/remotes/origin/location", OID: p.timeline.ID(1), Kind: "remote"}, {Name: "refs/tags/location-tag", OID: p.timeline.ID(1), Kind: "tag", TargetType: "commit"}, {Name: "refs/tags/blob-tag", OID: strings.Repeat("f", 40), Kind: "tag", TargetType: "blob"}}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = s.tips(s.current())
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.historyIndex = nil
	return a, p, q
}
func runLocation(a *App, p *page, target string) cmdexec.Result {
	return a.ExecuteUICommand(a.pageCommandRequest("history.locate", string(cmdexec.EncodeArgs(tabExample{Repository: p.repo.Identity(), Page: p.ID(), Worktree: p.repo.Path, Target: target}))))
}

func TestHistoryLocationLoadedReferencesPreserveWindowAndVisitKind(t *testing.T) {
	for _, kind := range []string{"branch", "remote", "tag"} {
		for _, logging := range []bool{true, false} {
			t.Run(kind+map[bool]string{true: "/logged", false: "/unlogged"}[logging], func(t *testing.T) {
				a, p, q := locationFixture(t)
				a.prefs.OperationsDisabled = !logging
				a.actions.SetEnabled(logging)
				var ref gitread.Ref
				for _, r := range a.current().refs {
					if r.Kind == kind && r.IsCommit() {
						ref = r
						break
					}
				}
				p.timeline = p.timeline.WithMore(true)
				p.timeline = p.timeline.WithStart(17)
				{
					nextQuery := p.timeline.Query()
					nextQuery.Skip = 17
					p.timeline = p.timeline.WithQuery(nextQuery)
				}
				p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsent C"))
				r := runLocation(a, p, ref.Name)
				if r.Status != "accepted" || r.Target.Reference != ref.Name || r.Target.ObjectIDs[0] != ref.OID || len(r.Receipts) != 2 || r.Receipts[0].Effects[0].Kind != "history.location.applied" {
					t.Fatal(r)
				}
				state := a.UIState().Repositories[0].LocationRequest
				if state == nil || state.Commit != ref.OID || state.Reference != ref.Name || state.Phase != "reading" {
					t.Fatal(state)
				}
				done := finishHistorySelection(t, a, q, r)
				if done.Status != "completed" || len(done.Receipts) != 3 || !p.timeline.More() || p.timeline.Start() != 17 || p.timeline.Query().Skip != 17 || p.timeline.Draft().Text() != "unsent C" {
					t.Fatal(done)
				}
				if recent := a.prefs.NavigatorRecent.At(0); recent.Kind != kind || recent.Target != ref.Name {
					t.Fatal(recent)
				}
				if a.UIState().Repositories[0].LocationRequest != nil {
					t.Fatal("stale request summary")
				}
				if !logging && done.ActionID != "" {
					t.Fatal("logging affected execution")
				}
			})
		}
	}
}

func TestHistoryLocationFreezesAcceptedRefAndBindingInBackground(t *testing.T) {
	a, p, q := locationFixture(t)
	s := a.current()
	parent, head := p.timeline.ID(1), p.timeline.ID(0)
	git := func(oid string) {
		t.Helper()
		if out, err := exec.Command("git", "-C", p.repo.Path, "update-ref", "refs/heads/location", oid).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git(parent)
	p.timeline = p.timeline.WithCommits(nil)
	p.timeline = p.timeline.WithGraph(graph.Layout{})
	r := runLocation(a, p, "refs/heads/location")
	if r.Status != "accepted" || len(r.Receipts) != 0 {
		t.Fatal(r)
	}
	binding := a.commands.Execution(r.RequestID).Kernel.Binding.Info()
	git(head) // The live ref moves after acceptance; this execution keeps parent.
	other := newPage(p.repo, "other", "compare")
	s.pages.Append(other)
	a.invokeCommand("page.activate", "test", cmdexec.Address{Page: s.pages.At(1).ID()})
	a.prefs.GitExecutable = "/missing/new-git"
	got := finishHistorySelection(t, a, q, r)
	if got.Status != "completed" || p.CommitID() != parent || s.current() != other {
		t.Fatal(got, p.CommitID())
	}
	for _, task := range got.Tasks {
		if task.Binding == nil || task.Binding.ConfigurationID != binding.ConfigurationID {
			t.Fatal(task)
		}
	}
}

func TestHistoryLocationPureAdmissionAndExplicitBackgroundOwner(t *testing.T) {
	a, p, q := locationFixture(t)
	count := a.commands.Count()
	token := a.UIState().Token
	for _, args := range []tabExample{
		{Target: "refs/heads/location", Revision: p.timeline.ID(0)},
		{Target: "refs/heads/location", Worktree: p.repo.Path + "/changed"},
		{Target: "refs/tags/blob-tag"}, {Target: "HEAD", Page: "closed"}, {Target: "\x00"},
	} {
		r := a.ExecuteUICommand(a.pageCommandRequest("history.locate", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || a.commands.Count() != count || a.UIState().Token != token {
			t.Fatal(r)
		}
	}
	unavailable := &session{repo: p.repo, pages: workspacenav.Of(newPage(p.repo, "unavailable", "history")), unavailable: savedPlaceholder(savedSession{})}
	a.sessions.Append(unavailable)
	a.sessions.SelectAt(1)
	r := runLocation(a, p, "refs/heads/location")
	got := finishHistorySelection(t, a, q, r)
	if got.Status != "completed" || a.current() != unavailable || p.CommitID() != a.sessions.At(0).refs[0].OID {
		t.Fatal(got)
	}
}

func TestHistoryLocationSidebarAndPaletteAreSingleExecutions(t *testing.T) {
	for _, entry := range []string{"sidebar", "palette"} {
		t.Run(entry, func(t *testing.T) {
			a, p, q := locationFixture(t)
			s := a.current()
			var row sideRow
			for _, r := range a.sideRows(s) {
				if r.Target == "refs/heads/location" && r.Kind == "branch" {
					row = r
					break
				}
			}
			if row.Target == "" {
				t.Fatal("missing sidebar fixture")
			}
			count := len(a.actions.Snapshot())
			var result cmdexec.Result
			if entry == "sidebar" {
				result = a.ExecuteUICommand(a.pageCommandRequest("sidebar.navigate", string(cmdexec.EncodeArgs(historyMenuInput{Direction: "activate", Target: sidebar.RowKey(row)}))))
				if s.current().sidebar.Cursor() != sidebar.RowKey(row) || result.Receipts[0].Effects[0].Kind != "sidebar.cursor.applied" {
					t.Fatal(result)
				}
			} else {
				a.navigator = a.navigator.WithOpen(true)
				a.executeNavigator(navCandidate{Kind: "branch", Target: row.Target, Title: "location", Owner: s, Common: p.repo.Identity(), Worktree: p.repo.Path})
				if a.navigator.Open() {
					t.Fatal("palette did not close")
				}
				record := a.actions.Snapshot()[count]
				result, _ = a.UICommandResult(record.Command.RequestID)
				var args feature.Destination
				json.Unmarshal(record.Command.Arguments, &args)
				if record.Command.ID != "history.locate" || args.Repository == "" || args.Page != p.ID() || args.Revision != s.refs[0].OID {
					t.Fatal("pointer-only candidate", record.Command)
				}
			}
			got := finishHistorySelection(t, a, q, result)
			if got.Status != "completed" || len(a.actions.Snapshot()) != count+1 {
				t.Fatal("duplicate/missing command", got)
			}
		})
	}
}

func TestHistoryLocationRefSearchKeepsAppliedQueryAndDraftContract(t *testing.T) {
	a, p, q := locationFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("old draft C"))
	applied := p.timeline.Query()
	r := a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"kind":"ref","query":"refs/heads/location"}`))
	if r.Status != "accepted" || r.Receipts[0].Effects[0].Kind != "history.location.requested" || r.Receipts[0].Effects[0].Before.Reference != "old draft C" {
		t.Fatal(r)
	}
	got := finishHistorySelection(t, a, q, r)
	if got.Status != "completed" || p.timeline.Draft().Kind() != "提交 ID / 引用" || p.timeline.Draft().Text() != "refs/heads/location" || !reflect.DeepEqual(p.timeline.Query(), applied) {
		t.Fatal(got)
	}
	saved := capturePage(p)
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if restored.timeline.Draft().Text() != p.timeline.Draft().Text() || restored.timeline.Draft().Kind() != p.timeline.Draft().Kind() {
		t.Fatal("input not restorable")
	}
}

// Searching for a reference from a tag page changes its search field, not which
// tag it shows, also after a restart and after closing is undone.
func TestTagPageKeepsItsNameWhenItsSearchTextChanges(t *testing.T) {
	a, _, q := locationFixture(t)
	s := a.current()
	const name = "refs/tags/location-tag"
	r := a.ExecuteUICommand(a.pageCommandRequest("tag.open", `{"target":"`+name+`"}`))
	if done := finishHistorySelection(t, a, q, r); done.Status != "completed" {
		t.Fatal(done)
	}
	p := s.current()
	if p.Kind() != "tag" || p.tag.Name() != name {
		t.Fatal(p.Kind(), p.tag.Name())
	}
	r = a.ExecuteUICommand(a.pageCommandRequest("history.search", `{"kind":"ref","query":"refs/heads/location","page":"`+p.ID()+`"}`))
	if done := finishHistorySelection(t, a, q, r); done.Status != "completed" || p.timeline.Draft().Text() != "refs/heads/location" {
		t.Fatal(done, p.timeline.Draft().Text())
	}
	saved := pageSnapshot(p)
	if saved.SearchText != name || saved.Inputs.Text != name || captureInputs(p).Text != "refs/heads/location" {
		t.Fatalf("saved %q and %q", saved.SearchText, saved.Inputs.Text)
	}
	restored := newPage(p.repo, saved.Title, saved.Kind)
	applyPageInputs(restored, saved)
	if restored.tag.Name() != name {
		t.Fatal("restored another tag", restored.tag.Name())
	}
}

func TestPageOpenLocationAfterNavigationRoundTrip(t *testing.T) {
	for _, route := range []string{"page.activate", "repo.activate"} {
		t.Run(route, func(t *testing.T) {
			a, origin, queue := locationFixture(t)
			s := a.current()
			wait := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
			var away, back cmdexec.Address
			if route == "page.activate" {
				readRun(t, a, wait, "todo.open", cmdexec.Empty{})
				away, back = cmdexec.Address{Page: s.current().ID()}, cmdexec.Address{Page: origin.ID()}
			} else {
				other := openOtherNavigationRepo(t, a, wait)
				away, back = cmdexec.Address{Repository: other.repo.Identity()}, cmdexec.Address{Repository: origin.repo.Identity()}
			}
			readRun(t, a, wait, route, back)
			count := s.pages.Len()
			target := origin.timeline.ID(1)
			{
				nextQuery := origin.timeline.Query()
				nextQuery.Text, nextQuery.Kind = "Second", "提交信息"
				origin.timeline = origin.timeline.WithQuery(nextQuery)
			}
			origin.timeline = origin.timeline.WithCommits(slices.Clone(origin.timeline.Commits()[:1]))
			origin.timeline = origin.timeline.WithGraph(graph.Build(origin.timeline.Commits(), nil))
			request := runLocation(a, origin, target)
			if request.Status != "accepted" || len(request.Receipts) != 0 {
				t.Fatal(request)
			}
			readRun(t, a, wait, route, away)
			readRun(t, a, wait, route, back)
			done := wait(request)
			if done.Status != "completed" || a.current() != s || s.current() != origin || s.pages.Len() != count+1 {
				t.Fatalf("late location %s, foreground %s, pages %d", done.Status, s.current().Kind(), s.pages.Len())
			}
			dest := s.pages.At(count)
			facts := presentationFacts(done, "history.location.applied")
			if dest.Kind() != "revision" || dest.CommitID() != target || len(facts) != 1 || facts[0].After.DestinationPageID != dest.ID() {
				t.Fatal("background location lost its result or receipt", done)
			}
		})
	}
}

func TestHistoryLocationOutsideFilterSupersessionAndRestore(t *testing.T) {
	a, p, q := locationFixture(t)
	s := a.current()
	head, parent := p.timeline.ID(0), p.timeline.ID(1)
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = "Second"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Kind = "提交信息"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithCommits(slices.Clone(p.timeline.Commits()[:1]))
	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	applied := p.timeline.Query()
	r := runLocation(a, p, parent)
	got := finishHistorySelection(t, a, q, r)
	dest := s.current()
	if got.Status != "completed" || dest == p || dest.Kind() != "revision" || dest.CommitID() != parent || !reflect.DeepEqual(p.timeline.Query(), applied) {
		t.Fatal(got)
	}
	if a.prefs.NavigatorRecent.At(0).PageKind != "revision" {
		t.Fatal("outside history not recorded")
	}
	s.pages.SelectAt(0)
	p.timeline = p.timeline.WithCommits(nil)
	p.timeline = p.timeline.WithGraph(graph.Layout{})
	p.historyIndex = nil
	old := runLocation(a, p, parent)
	fresh := runLocation(a, p, head)
	latest := finishHistorySelection(t, a, q, fresh)
	canceled, _ := a.UICommandResult(old.RequestID)
	if canceled.Status != "canceled" || latest.Status != "completed" || s.current() != p || p.CommitID() != head {
		t.Fatal(canceled, latest)
	}
	// A snapshot installs the actual result and draft; no execution is saved.
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsent C"))
	saved := capturePage(p)
	b := &App{prefs: defaults()}
	b.prefs.NavigatorRecent = navigator.Records(a.prefs.NavigatorRecent.Save())
	target := newPage(p.repo, "restored", "history")
	owner := &session{repo: p.repo, pages: workspacenav.Of(target)}
	b.sessions = workspacenav.Of(owner)
	queue, _ := gitSettingQueue(t, b)
	target.awaitRestore(&saved)
	before := navigator.Records(b.prefs.NavigatorRecent.Save())
	b.readRestoredPage(owner, target)
	deadline := time.After(10 * time.Second)
	for target.primaryJob.Busy || target.detailJob.Busy || target.fileJob.Busy {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("restore timed out")
		}
	}
	if target.CommitID() != head || target.timeline.Draft().Text() != "unsent C" || b.commands.Count() != 0 || !reflect.DeepEqual(before, b.prefs.NavigatorRecent) {
		t.Fatal("restore replayed location")
	}
	owner.stop()
	if b.bindingFactory != nil {
		b.bindingFactory.Close()
	}
}

func TestHistoryLocationFormLeavesReferenceCASOptional(t *testing.T) {
	a, p, q := locationFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "history.locate"})
	panel := &a.commandPanel
	if panel.Value("revision") != "" || panel.Value("worktree") != p.repo.Path {
		t.Fatal("wrong location defaults", panel.Values())
	}
	panel.State = panel.WithField("target", "refs/heads/location")
	d, _ := findCommand("history.locate")
	raw := a.panelCommandArguments(d.UICommandSpec)
	var fields map[string]json.RawMessage
	json.Unmarshal(raw, &fields)
	if fields["revision"] != nil {
		t.Fatal("implicit CAS serialized", string(raw))
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("history.locate", string(raw)))
	if got := finishHistorySelection(t, a, q, r); got.Status != "completed" || p.CommitID() != a.current().refs[0].OID {
		t.Fatal(got)
	}
	// An explicit CAS is still a saved form draft, never automatically executed.
	panel.State = panel.WithField("revision", p.CommitID())
	saved := a.snapshotCommandPanel()
	var decoded savedCommandPanel
	data, _ := json.Marshal(saved)
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Values["revision"] != p.CommitID() {
		t.Fatal("CAS draft not saved", decoded)
	}
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(decoded)
	if b.commandPanel.Value("revision") != p.CommitID() || b.commands.Count() != 0 {
		t.Fatal("form restoration replayed location")
	}
}
