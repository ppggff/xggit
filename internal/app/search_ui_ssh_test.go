package app

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/workspacenav"
)

// Actual OpenSSH/native Git in an owned clone, plus in-process SDK controls.
// This is not macOS window acceptance or daily-app delivery evidence.
func TestSearchUIRealSSHFailureCancelContextAndSnapshotRetry(t *testing.T) {
	f, dir := ownedCatalogReadSSHFixture(t, "search-ui")
	owned := sshRecoveryShellQuote(dir)
	repo := dir + "/repository"
	quoted := sshRecoveryShellQuote(repo)
	wrapper := "#!/bin/sh\nroot=$(dirname \"$0\")\nmode=$(cat \"$root/mode\")\nphase=other\ncase \" $* \" in *' grep '*) phase=grep;;*' cat-file '*) phase=context;;esac\ncase \"$phase:$mode\" in grep:grep-fail|context:context-fail) printf 'owned search failure\\n' >&2;exit 7;;grep:grep-slow|context:context-slow) printf '%s\\n' \"$$\" >> \"$root/ready\";exec /bin/sleep 30;;esac\nexec /usr/bin/git \"$@\"\n"
	f.remote(t, "set -eu\n/usr/bin/git clone --no-hardlinks --quiet -- "+sshRecoveryShellQuote(f.Repo)+" "+quoted+"\nfor name in a-search.txt z-search.txt;do i=0;while test $i -lt 180;do printf 'needle row %s\\n' \"$i\";i=$((i+1));done > "+quoted+"/\"$name\";done\n/usr/bin/git -C "+quoted+" -c core.hooksPath=/dev/null add a-search.txt z-search.txt\n/usr/bin/git -C "+quoted+" -c user.name=SearchFixture -c user.email=search@example.test -c commit.gpgsign=false -c core.hooksPath=/dev/null commit -qm search-ui\nprintf '%s' "+sshRecoveryShellQuote(wrapper)+" > "+owned+"/git\nchmod 700 "+owned+"/git")
	a, _, _ := operationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	ensureUndoStorage(t, a)
	// Assemble the same catalog-before-open lifecycle as production.
	a.loadCatalog()
	if a.catalog.Broken() != "" {
		t.Fatal(a.catalog.Broken())
	}
	if a.catalog.Store() != nil {
		t.Cleanup(a.catalog.Store().Close)
	}
	q := fileSelectionQueue(a)
	t.Cleanup(func() {
		a.cancelUICommands()
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	run := func(id string, args cmdexec.Args) cmdexec.Result {
		t.Helper()
		return waitReadLifecycle(t, a, q, a.ExecuteUICommand(a.pageExportRequest(id, args)))
	}
	opened := run("repo.ssh.open", cmdexec.Args{Host: f.Host, Path: repo, Git: dir + "/git", Adapter: "ssh-native"})
	if opened.Status != "completed" {
		t.Fatal(opened.Status, opened.Error)
	}
	initial := run("code.search", cmdexec.Args{Query: cmdexec.Text("needle")})
	p, s := a.current().current(), a.current()
	if initial.Status != "completed" || len(p.search.Matches()) != 360 {
		t.Fatal("actual remote search", initial.Status, initial.Error, len(p.search.Matches()))
	}
	for _, task := range initial.Tasks {
		if task.Binding == nil || task.Binding.Backend != "ssh-native" || task.ExecutionID != initial.RequestID {
			t.Fatal("lost original binding", task)
		}
	}
	tt := ui.NewTester(func(c *ui.Context) { a.matchesView(c, s, p) }, 900, 400)
	list, ok := tt.Find("代码搜索结果")
	if !ok {
		t.Fatal("no actual search table")
	}
	tt.Scroll(list.X+list.W-20, list.Y+list.H/2, 0, 800)
	tt.Frame()
	wanted := p.searchViewport()
	if wanted.Row < 10 {
		t.Fatal("native scroll failed", wanted)
	}
	f.remote(t, "printf grep-fail > "+owned+"/mode")
	failed := run("page.refresh", cmdexec.Args{})
	tt.Frame()
	if failed.Status != "failed" || len(presentationFacts(failed, "page.body.failed")) != 1 || len(presentationFacts(failed, "page.body.ready")) != 0 || len(p.search.Matches()) != 360 || p.searchViewport() != wanted {
		t.Fatal("remote failure lost accepted results", failed.Status, failed.Error, p.searchViewport())
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	retried := run("page.refresh", cmdexec.Args{})
	tt.Frame()
	if retried.Status != "completed" || len(presentationFacts(retried, "page.body.ready")) != 2 || p.searchViewport() != wanted {
		t.Fatal("remote retry", retried.Status, retried.Error, p.searchViewport())
	}
	cancel := func(mode, name string, start func() cmdexec.Result, job *cmdexec.Slot) {
		t.Helper()
		f.remote(t, "rm -f "+owned+"/ready\nprintf "+mode+" > "+owned+"/mode")
		pending := start()
		for !job.Busy {
			fileSelectionApply(t, q)
		}
		deadline := time.Now().Add(12 * time.Second)
		var pids []string
		for time.Now().Before(deadline) {
			pids = strings.Fields(f.remote(t, "cat "+owned+"/ready 2>/dev/null || :"))
			if len(pids) > 0 {
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		if len(pids) == 0 {
			t.Fatal("owned remote read did not start", mode)
		}
		clickShellProgressCancel(t, a, name)
		result := waitReadLifecycle(t, a, q, pending)
		tt.Frame()
		if result.Status != "canceled" || len(presentationFacts(result, "page.body.ready")) != 0 || job.Busy {
			t.Fatal("cancel accepted late read", mode, result.Status, result.Error)
		}
		for _, pid := range pids {
			if _, err := strconv.Atoi(pid); err != nil {
				t.Fatal("invalid PID")
			}
			if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
				t.Fatal("retained owned PID", mode)
			}
		}
		f.remote(t, "printf normal > "+owned+"/mode")
	}
	cancel("grep-slow", "history", func() cmdexec.Result {
		return a.ExecuteUICommand(a.pageExportRequest("page.refresh", cmdexec.Args{}))
	}, &p.primaryJob)
	if p.searchViewport() != wanted || len(p.search.Matches()) != 360 {
		t.Fatal("cancel lost rows/pose")
	}
	f.remote(t, "printf context-fail > "+owned+"/mode")
	target := p.search.Matches()[180]
	contextFailure := run("search.select", cmdexec.Args{Path: target.Path, Line: strconv.Itoa(target.Line), Reveal: cmdexec.Bool(false)})
	if contextFailure.Status != "failed" || len(presentationFacts(contextFailure, "search.selection.applied")) != 1 || len(presentationFacts(contextFailure, "page.body.failed")) != 1 || p.search.Row() != 180 || p.search.Ready() {
		t.Fatal("context failure lost actual selection prefix", contextFailure.Status, contextFailure.Error)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	selected := run("search.select", cmdexec.Args{Path: p.search.Matches()[0].Path, Line: strconv.Itoa(p.search.Matches()[0].Line), Reveal: cmdexec.Bool(false)})
	if selected.Status != "completed" {
		t.Fatal(selected.Status, selected.Error)
	}
	cancel("context-slow", "search-context", func() cmdexec.Result {
		return a.ExecuteUICommand(a.pageExportRequest("search.select", cmdexec.Args{Path: target.Path, Line: strconv.Itoa(target.Line), Reveal: cmdexec.Bool(false)}))
	}, &p.searchJob)
	// A real Grep failure during independent reconstruction retains the saved
	// applied query, then a user refresh retries it along that one formal root.
	saved := capturePage(p)
	saved.Inputs.Text = "unsubmitted [ draft"
	saved.Inputs.Regexp = true
	dest := newPage(p.repo, "restored", "search")
	saved.PageID = dest.id
	dest.awaitRestore(&saved)
	s.pages.Append(dest)
	roots := len(a.commands.order)
	f.remote(t, "printf grep-fail > "+owned+"/mode")
	a.readRestoredPage(s, dest)
	for dest.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	if dest.listTarget() == nil || dest.primaryJob.Err == "" || len(a.commands.order) != roots {
		t.Fatal("snapshot failure discarded retry data", dest.primaryJob.Err, a.error)
	}
	f.remote(t, "printf normal > "+owned+"/mode")
	restored := run("page.refresh", cmdexec.Args{Repository: p.repo.Identity(), Page: dest.id})
	if restored.Status != "completed" || len(dest.search.Matches()) != 360 || dest.search.Query().Text != "needle" || dest.timeline.Draft().Text() != "unsubmitted [ draft" || dest.searchViewport() != wanted || dest.searchWaiting() || len(a.commands.order) != roots+1 || dest.search.Delivery().Version != 0 {
		t.Fatalf("snapshot retry status=%s error=%v hits=%d applied=%q draft=%q pose=%v wanted=%v pending=%v roots=%d wantedroots=%d delivery=%v app=%s", restored.Status, restored.Error, len(dest.search.Matches()), dest.search.Query().Text, dest.timeline.Draft().Text(), dest.searchViewport(), wanted, dest.searchWaiting(), len(a.commands.order), roots+1, dest.search.Delivery(), a.error)
	}
	// Reconfiguration is a source-scoped root, not a page-scoped one. Its
	// required Grep and Blob still identify the actual restored Search page.
	if a.catalog.Store() == nil {
		a.loadCatalog()
		if a.catalog.Broken() != "" {
			t.Fatal(a.catalog.Broken())
		}
		if a.catalog.Store() != nil {
			t.Cleanup(a.catalog.Store().Close)
		}
	}
	a.syncCatalog(p.repo)
	ref, ok := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
	if !ok {
		t.Fatal("missing actual SSH source")
	}
	f.remote(t, "cp "+owned+"/git "+owned+"/git-next\nchmod 700 "+owned+"/git-next")
	roots = len(a.commands.order)
	reloaded := run("catalog.edit", cmdexec.Args{Repository: ref.SourceID, Git: dir + "/git-next"})
	if reloaded.Status != "completed" || s.current() != p || len(p.search.Matches()) != 360 || !p.search.Ready() || p.searchViewport() != wanted || len(a.commands.order) != roots+1 {
		t.Fatal("source-scoped SSH reload lost concrete Search body", reloaded.Status, reloaded.Error, a.error)
	}
	contextFact := false
	for _, fact := range presentationFacts(reloaded, "page.body.ready") {
		if feature.LifecycleFact.In(fact.After) != nil && feature.LifecycleFact.In(fact.After).PageID == p.id && feature.BodyFact.In(fact.After) != nil && feature.BodyFact.In(fact.After).Kind == "search-context" {
			contextFact = true
		}
	}
	if !contextFact {
		t.Fatal("source reload lost actual context page identity")
	}
	for _, task := range reloaded.Tasks {
		if task.Binding == nil || task.Binding.Backend != "ssh-native" || task.SourceID != ref.SourceID || task.ExecutionID != reloaded.RequestID {
			t.Fatal("source reload lost original SSH task authority", task.Kind, task.SourceID, task.ExecutionID, reloaded.RequestID, task.Binding)
		}
	}
	t.Log("owned actual OpenSSH/native Git + SDK: Grep/Blob failures and ready facts, original task Binding, frozen cancellation/PID release, preserved native viewport, independent failed snapshot + formal retry without draft replay; shared remote Git fingerprint retained")
}
