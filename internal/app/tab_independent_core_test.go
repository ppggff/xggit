package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/detailread"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
)

// A second real repository has the same path but different bytes and commits.
func openOtherNavigationRepo(t *testing.T, a *App, wait func(cmdexec.Result) cmdexec.Result) *page {
	t.Helper()
	dir := secondSourceRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("repository B\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "other.txt"}, {"commit", "-qm", "B adds other.txt"}} {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=B", "-c", "user.email=b@example.test", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	readRun(t, a, wait, "repo.open", sourceExample{Path: dir})
	s := a.current()
	t.Cleanup(s.stop)
	p := s.current()
	readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "other.txt"})
	if p.fileBody.Text() != "repository B\n" {
		t.Fatal("second repository did not display its own file", p.CurrentPath(), p.fileBody.Text())
	}
	return p
}

// Use the production trace, including Git reads outside a command. Filtering
// by action ID alone would miss accidental follow-up work after navigation.
func tabGitTrace(t *testing.T) {
	t.Helper()
	config := diagnostic.Default.Config()
	diagnostic.Default.Configure(diagnostic.Config{Level: "info"})
	t.Cleanup(func() { diagnostic.Default.Configure(config) })
}

func tabTraceCut() uint64 {
	entries := diagnostic.Default.Snapshot()
	if len(entries) == 0 {
		return 0
	}
	return entries[len(entries)-1].ID
}

func tabGitSince(cut uint64) int {
	count := 0
	for _, entry := range diagnostic.Default.Snapshot() {
		if entry.ID > cut && entry.Kind == "git" {
			count++
		}
	}
	return count
}

func TestTabBoundaryWarmNavigation(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	other := openOtherNavigationRepo(t, a, wait)
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	todo := a.current().current()
	a.setExternalForeground(false)

	// Trace a real read first so a disabled or filtered Git trace cannot pass.
	tabGitTrace(t)
	cut := tabTraceCut()
	if _, err := p.repo.Blob(t.Context(), p.repo.Head, "other.txt", gitread.MaxBlob); err != nil || tabGitSince(cut) == 0 {
		t.Fatalf("Git counter control: %v", err)
	}
	cut = tabTraceCut()
	rev, _, _, _ := a.collaboration.store.Summary()
	commandCount := a.commands.Len()
	for _, step := range []struct {
		cmd, kind string
		args      cmdexec.Address
		from, to  *page
	}{
		{"page.activate", "page.activated", cmdexec.Address{Page: p.ID()}, todo, p},
		{"repo.activate", "repository.activated", cmdexec.Address{Repository: other.repo.Identity()}, p, other},
		{"repo.activate", "repository.activated", cmdexec.Address{Repository: p.repo.Identity()}, other, p},
		{"page.activate", "page.activated", cmdexec.Address{Page: todo.ID()}, p, todo},
	} {
		result := readRun(t, a, wait, step.cmd, step.args)
		if len(result.Tasks) != 0 || len(result.Receipts) != 1 || len(result.Receipts[0].Effects) != 1 {
			t.Fatalf("%s tasks/receipts: %+v", step.cmd, result)
		}
		effect := result.Receipts[0].Effects[0]
		from, to := workspace.WorkspaceFact.In(effect.Before), workspace.WorkspaceFact.In(effect.After)
		if effect.Kind != step.kind || from == nil || to == nil || from.ActivePage != step.from.ID() || to.ActivePage != step.to.ID() ||
			from.ActiveRepository != step.from.repo.Identity() || to.ActiveRepository != step.to.repo.Identity() || a.current().current() != step.to {
			t.Fatalf("%s navigation: %+v", step.cmd, effect)
		}
	}
	end, _, _, _ := a.collaboration.store.Summary()
	if count := tabGitSince(cut); count != 0 || end != rev || a.commands.Len()-commandCount != 4 {
		t.Fatalf("warm navigation: %d Git executions, collaboration revision %d -> %d, %d commands", count, rev, end, a.commands.Len()-commandCount)
	}
}

func TestTabBoundaryExplicitFile(t *testing.T) {
	a, p, wait := readingFixture(t)
	other := openOtherNavigationRepo(t, a, wait)
	path := "other.txt"
	comp := p.Comparison()
	f, ok := p.files.Known(path)
	if !ok || comp.New != p.repo.Head || comp.Old == "" {
		t.Fatal("missing fixed comparison", comp, f)
	}
	target := tabExample{Repository: p.repo.Identity(), Page: p.ID(), Path: path}
	req := commandRequest("file.select", string(cmdexec.EncodeArgs(target)))
	owner := a.historyOwnerGuard(a.sessionForPage(p), p).Owner
	// Read the exact same repository, comparison, side and file with no App.
	payload, err := detailread.ReadFile(t.Context(), p.repo, detailread.FileRequest{Comparison: comp, Mode: p.Mode(), Side: p.Side(), Scope: p.Scope(), File: f, Limit: gitread.MaxBlob, Strict: true})
	if err != nil || payload.BlobError != nil || payload.Path != path || payload.Revision != comp.New || string(payload.Raw) != "new\n" {
		t.Fatalf("headless fixed file: %v / %v, %s %s %q", err, payload.BlobError, payload.Path, payload.Revision, payload.Raw)
	}

	tabGitTrace(t)
	queue := fileSelectionQueue(a)
	drain := func(r cmdexec.Result) cmdexec.Result { return finishHistorySelection(t, a, queue, r) }
	for _, scene := range []string{"foreground", "background", "delivery-after-switch", "headless"} {
		t.Run(scene, func(t *testing.T) {
			readRun(t, a, drain, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
			readRun(t, a, drain, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
			foreground := p
			activateB := func() {
				readRun(t, a, drain, "repo.activate", cmdexec.Address{Repository: other.repo.Identity()})
				foreground = other
			}
			if scene == "background" || scene == "headless" {
				activateB()
			}
			bDocument, bReading := other.bodyDocumentVersion, captureReading(other)
			a.fileCache.Clear()
			cut := tabTraceCut()
			wantAdmission := "accepted"
			if scene == "headless" {
				post := a.uiPost
				defer func() { a.uiPost = post }()
				a.uiPost = nil
				wantAdmission = "completed"
			}
			r := a.ExecuteUICommand(req)
			if r.Status != wantAdmission {
				t.Fatal("file.select admission", r)
			}
			if scene == "delivery-after-switch" {
				// Hold the real result after the worker posts it; never sleep or guess
				// whether Git has finished. Only deliver it after B is foreground.
				select {
				case install := <-queue:
					activateB()
					install()
				case <-time.After(10 * time.Second):
					t.Fatal("file completion was not posted")
				}
			}
			r = drain(r)
			if r.Status != "completed" || len(r.Receipts) != 1 || len(r.Receipts[0].Effects) != 1 || tabGitSince(cut) == 0 {
				t.Fatal("missing fixed Git read or file.select receipt", r)
			}
			fact := r.Receipts[0].Effects[0]
			if fact.Kind != "file.selected" || fact.After.Owner != owner || !slices.Equal(fact.After.ObjectIDs, []string{comp.Old, comp.New}) ||
				fact.After.Path != path || p.CurrentPath() != payload.Path || p.SourceRevision() != payload.Revision || !slices.Equal(p.fileBody.Raw(), payload.Raw) ||
				a.current().current() != foreground || other.bodyDocumentVersion != bDocument || !reflect.DeepEqual(bReading, captureReading(other)) || other.CurrentPath() != path || string(other.fileBody.Raw()) != "repository B\n" {
				t.Fatalf("wrong owner or content: %+v A=%s/%q B=%s/%q", fact, p.CurrentPath(), p.fileBody.Raw(), other.CurrentPath(), other.fileBody.Raw())
			}
		})
	}

}

func TestTabBoundaryExplicitTodo(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	original := a.collaboration.store
	space := a.collaborationSpace(a.current())
	collabRun(t, a, p, "todo.create", collaboration.Request{Title: "same title"})
	other := openOtherNavigationRepo(t, a, wait)
	collabRun(t, a, other, "todo.create", collaboration.Request{Title: "same title"})
	seed := original.Snapshot()
	var target, sibling collaboration.Todo
	for _, todo := range seed.Todos {
		if todo.Space == space {
			target = todo
		} else {
			sibling = todo
		}
	}
	if target.ID == "" || sibling.ID == "" || len(seed.Todos) != 2 {
		t.Fatal("expected two isolated collaboration spaces")
	}
	request := collaboration.Request{Repository: space, Page: p.ID(), Target: target.ID, ExpectedRevision: target.Revision, Title: "revised", Body: "updated body", RequestID: "tab-boundary-update"}
	for _, scene := range []string{"foreground", "background", "foreground-no-page", "background-no-page", "headless", "store"} {
		t.Run(scene, func(t *testing.T) {
			dir := t.TempDir()
			store, err := collaboration.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if err := store.Commit(0, seed); err != nil {
				t.Fatal(err)
			}
			rev, _, _, _ := store.Summary()
			if scene == "store" {
				// Repository content updates need no page identity in the store.
				domainRequest := request
				domainRequest.Page = ""
				actor := collaboration.Actor{ID: "local-user", Name: "你", Kind: "user"}
				next, result, changed, err := store.Prepare(rev, "todo.update", domainRequest, actor, true)
				if err != nil || !changed || result.ID != target.ID || result.Revision != target.Revision+1 {
					t.Fatal(result, changed, err)
				}
				if err := store.Commit(rev, next); err != nil {
					t.Fatal(err)
				}
			} else if scene == "headless" {
				host := &App{prefs: defaults(), catalog: catalogOf(a.catalog.Store()), collaboration: collaborationRuntime{store: store}}
				content := request
				content.Page = ""
				result := host.submitCollaboration("todo.update", content)
				if result.Status != "completed" || result.Data == nil || len(result.Receipts) != 1 || len(result.Tasks) != 0 {
					t.Fatal("page-independent update", result, result.Error)
				}
				effect := result.Receipts[0].Effects[0]
				if effect.After.Path != space || effect.After.Owner.PageID != "" || !slices.Equal(effect.After.ObjectIDs, []string{target.ID}) {
					t.Fatal(effect)
				}
				replay := host.submitCollaboration("todo.update", content)
				written, _, _, _ := store.Summary()
				if replay.Status != "completed" || written != rev+1 {
					t.Fatal("idempotent replay", replay.Error, written)
				}
				for _, tc := range []string{"revision", "other-space", "closed-page", "detached-draft", "unknown-source"} {
					bad := content
					bad.RequestID = ""
					switch tc {
					case "other-space":
						bad.Repository = sibling.Space
					case "closed-page":
						bad.Page = p.ID()
					case "detached-draft":
						bad.DraftID = "closed/todo:new"
					case "unknown-source":
						bad.Repository = "missing"
					}
					denied := host.submitCollaboration("todo.update", bad)
					latest, _, _, _ := store.Summary()
					if denied.Error == nil || latest != written {
						t.Fatal(tc, denied.Status, latest)
					}
				}
			} else {
				front := p
				if scene == "background" || scene == "background-no-page" {
					front = other
				}
				readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: front.repo.Identity()})
				previous := a.collaboration
				a.collaboration = collaborationRuntime{store: store}
				defer func() { a.collaboration = previous }()
				addressed := request
				if scene == "background-no-page" || scene == "foreground-no-page" {
					addressed.Page = ""
				}
				r := a.submitCollaboration("todo.update", addressed)
				if r.Status != "completed" || len(r.Receipts) != 1 || len(r.Receipts[0].Effects) != 1 || a.current().current() != front {
					t.Fatal("todo.update", r)
				}
				fact := r.Receipts[0].Effects[0]
				if fact.After.Path != space || fact.After.Owner.PageID != addressed.Page || !slices.Equal(fact.After.ObjectIDs, []string{target.ID}) {
					t.Fatal("wrong update receipt", fact)
				}
			}
			store.Close()
			reopened, err := collaboration.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			got := reopened.Snapshot()
			td := got.Todos[target.ID]
			if got.Revision != rev+1 || len(got.Todos) != 2 || td.ID != target.ID || td.Space != space || td.Title != request.Title || td.Body != request.Body ||
				td.Revision != target.Revision+1 || !reflect.DeepEqual(got.Todos[sibling.ID], sibling) {
				t.Fatalf("wrong durable target or revision: %+v", td)
			}
		})
	}
	// A request that explicitly names a closed page must not silently become
	// a page-independent write.
	host := &App{prefs: defaults(), catalog: catalogOf(a.catalog.Store()), collaboration: collaborationRuntime{store: original}}
	before := original.Snapshot()
	r := host.submitCollaboration("todo.update", request)
	if r.Status != "rejected" || r.Error == nil || r.Error.Message != "请提供已打开的仓库身份" || !reflect.DeepEqual(original.Snapshot(), before) {
		t.Fatal("application update without an open session", r)
	}
}
