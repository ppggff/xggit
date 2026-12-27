package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

func TestCLIConnectionScopesAuthorsAndSharing(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	original := a.current()
	space := a.collaborationSpace(original)
	other := openOtherNavigationRepo(t, a, wait)
	otherSpace := a.collaborationSpace(a.current())
	if otherSpace == "" || otherSpace == space {
		t.Fatal("fixture needs distinct repository identities", other.repo.Path, space, otherSpace)
	}
	instance, err := a.cliInstance()
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, grant, author, hash, name string) automation.Response {
		return a.readAutomation(automation.Request{Method: method, Protocol: automation.CLIProtocol, Instance: instance,
			Run: a.commandRun(), Grant: grant, Author: author, AuthorHash: hash, Name: name})
	}
	newClient := func(title, repo, mode string) (string, string) {
		t.Helper()
		managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "create", Title: title})
		id, key := a.collaboration.local.Client(), a.collaboration.local.Secret()
		managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "scope", Target: id, Status: "selected", Body: repo, Source: mode, ExpectedRevision: 1})
		return id, key
	}
	client, key := newClient("QA reader", space, collaboration.CLIRead)
	_, otherKey := newClient("QA collaborator", otherSpace, collaboration.CLICollaborate)
	if v := request("cli.status", "", "", "", ""); v.Error != nil || strings.Contains(string(v.Data), space) || strings.Contains(string(v.Data), "repositories") {
		t.Fatal("identity-only status leaked repository scope", v.Error, string(v.Data))
	}
	authorKey := strings.Repeat("a", 64)
	register := func(key, authorKey, name string) collaboration.CLIAuthorIdentity {
		t.Helper()
		var identity collaboration.CLIAuthorIdentity
		v := request("cli.ai.register", key, "", collaboration.Hash(authorKey), name)
		if v.Error != nil || json.Unmarshal(v.Data, &identity) != nil || identity.Number == 0 {
			t.Fatal(v.Error, string(v.Data))
		}
		return identity
	}
	first := register(key, authorKey, "")
	second := register(key, strings.Repeat("b", 64), "Second author")
	if first != register(key, authorKey, "a registration retry") || first.ID == second.ID || first.Number == second.Number || !strings.HasPrefix(first.DisplayName, "AI #") {
		t.Fatal(first, second)
	}
	if v := request("cli.status", otherKey, authorKey, "", ""); v.Error == nil || v.Error.Code != "permission_denied" {
		t.Fatal("another client reused author's key", v.Error)
	}
	if v := request("cli.ai.rename", key, authorKey, "", "Renamed author"); v.Error != nil || !strings.Contains(string(v.Data), "Renamed author") {
		t.Fatal(v.Error, string(v.Data))
	}
	status := request("cli.status", key, authorKey, "", "")
	value := string(status.Data)
	if status.Error != nil || !strings.Contains(value, space) || strings.Contains(value, otherSpace) || strings.Contains(value, key) || strings.Contains(value, authorKey) ||
		!strings.Contains(value, `"access":"read"`) || !strings.Contains(value, `"displayName":"Renamed author"`) {
		t.Fatal("wrong scope or credential exposure", status.Error, value)
	}
	managementRun(t, a, "collaboration.client", collaboration.Request{Kind: "disable", Target: client, ExpectedRevision: 2})
	if v := request("cli.status", key, authorKey, "", ""); v.Error == nil || v.Error.Code != "permission_denied" {
		t.Fatal("disabled client retained access", v.Error)
	}
	readRun(t, a, wait, "repo.activate", cmdexec.Address{Repository: p.repo.Identity()})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	p = original.current()
	collabRun(t, a, p, "todo.create", collaboration.Request{Title: "Share this selected task"})
	for id := range a.collaboration.store.Snapshot().Todos {
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "select", Target: id})
	}
	tester := ui.NewTester(func(c *ui.Context) { a.bindClipboard(c); ui.Text(c, "clipboard") }, 320, 160)
	copyRun(t, a, actionExample{Kind: "cli-connection"})
	shared := tester.Clipboard()
	if !strings.Contains(shared, "xggitctl'") || !strings.Contains(shared, " status") || !strings.Contains(shared, "xggit://") || !strings.Contains(shared, "/collab/todo/") || !strings.Contains(shared, "instance="+instance) || !strings.Contains(shared, "space="+space) ||
		strings.Contains(shared, otherKey) || strings.Contains(shared, authorKey) {
		t.Fatal("bad connection text", shared)
	}
}
