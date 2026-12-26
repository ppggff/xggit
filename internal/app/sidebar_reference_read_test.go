package app

import (
	"context"
	"github.com/egoist/mygo/ui"
	"reflect"
	"testing"

	"xggit/internal/workspacenav"
)

func TestSidebarProjectionDoesNotStartDerivedGitRead(t *testing.T) {
	a, _, _ := readingFixture(t)
	owner := a.current()
	owner.current().sidebar = owner.current().sidebar.WithMode("仅引用")
	_ = fileSelectionQueue(a)
	roots, generation := len(a.commands.order), owner.current().referenceJob.Seq
	_ = ui.NewTester(func(c *ui.Context) { a.sidebar(c, owner) }, 400, 700)
	if owner.current().referenceJob.Seq != generation || owner.current().referenceJob.Busy || len(a.commands.order) != roots {
		t.Fatal("rendering started a Git task or user operation")
	}
}
func TestSidebarReferenceReadHasOwnBindingAndActualMembership(t *testing.T) {
	a, p, _ := readingFixture(t)
	owner := a.current()
	owner.current().sidebar = owner.current().sidebar.WithMode("仅引用")
	q := fileSelectionQueue(a)
	refs, readErr := p.repo.Refs(context.Background())
	if readErr != nil {
		t.Fatal(readErr)
	}
	owner.refs = refs
	query := cloneUIQuery(p.timeline.Query())
	query.Skip, query.Limit = 0, 0
	expected, err := p.repo.HistoryReferences(context.Background(), query, owner.refs)
	if err != nil {
		t.Fatal(err)
	}
	if len(expected) == 0 {
		t.Fatal("actual filtered reference fixture was empty")
	}
	bad := a.gitExecutor()
	bad.Executable = "/xggit-unrelated-executor-must-not-run"
	a.taskExecutor = &bad
	roots := len(a.commands.order)
	a.maintainSidebarReferenceReads()
	if !owner.current().referenceJob.Busy || owner.current().referenceJob.Command != nil || owner.current().referenceJob.Binding == nil || owner.current().referenceJob.Executor.Executable == bad.Executable || len(a.commands.order) != roots {
		t.Fatal("derived reading borrowed unrelated execution or binding")
	}
	receiveProfileCallback(t, q)()
	if owner.current().referenceJob.Busy || owner.current().referenceJob.Err != "" || !reflect.DeepEqual(expected, owner.current().membership.Visible()) || len(a.commands.order) != roots {
		t.Fatal("actual reference membership not installed", owner.current().referenceJob.Err, owner.current().membership.Visible(), expected)
	}
	generation := owner.current().referenceJob.Seq
	a.maintainSidebarReferenceReads()
	if owner.current().referenceJob.Seq != generation {
		t.Fatal("same accepted query restarted derived task")
	}
}
func TestSidebarReferenceReadLateResultCannotReplaceChangedPageOrQuery(t *testing.T) {
	for _, change := range []string{"instance", "query", "run", "repository", "mode"} {
		t.Run(change, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			owner := a.current()
			owner.current().sidebar = owner.current().sidebar.WithMode("仅引用")
			q := fileSelectionQueue(a)
			roots := len(a.commands.order)
			a.maintainSidebarReferenceReads()
			callback := receiveProfileCallback(t, q)
			switch change {
			case "instance":
				p.commandInstance++
			case "query":
				{
					nextQuery := p.timeline.Query()
					nextQuery.Text = "replacement applied query"
					p.timeline = p.timeline.WithQuery(nextQuery)
				}
			case "run":
				a.commands.run = "new-run"
			case "repository":
				a.sessions = workspacenav.Tabs[*session]{}
			case "mode":
				owner.current().sidebar = owner.current().sidebar.WithMode("全部")
			}
			callback()
			if owner.current().membership.Visible() != nil || len(a.commands.order) != roots {
				t.Fatal("late reference result changed replacement state")
			}
		})
	}
}
func TestSidebarReferenceReadCancellationRejectsQueuedResultAndRestartsExplicitLifetime(t *testing.T) {
	a, _, _ := readingFixture(t)
	owner := a.current()
	owner.current().sidebar = owner.current().sidebar.WithMode("仅引用")
	q := fileSelectionQueue(a)
	a.maintainSidebarReferenceReads()
	late := receiveProfileCallback(t, q)
	generation := owner.current().referenceJob.Seq
	owner.current().sidebar = owner.current().sidebar.WithMode("全部")
	a.maintainSidebarReferenceReads()
	late()
	if owner.current().referenceJob.Busy || owner.current().membership.Key() != "" || owner.current().membership.Visible() != nil || owner.current().referenceJob.Seq == generation {
		t.Fatal("leaving reference mode retained old read")
	}
	owner.current().sidebar = owner.current().sidebar.WithMode("仅引用")
	a.maintainSidebarReferenceReads()
	receiveProfileCallback(t, q)()
	if owner.current().referenceJob.Err != "" || owner.current().membership.Visible() == nil {
		t.Fatal("new derived lifetime could not read after cancellation", owner.current().referenceJob.Err)
	}
}

func TestSidebarReferenceLateFailureCannotPublishIntoReplacement(t *testing.T) {
	for _, change := range []string{"instance", "query", "configuration"} {
		t.Run(change, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			owner := a.current()
			owner.current().sidebar = owner.current().sidebar.WithMode("仅引用")
			q := fileSelectionQueue(a)
			a.prefs.GitExecutable = "/xggit-nonexistent-derived-git"
			roots := len(a.commands.order)
			a.maintainSidebarReferenceReads()
			late := receiveProfileCallback(t, q)
			switch change {
			case "instance":
				p.commandInstance++
			case "query":
				{
					nextQuery := p.timeline.Query()
					nextQuery.Text = "replacement query"
					p.timeline = p.timeline.WithQuery(nextQuery)
				}
			case "configuration":
				a.prefs.GitExecutable = ""
			}
			late()
			if owner.current().referenceJob.Err != "" || owner.current().membership.Visible() != nil || len(a.commands.order) != roots {
				t.Fatal("old failure poisoned replacement through generic settlement", owner.current().referenceJob.Err)
			}
		})
	}
}
func TestSidebarReferenceLoadingOrRestoringTargetImmediatelyCancelsOldLifetime(t *testing.T) {
	for _, restoring := range []bool{false, true} {
		t.Run(map[bool]string{false: "loading", true: "restore"}[restoring], func(t *testing.T) {
			a, p, _ := readingFixture(t)
			owner := a.current()
			owner.current().sidebar = owner.current().sidebar.WithMode("仅引用")
			q := fileSelectionQueue(a)
			a.maintainSidebarReferenceReads()
			late := receiveProfileCallback(t, q)
			generation := owner.current().referenceJob.Seq
			stopped := false
			cancel := owner.current().referenceJob.Cancel
			owner.current().referenceJob.Cancel = func() { stopped = true; cancel() }
			if restoring {
				p.awaitRestore(&savedPage{})
			} else {
				replacement := newPage(p.repo, "replacement", "history")
				replacement.primaryJob.Busy = true
				owner.pages.Append(replacement)
				owner.pages.SelectAt(owner.pages.Len() - 1)
			}
			a.maintainSidebarReferenceReads()
			if !stopped || owner.current().referenceJob.Busy || owner.current().referenceJob.Seq == generation || owner.current().membership.Key() != "" {
				t.Fatal("new target loading retained old IO lifetime")
			}
			late()
			if owner.current().membership.Visible() != nil || owner.current().referenceJob.Err != "" {
				t.Fatal("old result entered loading/recovered target")
			}
		})
	}
}
