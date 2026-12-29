package app

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
)

func registerManagementRepo(t *testing.T, a *App, original *page) (*gitread.Repo, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "other")
	if out, err := exec.Command("git", "clone", "--quiet", original.repo.Path, path).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	r, err := gitread.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	a.syncCatalog(r)
	ref, ok := a.catalog.Store().Snapshot().Resolve(r.Identity())
	if !ok {
		t.Fatal("repository was not registered")
	}
	return r, ref.EntryID
}

func managementRun(t *testing.T, a *App, id string, req collaboration.Request) cmdexec.Result {
	t.Helper()
	result := a.submitCollaboration(id, req)
	if result.Error != nil {
		t.Fatalf("%s %s: %+v", id, req.Kind, result.Error)
	}
	return result
}

func TestManagementClientKeyScopeAndLifecycle(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	original := a.collaborationSpace(a.current())
	_, other := registerManagementRepo(t, a, p)
	legacy := collabRun(t, a, p, "collaboration.grant", collaboration.Request{Title: "旧客户端", StatusWrite: true})
	oldKey := a.collaboration.local.Secret()
	var old collaboration.Result
	if data, err := json.Marshal(legacy.Data); err != nil || json.Unmarshal(data, &old) != nil || old.ID == "" {
		t.Fatal("legacy grant result invalid")
	}
	check := func(target, key string, allow, status bool) {
		t.Helper()
		_, got, err := a.collaboration.store.Authenticate(target, key)
		if (err == nil) != allow || allow && got != status {
			t.Fatalf("unexpected authorization for %s: allowed=%t status=%t", target, err == nil, got)
		}
	}
	check(original, oldKey, true, true)
	check(other, oldKey, false, false)
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "scope", Target: old.ID, Status: "all", Body: other})
	check(original, oldKey, true, true)
	check(other, oldKey, false, false)
	_, future := registerManagementRepo(t, a, p)
	check(future, oldKey, true, false)
	auxiliaryRun(t, a, "settings.open", settingExample{Target: "settings"})
	opened := wait(a.invokeCommand("catalog.activate", "test", cmdexec.Address{Repository: future}))
	if opened.Error != nil {
		t.Fatal(opened.Error)
	}
	if a.collaborationSpace(a.current()) != future {
		t.Fatal("future repository was not opened")
	}
	raw, err := json.Marshal(collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: a.current().current().ID()})
	if err != nil {
		t.Fatal(err)
	}
	query := automation.Request{Method: "collaboration", Run: a.commandRun(), Command: "todo.list", Grant: oldKey, Arguments: raw}
	if got := (cliService{window: a}).executeCollaborationAutomation(query); got.Error != nil {
		t.Fatalf("same key failed through collaboration endpoint: %v", got.Error)
	}
	// Invalid selectors, callers and stale revisions may not change a scope.
	for _, bad := range []collaboration.Request{
		{Kind: "scope", Target: old.ID, Status: "selected", Body: original},
		{Kind: "scope", Target: old.ID, Status: "selected", Body: "unknown", ExpectedRevision: 1},
	} {
		if got := a.submitCollaboration("collaboration.client", bad); got.Error == nil {
			t.Fatal("invalid authorization accepted")
		}
	}
	req := automation.Request{Method: "collaboration", Run: a.commandRun(), Command: "collaboration.client", Grant: oldKey}
	if (cliService{window: a}).executeCollaborationAutomation(req).Error == nil {
		t.Fatal("AI changed client authorization")
	}
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "disable", Target: old.ID, ExpectedRevision: 1})
	check(original, oldKey, false, false)
	check(future, oldKey, false, false)
	if got := (cliService{window: a}).executeCollaborationAutomation(query); got.Error == nil {
		t.Fatal("previously accepted endpoint request bypassed disabled key")
	}
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "enable", Target: old.ID, ExpectedRevision: 2})
	check(future, oldKey, true, false)
	check(other, oldKey, false, false)
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "delete", Target: old.ID, ExpectedRevision: 3})
	check(original, oldKey, false, false)
	check(future, oldKey, false, false)
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "create", Title: "新客户端"})
	id, key := a.collaboration.local.Client(), a.collaboration.local.Secret()
	if id == "" || key == "" {
		t.Fatal("missing new client credential")
	}
	check(original, key, false, false)
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "scope", Target: id, Status: "selected", Body: original + " " + other, ExpectedRevision: 1})
	check(original, key, true, false)
	check(other, key, true, false)
	check(future, key, false, false)
	a.collaboration.store.Close()
	a.collaboration.store, err = collaboration.Open(filepath.Dir(prefPath()))
	if err != nil {
		t.Fatal(err)
	}
	check(original, key, true, false)
	check(other, key, true, false)
	check(future, key, false, false)
	check(original, oldKey, false, false)
}

func TestManagementCrossRepoDiscardAndColdRestore(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	origin := a.current()
	r, space := registerManagementRepo(t, a, p)
	before := a.collaboration.store.Snapshot()
	next := collaboration.Clone(before)
	d := collaboration.Draft{ID: "gone/todo:new", Space: space, Page: "gone", Kind: "todo:new", Title: "独立仓库草稿", Updated: 42}
	keep := collaboration.Draft{ID: "gone2/todo:new", Space: space, Page: "gone2", Kind: "todo:new", Title: "要保留的草稿", Updated: 43}
	next.Drafts[d.ID], next.Drafts[keep.ID] = d, keep
	if err := a.collaboration.store.Commit(before.Revision, next); err != nil {
		t.Fatal(err)
	}
	for _, req := range []collaboration.Request{
		{Kind: "management", Repository: space, DraftID: d.ID, ExpectedRevision: 41},
		{Kind: "management", Repository: a.collaborationSpace(origin), DraftID: d.ID, ExpectedRevision: 42},
	} {
		if got := a.submitCollaboration("collaboration.draft.discard", req); got.Error == nil {
			t.Fatal("stale or misaddressed draft discard succeeded")
		}
	}
	managementRun(t, a, "collaboration.draft.discard", collaboration.Request{Kind: "management", Repository: space, DraftID: d.ID, ExpectedRevision: 42})
	if a.current() != origin || a.sessions.Len() != 1 || a.collaboration.store.Management().Drafts[keep.ID] != keep {
		t.Fatal("discard touched neighboring draft or opened a repository")
	}
	auxiliaryRun(t, a, "settings.open", settingExample{Target: "drafts"})
	managementRun(t, a, "collaboration.management", collaboration.Request{Kind: "drafts", Target: space})
	if a.current() != origin || a.managementRepoFilter() != space {
		t.Fatal("catalog filtering changed foreground context")
	}
	if err := a.beginManagementDraftRestore(keep); err != nil {
		t.Fatal(err)
	}
	if pending := a.noteManager.Opening(); pending != nil {
		wait(cmdexec.Result{RequestID: pending.Request, Status: "accepted"})
		a.settleManagementDraftRestore()
	}
	target := a.current()
	if target == origin || target.repo.Path != r.Path || target.current().Kind() != "todo" {
		t.Fatalf("closed repository did not restore into recovery host: %s", a.management.Problem())
	}
	model := a.collaborationModel(target, target.current(), false, nil)
	if model.Draft.Title != keep.Title || !model.Recovered || len(a.collaboration.store.Management().Drafts) != 1 {
		t.Fatal("restored data lost identity or created a duplicate")
	}
}
