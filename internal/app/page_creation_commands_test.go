package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"xggit/internal/feature/sidebar"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func creationGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(args, err, string(out))
	}
}

func creationStash(t *testing.T, a *App, p *page) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("stash content\n"), 0600); err != nil {
		t.Fatal(err)
	}
	creationGit(t, p.repo.Path, "stash", "push", "-m", "creation fixture")
	refs, err := p.repo.Stashes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a.current().stashes = refs
}

func TestPageCreationCommandsPublishAndKeepRepositoryReadonly(t *testing.T) {
	for _, id := range []string{"file.history", "file.blame", "workspace.open", "code.search", "stash.open", "submodule.open", "comparison.pin", "artifact.open", "results.open", "identity.search", "search.replay"} {
		t.Run(id, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			s := a.current()
			args := historyExample{}
			want := ""
			switch id {
			case "file.history", "file.blame":
				args.Path, args.Revision = "README.md", origin.repo.Head
				want = "file"
				if id == "file.blame" {
					want = "blame"
				}
			case "workspace.open":
				want = "working"
				os.WriteFile(filepath.Join(origin.repo.Path, "other.txt"), []byte("uncommitted\n"), 0600)
			case "code.search":
				args.Query, args.Regexp = cmdexec.Text("n.w"), cmdexec.Bool(true)
				want = "search"
			case "stash.open":
				creationStash(t, a, origin)
				args.Target = s.stashes[0].Name
				want = "stash"
			case "submodule.open":
				creationGit(t, origin.repo.Path, "update-index", "--add", "--cacheinfo", "160000,"+origin.repo.Head+",vendor/lib")
				creationGit(t, origin.repo.Path, "commit", "-m", "gitlink")
				readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
				args.Path, args.Revision = "vendor/lib", s.repo.Head
				want = "compare"
			case "comparison.pin":
				readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "commit"})
				readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{origin.timeline.ID(0), origin.timeline.ID(1)}})
				want = "compare"
			case "artifact.open":
				args.Kind = "diff"
				want = "artifact"
			case "results.open":
				want = "revision"
			case "identity.search":
				args.Kind, args.Query, args.Name = "author", cmdexec.Text("<reading@example.test>"), "Reading Fixture"
				want = "revision"
			case "search.replay":
				records := a.prefs.Searches[recordKey(origin.repo)]
				if len(records) == 0 {
					t.Fatal("missing saved search fixture")
				}
				args.Target = records[0].ID
				want = "revision"
			}
			origin.timeline = origin.timeline.WithDraft(origin.timeline.Draft().WithText("unsubmitted origin draft"))
			before := viewerFingerprint(t, origin.repo.Path)
			r := readRun(t, a, wait, id, args)
			p := s.current()
			if p == origin || string(p.Kind()) != want || len(r.Receipts) == 0 || r.Receipts[0].Effects[0].Kind != "page.created" || origin.timeline.Draft().Text() != "unsubmitted origin draft" {
				t.Fatal(r)
			}
			created := feature.LifecycleFact.In(r.Receipts[0].Effects[0].After)
			if created.PageID != p.ID() || created.PageKind != want {
				t.Fatal("creation fact target differs", created)
			}
			for _, task := range r.Tasks {
				if task.ExecutionID != r.RequestID || task.Status != "ok" {
					t.Fatal(task)
				}
			}
			if id == "code.search" && (!p.timeline.Draft().Regexp() || len(p.search.Matches()) == 0) {
				t.Fatal("lost regexp or matches")
			}
			if id == "artifact.open" && len(p.fileBody.Text()) == 0 || id == "file.blame" && len(p.blame.Lines()) == 0 {
				t.Fatal("mandatory reading did not finish")
			}
			if !reflect.DeepEqual(before, viewerFingerprint(t, origin.repo.Path)) {
				t.Fatal("read command changed repository")
			}
			switch id {
			case "file.history", "file.blame", "workspace.open", "stash.open", "submodule.open", "comparison.pin", "artifact.open":
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
				again := readRun(t, a, wait, id, args)
				if s.current() != p || s.pages.Len() != 2 || again.Receipts[0].Effects[0].Kind != "page.activated" {
					t.Fatal("reopening did not reuse the original page", id, s.pages.Len())
				}
			}
			encoded, _ := json.Marshal(capturePage(p))
			var snapshot savedPage
			if err := json.Unmarshal(encoded, &snapshot); err != nil || snapshot.PageID != p.ID() {
				t.Fatal("creation snapshot lost identity", err)
			}
		})
	}
}

func TestPageCreationBackgroundAndRetiredSource(t *testing.T) {
	for _, mode := range []string{"background", "closed", "epoch"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			creationStash(t, a, p)
			other := newPage(p.repo, "foreground", "tag")
			s.pages.Append(other)
			queue := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("stash.open", string(cmdexec.EncodeArgs(tabExample{Target: s.stashes[0].Name}))))
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			var callback func()
			select {
			case callback = <-queue:
			case <-time.After(10 * time.Second):
				t.Fatal("missing stash read")
			}
			a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: other.ID()}))))
			s.workJob = cmdexec.Slot{Busy: true}
			s.locateJob = cmdexec.Slot{Busy: true}
			s.recentJob = cmdexec.Slot{Busy: true}
			if mode == "closed" {
				s.pages = workspacenav.Of(other)
				s.pages.SelectAt(0)
				s.workPages = map[string]*page{"retired": p}
			}
			if mode == "epoch" {
				s.commandEpoch++
			}
			callback()
			r, _ = a.UICommandResult(r.RequestID)
			r = waitReadLifecycle(t, a, queue, r)
			if mode == "background" {
				if r.Status != "completed" || s.pages.Len() != 3 || s.current() != other || !s.workJob.Busy || !s.locateJob.Busy || !s.recentJob.Busy {
					t.Fatal("background creation disturbed foreground", r)
				}
			} else if r.Status != "canceled" || len(r.Receipts) != 0 {
				t.Fatal("retired source published", r)
			}
			s.stop()
		})
	}
}

func TestPageCreationPageOwnedFileAndRecordedOtherWorktree(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	linked := filepath.Join(t.TempDir(), "linked")
	creationGit(t, p.repo.Path, "worktree", "add", "--detach", linked, p.repo.Head)
	r, err := gitread.Open(context.Background(), linked)
	if err != nil {
		t.Fatal(err)
	}
	q := newPage(r, "other worktree source", "compare")
	q.installPageState(q.WithRevision(r.Head))
	q.installPageState(q.WithPath("README.md"))
	{
		updatedComparison := q.Comparison()
		updatedComparison.New = r.Head
		q.installPageState(q.WithComparison(updatedComparison))
	}
	s.pages.Append(q)
	s.pages.SelectAt(1)
	readRun(t, a, wait, "file.blame", tabExample{Repository: s.repo.Identity(), Page: q.ID(), Path: "README.md", Revision: r.Head})
	if s.current().repo.Path != r.Path || s.repo.Path == r.Path {
		t.Fatal("page-owned file read used session worktree")
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	if s.current().repo.Path != r.Path || s.current().Kind() != "working" {
		t.Fatal("workspace did not use explicit source worktree")
	}
	a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))))
	record := search.Record{Worktree: r.Path, Mode: "history", Query: gitread.Query{Tips: []string{r.Head}, Text: "First", Kind: "提交信息"}}
	record.ID = record.Identified().ID
	a.prefs.Searches[recordKey(s.repo)] = []search.Record{record}
	result := readRun(t, a, wait, "search.replay", searchExample{Target: record.ID})
	if result.Target.Owner.RepoIdentity != "" || s.current().repo.Path != r.Path || len(s.current().timeline.Commits()) == 0 {
		t.Fatal("cross-worktree replay lost destination", result)
	}
	for _, task := range result.Tasks {
		if *task.Binding != *result.Tasks[0].Binding {
			t.Fatal("replay binding changed", task)
		}
	}
}

func TestPageCreationSidebarAndNestedCodeSearchKeepOneCommand(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	rows, _ := a.sidebarRowsSnapshot(s)
	key := ""
	for _, row := range rows {
		if row.Kind == "working" {
			key = sidebar.RowKey(row)
			break
		}
	}
	if key == "" {
		t.Fatal("missing working row")
	}
	count := a.commands.Len()
	r := readRun(t, a, wait, "sidebar.navigate", sidebarInput{Direction: "activate", Target: key})
	if a.commands.Len() != count+1 || s.current().Kind() != "working" || !reflect.DeepEqual(lifecycleFacts(r), []string{"sidebar.cursor.applied", "page.created"}) || p.sidebar.Cursor() != key {
		t.Fatal("sidebar nested or bypassed creation", r)
	}
	a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))))
	count = a.commands.Len()
	r = readRun(t, a, wait, "history.search", historyMenuInput{Kind: "code", Query: cmdexec.Text("new"), Regexp: cmdexec.Bool(false)})
	if a.commands.Len() != count+1 || r.CommandID != "history.search" || s.current().Kind() != "search" || !reflect.DeepEqual(lifecycleFacts(r), []string{"history.inputs.applied", "page.created"}) {
		t.Fatal("code search nested or bypassed", r)
	}
}

func TestPageCreationIdentityRejectionRecoveryAndQueryPurity(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("draft identity"))
	readRun(t, a, wait, "identity.search", historyMenuInput{Kind: "author", Query: cmdexec.Text("<reading@example.test>"), Name: "Reading", Mode: "current"})
	if p.timeline.Draft().Text() != "<reading@example.test>" || p.timeline.Query().Kind != "作者" {
		t.Fatal("current identity inputs not applied")
	}
	readRun(t, a, wait, "file.blame", tabExample{Path: "README.md", Revision: p.repo.Head})
	blame := s.current()
	before := a.UIState().Token
	draft := blame.timeline.Draft().Text()
	r := a.ExecuteUICommand(a.pageCommandRequest("identity.search", string(cmdexec.EncodeArgs(termExample{Kind: "author", Query: cmdexec.Text("rejected"), Mode: "current"}))))
	if r.Status != "rejected" || blame.timeline.Draft().Text() != draft || a.UIState().Token != before {
		t.Fatal("rejected identity changed model", r)
	}
	state := a.UIState()
	if len(state.Repositories[0].SearchRecords) == 0 {
		t.Fatal("saved search targets missing from query")
	}
	state.Repositories[0].SearchRecords[0].ID = "external"
	if a.UIState().Repositories[0].SearchRecords[0].ID == "external" || a.UIState().Token != before {
		t.Fatal("query aliased or mutated state")
	}
	for _, id := range []string{"artifact.open", "identity.search", "stash.open", "search.replay", "results.open", "comparison.pin", "submodule.open"} {
		openTestPanel(t, a, "commands.open", formExample{Target: id})
		a.commandPanel.State = a.commandPanel.WithField("page", "unsubmitted page")
		snapshot := a.snapshotCommandPanel()
		b := &App{prefs: defaults()}
		b.restoreCommandPanel(snapshot)
		if b.commandPanel.ID() != id || b.commandPanel.Value("page") != "unsubmitted page" || b.commands.Count() != 0 {
			t.Fatal("command draft replayed", id)
		}
	}
	a.selectPanelCommand("identity.search")
	if a.commandPanel.Value("mode") != "new" || a.commandPanel.Value("kind") != "author" {
		t.Fatal("identity defaults differ")
	}
}

func TestPageCreationBackgroundHistoryKeepsForegroundJobs(t *testing.T) {
	for _, id := range []string{"file.history", "results.open", "identity.search", "search.replay"} {
		t.Run(id, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			q := newPage(p.repo, "foreground", "tag")
			s.pages.Append(q)
			s.pages.SelectAt(1)
			s.workJob = cmdexec.Slot{Busy: true}
			s.locateJob = cmdexec.Slot{Busy: true, Err: "keep location"}
			s.recentJob = cmdexec.Slot{Busy: true}
			args := historyExample{Page: p.ID()}
			switch id {
			case "file.history":
				args.Path, args.Revision = "README.md", p.repo.Head
			case "identity.search":
				args.Kind, args.Query = "author", cmdexec.Text("Reading")
			case "search.replay":
				args.Target = a.prefs.Searches[recordKey(p.repo)][0].ID
			}
			r := readRun(t, a, wait, id, args)
			if s.current() != q || !s.workJob.Busy || !s.locateJob.Busy || s.locateJob.Err != "keep location" || !s.recentJob.Busy {
				t.Fatal("background history canceled newer work", r)
			}
			s.stop()
		})
	}
}

func TestPageCreationExplicitStashUsesSourceWorktree(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	creationStash(t, a, p)
	linked := filepath.Join(t.TempDir(), "linked")
	creationGit(t, p.repo.Path, "worktree", "add", "--detach", linked, p.repo.Head)
	r, err := gitread.Open(context.Background(), linked)
	if err != nil {
		t.Fatal(err)
	}
	q := newPage(r, "other worktree", "compare")
	s.pages.Append(q)
	s.pages.SelectAt(1)
	result := readRun(t, a, wait, "stash.open", tabExample{Page: q.ID(), Target: s.stashes[0].Name})
	if result.Target.Owner.Worktree != r.Path || s.current().repo.Path != r.Path || s.current().Kind() != "stash" {
		t.Fatal("stash ignored its explicit source worktree", result)
	}
}

func TestPageCreationMainRestoresCancellationAndNavigationFacts(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	q := newPage(p.repo, "other", "tag")
	s.pages.Append(q)
	s.pages.SelectAt(1)
	a.openJob = cmdexec.Slot{Busy: true}
	s.workJob = cmdexec.Slot{Busy: true}
	s.locateJob = cmdexec.Slot{Busy: true}
	s.recentJob = cmdexec.Slot{Busy: true}
	readRun(t, a, wait, "history.main", cmdexec.Empty{})
	if s.current() != p || a.openJob.Busy || s.workJob.Busy || s.locateJob.Busy || s.recentJob.Busy {
		t.Fatal("main history left steering work alive")
	}
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "commit"})
	first, second := p.timeline.ID(1), p.timeline.ID(0)
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{first}})
	one := currentVisit(p)
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{second}})
	two := currentVisit(p)
	s.navigation = trailFixture([]visit{one, two}, 1)
	r := a.ExecuteUICommand(a.pageCommandRequest("navigation.back", `{}`))
	if r.Status != "accepted" || p.CommitID() != first || feature.LifecycleFact.In(r.Receipts[0].Effects[0].After).Revision != first || !p.timeline.Selected().Has(first) {
		t.Fatal("navigation receipt/model describe the old target", r)
	}
	if saved := capturePage(p); saved.Commit != first || saved.CurrentPath != "" {
		t.Fatal("pending navigation saved old reading as target", saved.CurrentPath)
	}
	if done := wait(r); done.Status != "completed" {
		t.Fatal(done)
	}
	r = readRun(t, a, wait, "navigation.forward", cmdexec.Empty{})
	if feature.LifecycleFact.In(r.Receipts[0].Effects[0].After).Revision != second || p.CommitID() != second {
		t.Fatal(r)
	}
}

func TestPageCreationSearchIconAndRunUseStableCommands(t *testing.T) {
	a, _, wait := readingFixture(t)
	s := a.current()
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
	p := s.current()
	count := a.commands.Len()
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.matchesView(c, s, p) }, 1000, 700)
	if err := tt.Click("所选结果在新标签页打开"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != count+1 {
		t.Fatal("new-tab icon bypassed command")
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	r = wait(r)
	if r.CommandID != "results.open" || r.Status != "completed" || r.Receipts[0].Effects[0].Kind != "page.created" {
		t.Fatal(r)
	}
	a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))))
	pages := s.pages.Len()
	r = readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "code"})
	if len(p.search.Matches()) != 0 || s.pages.Len() != pages || !reflect.DeepEqual(lifecycleFacts(r), []string{"history.inputs.applied"}) {
		t.Fatal("in-page search created a page or failed clear", r)
	}
}

func TestPageCreationDelayedSamePageKeepsNewerLocation(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	creationStash(t, a, p)
	queue := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("stash.open", string(cmdexec.EncodeArgs(tabExample{Target: s.stashes[0].Name}))))
	var callback func()
	select {
	case callback = <-queue:
	case <-time.After(10 * time.Second):
		t.Fatal("missing callback")
	}
	// A later request can still be pending, before it changes the visible row.
	s.locateJob.Stop()
	s.locateJob.Busy = true
	callback()
	r, _ = a.UICommandResult(r.RequestID)
	r = waitReadLifecycle(t, a, queue, r)
	if r.Status != "completed" || s.current() != p || !s.locateJob.Busy || s.pages.Len() != 2 {
		t.Fatal("delayed creation canceled a later same-page location", r)
	}
	s.stop()
}

func TestComparisonPinFormChecksBoundPage(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "commit"})
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(0), p.timeline.ID(1)}})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	other := s.current()
	d, _ := a.formDefinition("comparison.pin")
	a.selectPanelCommand(d.ID)
	bind := func(target *page) {
		a.commandPanel.State = a.commandPanel.WithField("page", target.ID())
		a.bindPanelPage()
	}
	bind(p)
	if reason := a.commandFormDisabled(d); reason != "" {
		t.Fatal("valid explicit target disabled", reason)
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	bind(other)
	if a.commandFormDisabled(d) == "" {
		t.Fatal("empty target inherited foreground selection")
	}
}
