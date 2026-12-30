package app

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature/history"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// All three targets expose the same name with different Git contents. Exercise
// the public command and query against actual pages created by navigation.
func TestNavigationReadMatrix(t *testing.T) {
	a, home, wait := readingFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Page: home.ID(), Query: cmdexec.Text(""), Kind: "commit"})
	readRun(t, a, wait, "history.select", historyChoiceInput{Page: home.ID(), Mode: "replace", Commits: []string{home.timeline.ID(0), home.timeline.ID(1)}})
	readRun(t, a, wait, "comparison.pin", cmdexec.Address{Page: home.ID()})
	fixed := a.current().current()
	for _, name := range []string{"README.md", "other.txt"} {
		path := filepath.Join(home.repo.Path, name)
		if err := os.WriteFile(path, []byte("index "+name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		creationGit(t, home.repo.Path, "add", name)
		if err := os.WriteFile(path, []byte("worktree "+name+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
	readRun(t, a, wait, "workspace.open", cmdexec.Address{Page: home.ID()})
	working := a.current().current()
	if fixed.Kind() != "compare" || working.Kind() != "working" {
		t.Fatal(fixed.Kind(), working.Kind())
	}
	peer := openOtherNavigationRepo(t, a, wait)
	for _, tc := range []struct {
		name             string
		target           *page
		scope, rev, body string
	}{
		{"comparison", fixed, "", home.repo.Head, "new\n"},
		{"index", working, "staged", "INDEX", "index other.txt\n"},
		{"worktree", working, "unstaged", "WORKTREE", "worktree other.txt\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.target
			readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
			if tc.scope != "" {
				readRun(t, a, wait, "comparison.configure", compareExample{Page: p.ID(), Scope: tc.scope})
			}
			for _, scene := range []string{"foreground", "sibling", "repository", "headless"} {
				t.Run(scene, func(t *testing.T) {
					front := p
					switch scene {
					case "sibling":
						front = home
					case "repository", "headless":
						front = peer
					}
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: front.ID()})
					readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
					a.fileCache.Clear()
					if scene == "headless" {
						post := a.uiPost
						a.uiPost = nil
						defer func() { a.uiPost = post }()
					}
					owner := a.sessionForPage(p)
					trail, ids := navState(owner), trailPageIDs(owner)
					nav, focus := workspaceVisits(t, a), a.navigationFocus()
					peerBefore, homeBefore := capturePage(peer), capturePage(home)
					slices.Sort(homeBefore.Selected) // The comparison origin has an unordered set of two commits.
					comparison := p.Comparison()
					expected := a.historyOwnerGuard(owner, p).Owner
					r := a.ExecuteUICommand(commandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Repository: p.repo.Identity(), Page: p.ID(), Path: "other.txt"}))))
					if scene == "headless" && r.Status != "completed" {
						t.Fatalf("windowless admission: %s", r.Status)
					}
					r = wait(r)
					if r.Status != "completed" || len(r.Receipts) != 1 || len(r.Receipts[0].Effects) != 1 {
						t.Fatalf("file.select: %+v", r)
					}
					fact := r.Receipts[0].Effects[0]
					if fact.Kind != "file.selected" || fact.After.Owner != expected || fact.Before.Path != "README.md" || fact.After.Path != "other.txt" || !slices.Equal(fact.After.ObjectIDs, []string{comparison.Old, comparison.New}) || p.SourceRevision() != tc.rev || p.fileBody.Text() != tc.body {
						t.Fatalf("wrong file or receipt: %s %q %+v", p.SourceRevision(), p.fileBody.Raw(), fact)
					}
					state := a.UIState()
					homeAfter := capturePage(home)
					slices.Sort(homeAfter.Selected)
					if state.ActivePage != front.ID() || state.ActiveRepository != front.repo.Identity() || a.navigationFocus() != focus || !reflect.DeepEqual(peerBefore, capturePage(peer)) || !reflect.DeepEqual(homeBefore, homeAfter) {
						t.Fatal("file read changed foreground or peer reading")
					}
					// The active visit may remember its newly displayed file. Background
					// reads must preserve every saved station, including its reading.
					if navState(owner) != trail || !slices.Equal(trailPageIDs(owner), ids) || (front != p && workspaceVisits(t, a) != nav) {
						t.Fatal("file read changed visit order or background history")
					}
					saved := capturePage(p)
					if saved.CurrentPath != "other.txt" || saved.Scope != tc.scope || saved.Comparison != comparison || saved.SourceRev != tc.rev {
						t.Fatal("wrong persisted reading", saved.CurrentPath, saved.SourceRev, saved.Scope)
					}
					found := false
					for _, s := range state.Repositories {
						for _, v := range s.Pages {
							if v.ID == p.ID() {
								found = true
								if v.FileRequest == nil || v.FileRequest.RequestID != r.RequestID || v.FileRequest.Status != "completed" || v.FileRequest.Path != saved.CurrentPath || v.Comparison != saved.Comparison {
									t.Fatal("public reading differs from checkpoint", v.FileRequest, v.Comparison)
								}
							}
						}
					}
					if !found {
						t.Fatal("missing public page", p.ID())
					}
				})
			}
		})
	}
}

// Deliver a genuine missing-path error after the user has reached a different
// repository. Preserve both readers and keep the failure queryable on its owner.
func TestNavigationLateFileError(t *testing.T) {
	a, p, wait := readingFixture(t)
	peer := openOtherNavigationRepo(t, a, wait)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	readRun(t, a, wait, "detail.mode", compareExample{Page: p.ID(), Mode: "tree"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
	path := "deep/missing.go"
	q := fileSelectionQueue(a)
	failed := a.ExecuteUICommand(commandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Repository: p.repo.Identity(), Path: path}))))
	if failed.Status != "accepted" {
		t.Fatal("expected queued read", failed)
	}
	deliver := receiveProfileCallback(t, q)
	readRun(t, a, waitReadQueue(a, q, t), "page.activate", cmdexec.Address{Page: peer.ID()})
	trail, focus := workspaceVisits(t, a), a.navigationFocus()
	oldReading, peerReading := capturePage(p), capturePage(peer)
	oldBody, peerBody := p.fileBody.Model(), peer.fileBody.Model()
	deliver()
	done, ok := a.UICommandResult(failed.RequestID)
	if !ok || done.Status != "failed" || len(done.Receipts) != 0 || done.Target == nil || done.Target.Owner.PageID != p.ID() || done.Target.Path != path {
		t.Fatal("missing-path result", done)
	}
	request := a.fileRequestState(a.sessionForPage(p), p)
	if request == nil || request.Status != "failed" || request.RequestID != failed.RequestID || request.Path != path {
		t.Fatal("failure not queryable on original page", request)
	}
	if a.UIState().ActivePage != peer.ID() || a.navigationFocus() != focus || workspaceVisits(t, a) != trail || p.fileBody.Model() != oldBody || peer.fileBody.Model() != peerBody || !reflect.DeepEqual(oldReading, capturePage(p)) || !reflect.DeepEqual(peerReading, capturePage(peer)) {
		t.Fatal("background error changed a reader, focus or visits")
	}
}

// Open the same absolute input path on two hosts. The opt-in fixture is a
// separate machine; exclusive creation protects an existing local checkout.
func TestNavigationSamePathOverSSH(t *testing.T) {
	f, remoteDir := ownedCatalogReadSSHFixture(t, "filebody-ui")
	if filepath.Dir(f.Root) != "/tmp" || filepath.Clean(f.Root) != f.Root {
		t.Fatal("invalid remote fixture root")
	}
	if err := os.Mkdir(f.Root, 0700); err != nil {
		t.Fatalf("need unused local twin of the remote fixture: %v", err)
	}
	t.Cleanup(func() {
		// This process exclusively created the directory above.
		if err := os.RemoveAll(f.Root); err != nil {
			t.Error(err)
		}
	})
	a, seed, wait := readingFixture(t)
	t.Cleanup(func() {
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	creationGit(t, seed.repo.Path, "clone", "-q", "--no-local", seed.repo.Path, f.Repo)
	readRun(t, a, wait, "repo.open", sourceExample{Path: f.Repo})
	local := a.current().current()
	readRun(t, a, wait, "repo.ssh.open", sourceExample{Host: f.Host, Path: f.Repo, Git: remoteDir + "/git", Adapter: "ssh-native"})
	remote := a.current().current()
	if local.ID() == remote.ID() || local.repo.Identity() == remote.repo.Identity() || remote.repo.Endpoint.Host != f.Host {
		t.Fatal("same path collapsed across sources")
	}
	// Start on a different file so switching back must read the SSH payload.
	readRun(t, a, wait, "detail.mode", compareExample{Page: remote.ID(), Mode: "tree"})
	files := strings.Split(f.remote(t, "git -C "+sshRecoveryShellQuote(f.Repo)+" ls-tree -rz --name-only HEAD"), "\x00")
	var other string
	for _, name := range files {
		if name != "" && name != "README.md" {
			other = name
			break
		}
	}
	if other == "" {
		t.Fatal("remote fixture needs a second file")
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: remote.ID(), Path: other})
	want := f.remote(t, "git -C "+sshRecoveryShellQuote(f.Repo)+" show HEAD:README.md")
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: local.ID()})
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: local.ID(), Path: "README.md"})
	before, visits := capturePage(local), workspaceVisits(t, a)
	a.fileCache.Clear()
	result := readRun(t, a, wait, "file.select", fileSelectionInput{Repository: remote.repo.Identity(), Page: remote.ID(), Path: "README.md"})
	if want == string(local.fileBody.Raw()) || string(remote.fileBody.Raw()) != want || len(result.Tasks) != 1 || result.Tasks[0].Binding == nil || result.Tasks[0].Binding.Backend != "ssh-native" || len(result.Receipts) != 1 || len(result.Receipts[0].Effects) != 1 || result.Receipts[0].Effects[0].After.Owner.PageID != remote.ID() {
		t.Fatal("same-path remote read lost original content, task or receipt", result.Status)
	}
	if a.UIState().ActivePage != local.ID() || !reflect.DeepEqual(before, capturePage(local)) || workspaceVisits(t, a) != visits {
		t.Fatal("remote read changed local page or navigation")
	}
}

func TestBackgroundFileSelectionAfterSameWorktreeRediscovery(t *testing.T) {
	for _, state := range []string{"background", "returned", "advanced-head"} {
		t.Run(state, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
			q := fileSelectionQueue(a)
			wait = waitReadQueue(a, q, t)
			r := a.ExecuteUICommand(commandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Path: "other.txt"}))))
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			deliver := receiveProfileCallback(t, q)
			readRun(t, a, wait, "todo.open", cmdexec.Address{Page: p.ID()})
			front := a.current().current()
			original := p.repo
			if state == "advanced-head" {
				creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "advance HEAD after pinned read")
			}
			readRun(t, a, wait, "repo.open", sourceExample{Path: original.Path})
			if p.repo == original || state == "advanced-head" && original.Head == p.repo.Head || front == p || a.current().current() != front {
				t.Fatal("expected a new descriptor for the background page")
			}
			if state == "returned" {
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				front = p
			}
			focus, trail := a.navigationFocus(), navState(a.current())
			history := workspaceVisits(t, a)
			deliver()
			done, _ := a.UICommandResult(r.RequestID)
			if done.Status != "completed" || len(done.Receipts) != 1 || p.CurrentPath() != "other.txt" || p.fileBody.Text() != "new\n" {
				t.Fatal("same-source read did not reach its page", done.Status, done.Error, p.CurrentPath())
			}
			if a.current().current() != front || a.navigationFocus() != focus || navState(a.current()) != trail || state != "returned" && workspaceVisits(t, a) != history {
				t.Fatal("file delivery moved focus or visits")
			}
		})
	}
}

func TestReadComparisonRequiresOriginalWorktreeAndVersion(t *testing.T) {
	original := gitread.Repo{Common: "/repo/.git", Path: "/repo", Head: strings.Repeat("1", 40)}
	comparison := gitread.Comparison{Old: strings.Repeat("2", 40), New: original.Head}
	for _, tc := range []struct {
		name   string
		update func(*gitread.Repo)
		scope  string
		want   bool
	}{
		{"metadata", func(r *gitread.Repo) { r.Branch = "renamed" }, "staged", true},
		{"pinned", func(r *gitread.Repo) { r.Head = strings.Repeat("3", 40) }, "", true},
		{"working", func(r *gitread.Repo) { r.Head = strings.Repeat("3", 40) }, "staged", false},
		{"linked", func(r *gitread.Repo) { r.Path = "/linked" }, "", false},
		{"other-repository", func(r *gitread.Repo) { r.Common = "/other/.git" }, "", false},
		{"ssh-at-same-path", func(r *gitread.Repo) { r.Endpoint.Host = "remote" }, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := original
			tc.update(&current)
			if got := readtarget.SameComparison(&current, &original, comparison, tc.scope); got != tc.want {
				t.Fatalf("matches=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestBackgroundWorkingReadAfterObservedHeadChange(t *testing.T) {
	a, home, wait := readingFixture(t)
	for _, name := range []string{"README.md", "other.txt"} {
		if err := os.WriteFile(filepath.Join(home.repo.Path, name), []byte("pending working text\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Address{Page: home.ID()})
	p := a.current().current()
	readRun(t, a, wait, "comparison.configure", compareExample{Page: p.ID(), Scope: "all"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
	q := fileSelectionQueue(a)
	wait = waitReadQueue(a, q, t)
	r := a.ExecuteUICommand(commandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Path: "other.txt"}))))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	deliver := receiveProfileCallback(t, q)
	readRun(t, a, wait, "todo.open", cmdexec.Address{Page: p.ID()})
	oldHead := p.repo.Head
	creationGit(t, p.repo.Path, "add", ".")
	creationGit(t, p.repo.Path, "commit", "-m", "commit pending working files")
	readRun(t, a, wait, "repo.open", sourceExample{Path: p.repo.Path})
	if a.current().repo.Head == oldHead {
		t.Fatal("new HEAD was not observed")
	}
	focus, visits := a.navigationFocus(), workspaceVisits(t, a)
	deliver()
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "canceled" || p.CurrentPath() == "other.txt" || a.navigationFocus() != focus || workspaceVisits(t, a) != visits {
		t.Fatalf("accepted outdated working read after observed HEAD change: status=%s, pageHead=%s liveHead=%s current=%s hasDiff=%v", done.Status, p.repo.Head, a.current().repo.Head, p.CurrentPath(), p.hasDiff())
	}
}

func TestPinnedHistoryAfterObservedHeadChange(t *testing.T) {
	a, origin, wait := readingFixture(t)
	recentHistoryFixture(t, a, "revision")
	target := a.UIState().Repositories[0].RecentPages[0].ID
	readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: target})
	p := a.current().current()
	if p.Kind() != "revision" || len(p.timeline.Query().Tips) == 0 {
		t.Fatal("missing pinned history", p.Kind(), p.timeline.Query())
	}
	q := fileSelectionQueue(a)
	wait = waitReadQueue(a, q, t)
	r := a.ExecuteUICommand(commandRequest("history.search", string(cmdexec.EncodeArgs(termExample{Page: p.ID(), Kind: "message", Query: cmdexec.Text("")}))))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	deliver := receiveProfileCallback(t, q)
	oldHead := p.repo.Head
	creationGit(t, origin.repo.Path, "commit", "--allow-empty", "-m", "unrelated new HEAD")
	readRun(t, a, wait, "repo.open", sourceExample{Path: p.repo.Path})
	if p.repo.Head == oldHead {
		t.Fatal("pinned page did not get new descriptor")
	}
	deliver()
	done, _ := a.UICommandResult(r.RequestID)
	done = wait(done)
	if done.Status != "completed" || p.timeline.Query().Text != "" {
		t.Fatalf("fixed history canceled by unrelated HEAD: status=%s error=%v query=%+v", done.Status, done.Error, p.timeline.Query())
	}
}

func TestDynamicHistoryAfterSideBranchAppears(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "repo.open", sourceExample{Path: p.repo.Path})
	if !p.dynamicReferences() {
		t.Fatalf("not dynamic: %q", p.timeline.ReferenceMode())
	}
	oldHead := p.repo.Head
	q := fileSelectionQueue(a)
	wait = waitReadQueue(a, q, t)
	r := a.ExecuteUICommand(commandRequest("history.search", string(cmdexec.EncodeArgs(termExample{Page: p.ID(), Kind: "message", Query: cmdexec.Text("side-probe")}))))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	deliver := receiveProfileCallback(t, q)
	creationGit(t, p.repo.Path, "switch", "-c", "side-probe")
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", "side-probe")
	creationGit(t, p.repo.Path, "switch", "-")
	readRun(t, a, wait, "repo.open", sourceExample{Path: p.repo.Path})
	if oldHead != p.repo.Head || len(a.current().tips(p)) < 2 {
		t.Fatalf("heads %s %s tips=%v", oldHead, p.repo.Head, a.current().tips(p))
	}
	deliver()
	done, _ := a.UICommandResult(r.RequestID)
	done = wait(done)
	if done.Status != "canceled" || p.timeline.Query().Text == "side-probe" {
		t.Fatalf("current refs=%v accepted stale tips=%v matching commits=%d", a.current().tips(p), p.timeline.Query().Tips, p.timeline.Len())
	}
	failure := queryFailureState(p)
	if failure == nil || failure.Status != "interrupted" || failure.Query.Text != "side-probe" || !failure.CanRetry {
		t.Fatalf("discarded query lost its retry state: %+v", failure)
	}
	saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(p)))
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if failure := queryFailureState(restored); failure == nil || failure.Status != "interrupted" || failure.Query.Text != "side-probe" || !failure.CanRetry || restored.primaryJob.Busy {
		t.Fatalf("cold installation lost the retry or started a task: %+v", failure)
	}
	readRun(t, a, wait, "page.query.retry", cmdexec.Address{Page: p.ID()})
	if p.timeline.Len() != 1 || p.queries.Requested().Status != "applied" || failedQuery(p) != nil {
		t.Fatalf("retry found %d matching commits and left status %s", p.timeline.Len(), p.queries.Requested().Status)
	}
}

func TestHistoryReadValidatesOnlySelectedReferences(t *testing.T) {
	repo := &gitread.Repo{Path: "/repo", Head: "other-tip"}
	p := newPage(repo, "history", "history")
	s := &session{repo: repo, refs: []gitread.Ref{
		{Name: "first", OID: "first-tip"}, {Name: "second", OID: "second-tip"}, {Name: "other", OID: repo.Head},
	}}
	plan := historyReadPlan{pageRead: pageRead{owner: s, page: p, repo: repo, slot: p.primaryReadSlot()}, window: history.PreparedWindow{Requested: filterState{ReferenceMode: "selected", Included: map[string]bool{"first": true, "second": true}}}}
	plan.window.Request.Query.Tips = []string{"second-tip", "first-tip"}
	s.refs[2].OID = "unrelated-new-tip"
	if !plan.sourceCurrent() {
		t.Fatal("reordering or changing an unrelated reference invalidated the selected range")
	}
	s.refs[0].OID = "selected-new-tip"
	if plan.sourceCurrent() {
		t.Fatal("accepted a changed selected reference")
	}
}

func TestHistoryContinuationUsesInstalledReferenceScope(t *testing.T) {
	a, p, _ := readingFixture(t)
	// The installed search uses all refs. Keep a later, unapplied scope edit visible.
	p.timeline = p.timeline.WithReferenceMode("selected")
	p.timeline = p.timeline.WithIncluded(map[string]bool{"missing-ref": true})
	plan, err := a.prepareHistoryRead(a.current(), p, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.sourceCurrent() || plan.window.Requested.ReferenceMode != "all" || p.timeline.ReferenceMode() != "selected" {
		t.Fatal("continuation lost its installed range or replaced the draft")
	}
}
