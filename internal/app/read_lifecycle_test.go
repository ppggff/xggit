package app

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"xggit/internal/feature/navigator"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/workspacenav"
)

func waitReadLifecycle(t *testing.T, a *App, q chan func(), r cmdexec.Result) cmdexec.Result {
	t.Helper()
	deadline := time.After(15 * time.Second)
	for r.Status == "accepted" {
		select {
		case fn := <-q:
			fn()
		case <-deadline:
			t.Fatal("lifecycle did not settle", r)
		}
		r, _ = a.UICommandResult(r.RequestID)
	}
	return r
}

func lifecycleFacts(r cmdexec.Result) []string {
	var out []string
	for _, receipt := range r.Receipts {
		for _, effect := range receipt.Effects {
			// This helper asserts the earlier model-stage order; K2-L body
			// publications are checked separately with their actual identities.
			if feature.BodyFact.In(effect.After) == nil {
				out = append(out, effect.Kind)
			}
		}
	}
	return out
}

func TestReadLifecycleRepositoryInstallBindingAndCatalogReuse(t *testing.T) {
	a, p, _ := readingFixture(t)
	a.current().stop()
	a.sessions = workspacenav.Tabs[*session]{}
	catalogLoadForTest(t, a)
	t.Cleanup(func() {
		for _, s := range a.sessions.All() {
			s.stop()
		}
	})
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Path: p.repo.Path}))))
	if r.Status != "accepted" || r.Target.Owner.RepoIdentity != "" || a.sessions.Len() != 0 {
		t.Fatal("discovery borrowed a foreground owner or installed before read", r)
	}
	binding := a.openJob.Binding.Info()
	git := a.prefs.GitExecutable
	a.prefs.GitExecutable = "/nonexistent/k2j-git"
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "completed" || a.sessions.Len() != 1 || !reflect.DeepEqual(lifecycleFacts(r), []string{"repository.installed"}) || len(a.current().current().timeline.Commits()) == 0 {
		t.Fatal(r)
	}
	for _, task := range r.Tasks {
		if task.Binding == nil || *task.Binding != binding {
			t.Fatal("discovery/catalog sync redirected a continuation", task)
		}
	}
	fact := feature.LifecycleFact.In(r.Receipts[0].Effects[0].After)
	if fact.SourceID == "" || fact.Repository != p.repo.Identity() || fact.PageID != a.current().current().id {
		t.Fatal("missing discovered identity", fact)
	}
	fact.Head = "external"
	copy, _ := a.UICommandResult(r.RequestID)
	if feature.LifecycleFact.In(copy.Receipts[0].Effects[0].After).Head != p.repo.Head {
		t.Fatal("mutable lifecycle receipt")
	}
	a.prefs.GitExecutable = git
	r = waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("catalog.activate", string(cmdexec.EncodeArgs(cmdexec.Args{Repository: a.repositoryCommandKey(a.current())})))))
	if r.Status != "completed" || a.sessions.Len() != 1 || len(r.Receipts) != 0 || len(r.Tasks) != 0 {
		t.Fatal("already active cached source invented an activation or read", r)
	}
}

func TestReadLifecycleOpenCancelAndReplacementRejectLateInstall(t *testing.T) {
	for _, mode := range []string{"cancel", "replacement"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			a.current().stop()
			a.sessions = workspacenav.Tabs[*session]{}
			q := fileSelectionQueue(a)
			r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Path: p.repo.Path}))))
			var old func()
			select {
			case old = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("open callback missing")
			}
			var next cmdexec.Result
			if mode == "cancel" {
				next = a.ExecuteUICommand(a.pageCommandRequest("task.cancel", `{"job":"open-repository"}`))
			} else {
				next = a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Path: p.repo.Path}))))
			}
			old()
			done, _ := a.UICommandResult(r.RequestID)
			if done.Status != "canceled" || len(done.Receipts) != 0 || a.sessions.Len() != 0 {
				t.Fatal("retired discovery installed", done)
			}
			if mode == "replacement" {
				if result := waitReadLifecycle(t, a, q, next); result.Status != "completed" || a.sessions.Len() != 1 {
					t.Fatal(result)
				}
				a.current().stop()
			}
		})
	}
}

func TestReadLifecycleCrossWorktreeDiscoveryKeepsOneExecution(t *testing.T) {
	a, p, _ := readingFixture(t)
	dir := filepath.Join(t.TempDir(), "linked")
	cmd := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", dir, p.repo.Head)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	q := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Path: dir})))))
	if r.Status != "completed" || a.sessions.Len() != 1 || a.current().repo.Path != dir || !reflect.DeepEqual(lifecycleFacts(r), []string{"repository.activated", "repository.worktree.applied"}) {
		t.Fatal("cross-worktree continuation lost its application scope", r)
	}
	for _, task := range r.Tasks {
		if task.ExecutionID != r.RequestID || task.Status != "ok" || *task.Binding != *r.Tasks[0].Binding {
			t.Fatal(task)
		}
	}
	a.current().stop()
}

func TestReadLifecycleWorktreeOpenKeepsNewForegroundPage(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	dir := filepath.Join(t.TempDir(), "linked")
	cmd := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", dir, p.repo.Head)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	q := newPage(p.repo, "keep foreground", "tag")
	s.pages.Append(q)
	queue := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(cmdexec.Args{Path: dir}))))
	// A user tab activation while discovery is still pending supersedes focus,
	// without canceling the independent target repository's metadata read.
	a.ExecuteUICommand(a.pageCommandRequest("page.activate", string(cmdexec.EncodeArgs(cmdexec.Args{Page: q.id}))))
	r = waitReadLifecycle(t, a, queue, r)
	if r.Status != "completed" || s.current() != q {
		t.Fatal("worktree open stole the new content tab", r)
	}
	s.stop()
}

func TestReadLifecycleRefreshBackgroundAndRetiredTargets(t *testing.T) {
	for _, mode := range []string{"background", "closed", "epoch"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			p.files, p.timeline = p.files.WithOptions(p.files.Options().WithFilter("unsubmitted filter")), p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted query"))
			other := newPage(p.repo, "other", "tag")
			s.pages.Append(other)
			s.pages.SelectAt(1)
			q := fileSelectionQueue(a)
			oldRepo := p.repo
			r := a.ExecuteUICommand(a.pageCommandRequest("page.refresh", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id, Repository: p.repo.Identity()}))))
			if r.Status != "accepted" || s.current() != other {
				t.Fatal(r)
			}
			if mode == "closed" {
				s.pages = workspacenav.Of(other)
				s.pages.SelectAt(0)
				s.workPages = map[string]*page{p.repo.Path: p}
			}
			if mode == "epoch" {
				s.commandEpoch++
			}
			r = waitReadLifecycle(t, a, q, r)
			if mode == "background" {
				if r.Status != "completed" || s.current() != other || p.timeline.Draft().Text() != "unsubmitted query" || p.files.Options().Filter() != "unsubmitted filter" || r.Receipts[0].Effects[0].Kind != "repository.refreshed" {
					t.Fatal(r)
				}
			} else if r.Status != "canceled" || p.repo != oldRepo || len(r.Receipts) != 0 {
				t.Fatal("retired refresh published", r)
			}
		})
	}
}

func TestReadLifecycleRecentRebuildAndReuseFacts(t *testing.T) {
	for _, kind := range []string{"compare", "search", "tag", "revision"} {
		t.Run(kind, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			v := typedRecentFixture(t, a, kind)
			r := readRun(t, a, wait, "navigation.recent.open", cmdexec.Args{Target: navigator.RecordID(v)})
			p := a.current().current()
			if p == origin || r.Receipts[0].Effects[0].Kind != "page.rebuilt" || feature.LifecycleFact.In(r.Receipts[0].Effects[0].After).PageID != p.id {
				t.Fatal(r)
			}
			r = readRun(t, a, wait, "navigation.recent.open", cmdexec.Args{Target: navigator.RecordID(v)})
			if len(r.Tasks) != 0 || !reflect.DeepEqual(lifecycleFacts(r), []string{"page.activated"}) {
				t.Fatal("reuse manufactured another read", r)
			}
			if kind == "search" {
				applied := p.search.Query().Text
				p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted different search"))
				r = readRun(t, a, wait, "page.refresh", cmdexec.Args{})
				if p.timeline.Draft().Text() != "unsubmitted different search" || p.search.Query().Text != applied {
					t.Fatal("refresh submitted a draft", r)
				}
			}
		})
	}
}

func TestReadLifecycleReadonlyRecoveryAndPanelDoNotReplay(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	saved := capturePage(p)
	q := newPage(p.repo, "cold", "history")
	q.awaitRestore(&saved)
	s.pages.Append(q)
	queue := fileSelectionQueue(a)
	count := len(a.commands.order)
	a.readRestoredPage(s, q)
	// Retire the actual tab while retaining its worktree cache pointer.
	s.pages = workspacenav.Restore(s.pages.Snapshot()[:1], 0)
	s.workPages = map[string]*page{"retired": q}
	fileSelectionApply(t, queue)
	if !q.restoring() || q.repo != p.repo || len(a.commands.order) != count {
		t.Fatal("retired restoration published or dispatched")
	}
	openTestPanel(t, a, "commands.open", cmdexec.Args{Target: "page.refresh"})
	a.commands.panel.State = a.commands.panel.WithField("page", "unsubmitted page")
	draft := a.snapshotCommandPanel()
	b := &App{prefs: defaults()}
	b.restoreCommandPanel(draft)
	if b.commands.panel.ID() != "page.refresh" || b.commands.panel.Value("page") != "unsubmitted page" || len(b.commands.executions) != 0 {
		t.Fatal("lifecycle draft replayed")
	}
}

func TestReadLifecycleRefreshColdCrossWorktreePage(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	dir := filepath.Join(t.TempDir(), "linked")
	cmd := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", dir, p.repo.Head)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	q := newPage(p.repo, "cold file", "file")
	saved := capturePage(p)
	saved.PageID, saved.Kind, saved.Path = q.id, "file", dir
	saved.Query.Tips, saved.Query.Path = []string{p.repo.Head}, "README.md"
	saved.SourceRev, saved.CurrentPath = p.repo.Head, "README.md"
	q.awaitRestore(&saved)
	s.pages.Append(q)
	queue := fileSelectionQueue(a)
	r := waitReadLifecycle(t, a, queue, a.ExecuteUICommand(a.pageCommandRequest("page.refresh", string(cmdexec.EncodeArgs(cmdexec.Args{Page: q.id})))))
	if r.Status != "completed" || q.repo.Path != dir || q.restoring() || q.timeline.Len() == 0 || !reflect.DeepEqual(lifecycleFacts(r), []string{"page.restored"}) {
		t.Fatal("cross-worktree restoration lost its continuation", r)
	}
	s.stop()
}
