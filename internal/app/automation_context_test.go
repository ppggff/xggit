package app

import "xggit/internal/stdreader"

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/automation"
	"xggit/internal/gitread"
)

func contextFixture(t *testing.T) (*App, *page, automation.Request) {
	a, s, p := operationFixture(t)
	p.currentPath = "source.go"
	p.sourcePath = "old.go"
	p.sourceRev = "fixed"
	p.commit = gitread.Commit{OID: strings.Repeat("a", 40), Message: "subject\n\nbody\nend", Author: "A"}
	p.file = gitread.File{Path: p.currentPath, OldPath: p.sourcePath}
	p.comparison = gitread.Comparison{Old: "before", New: "after"}
	setBodySourceFixture(p, textCode(p.currentPath, []byte("new one\nnew two\nnew three\n")))
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("old one\nold two\n"), New: editor.NewBuffer("new one\nnew two\nnew three\n")}})
	return a, p, automation.Request{Method: "context", Run: a.commandRun(), Repository: s.repo.Identity(), Page: p.id, Kind: "summary"}
}
func contextData(t *testing.T, r automation.Response) map[string]any {
	t.Helper()
	if r.Error != nil {
		t.Fatal(r.Error)
	}
	var d map[string]any
	if e := json.Unmarshal(r.Data, &d); e != nil {
		t.Fatal(e)
	}
	return d
}
func TestAutomationContextPermissionIdentityAndPurity(t *testing.T) {
	a, p, req := contextFixture(t)
	a.pathInput = "PRIVATE DRAFT"
	p.queryText = "PRIVATE DRAFT"
	a.prefs.GitExecutable = "PRIVATE EXECUTOR"
	original := a.UIState()
	records := len(a.actions.Snapshot())
	summary := contextData(t, a.readAutomation(req))
	if summary["contentRead"].(bool) || strings.Contains(string(a.readAutomation(req).Data), "subject") {
		t.Fatal("summary leaked body")
	}
	req.Revision = summary["revision"].(string)
	req.Kind = "file"
	if r := a.readAutomation(req); r.Error == nil || r.Error.Code != "context_disabled" {
		t.Fatal(r)
	}
	a.prefs.AutomationContentRead = true
	for kind, want := range map[string]string{"file": "new two", "diff-old": "old two", "diff-new": "new two", "commit": ""} {
		q := req
		q.Kind = kind
		q.StartLine = 2
		q.LineCount = 1
		d := contextData(t, a.readAutomation(q))
		if d["text"] != want || d["startLine"] != float64(2) || !d["textIsUntrusted"].(bool) {
			t.Fatal(kind, d)
		}
	}
	for kind, want := range map[string][2]string{"file": {"fixed", "old.go"}, "diff-old": {"before", "old.go"}, "diff-new": {"after", "source.go"}, "commit": {p.commit.OID, ""}} {
		q := req
		q.Kind = kind
		d := contextData(t, a.readAutomation(q))
		if d["sourceRevision"] != want[0] || d["sourcePath"] != want[1] {
			t.Fatal("wrong source", kind, d)
		}
	}
	for _, change := range []func(*automation.Request){func(q *automation.Request) { q.Run = "old" }, func(q *automation.Request) { q.Repository = "other" }, func(q *automation.Request) { q.Page = "closed" }, func(q *automation.Request) { q.Revision = "stale" }, func(q *automation.Request) { q.StartLine = 999 }} {
		q := req
		change(&q)
		if a.readAutomation(q).Error == nil {
			t.Fatal("wrong context accepted", q)
		}
	}
	// Check query purity before intentionally replacing the document below.
	a.prefs.AutomationContentRead = false
	if original.Token != a.UIState().Token {
		t.Fatal("query changed state")
	}
	a.prefs.AutomationContentRead = true
	p.fileJob.busy = true
	if r := a.readAutomation(req); r.Error == nil || r.Error.Code != "context_not_ready" {
		t.Fatal("pending old payload attributed to new target", r)
	}
	p.fileJob.busy = false
	p.fileJob.err = "failure"
	if a.readAutomation(req).Error == nil {
		t.Fatal("failed payload served")
	}
	p.fileJob.err = ""
	setBodySourceFixture(p, textCode(p.currentPath, []byte("replacement")))
	if r := a.readAutomation(req); r.Error == nil || r.Error.Code != "stale_context" {
		t.Fatal("replacement buffer reused old key", r)
	}
	setBodySourceFixture(p, textCode(p.currentPath, []byte("new one\nnew two\nnew three\n")))
	a.prefs.AutomationContentRead = false
	if records != len(a.actions.Snapshot()) || len(a.commands.order) != 0 || p.queryText != "PRIVATE DRAFT" {
		t.Fatal("query changed state")
	}
}
func TestAutomationContextWindowsAndStableQuery(t *testing.T) {
	a, p, q := contextFixture(t)
	a.prefs.AutomationContentRead = true
	q.Revision = contextData(t, a.readAutomation(q))["revision"].(string)
	q.Kind = "commit"
	q.StartLine = 3
	q.LineCount = 2
	if d := contextData(t, a.readAutomation(q)); d["text"] != "body\nend" || d["endLine"] != float64(4) || d["hasMore"] != false {
		t.Fatal(d)
	}
	p.commit.Message = strings.Repeat("a", automationContextBytes+100)
	setBodySourceFixture(p, textCode("huge", []byte(strings.Repeat("中", automationContextBytes)+"\nnext")))
	q.Kind = "summary"
	q.Revision = ""
	q.StartLine, q.LineCount = 0, 0
	q.Revision = contextData(t, a.readAutomation(q))["revision"].(string)
	for _, kind := range []string{"commit", "file"} {
		q.Kind = kind
		d := contextData(t, a.readAutomation(q))
		text := d["text"].(string)
		if len(text) > automationContextBytes || !utf8.ValidString(text) || !d["truncated"].(bool) {
			t.Fatal("unbounded/invalid text", len(text), d["truncated"])
		}
	}
	q.Kind = "file"
	q.StartLine = 2
	q.LineCount = 1
	before := a.UIState()
	got := a.ExecuteUICommand(a.pageCommandRequest("automation.context", string(commandArguments(uiCommandArgs{Run: q.Run, Repository: q.Repository, Page: q.Page, Mode: q.Kind, Revision: q.Revision, Line: "2", Count: "1"}))))
	if got.Status != "completed" {
		t.Fatalf("%+v error=%+v", got, got.Error)
	}
	d := contextData(t, got.Data.(automation.Response))
	if d["text"] != "next" || !reflect.DeepEqual(before, a.UIState()) || len(a.commands.order) != 0 {
		t.Fatal("stable query diverged", d)
	}
}
func TestAutomationContentPermissionDraftPersistenceAndFailure(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	auxiliaryRun(t, a, "settings.edit", uiCommandArgs{Fields: []commandFormField{{Name: "automationContentRead", Value: "true"}}})
	if a.prefs.AutomationContentRead || a.automation.server != nil {
		t.Fatal("draft started access")
	}
	snapshot := a.UIState()
	*snapshot.Drafts.Settings.AutomationContentRead = false
	if !*a.settingsDraft.AutomationContentRead {
		t.Fatal("snapshot alias")
	}
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	json.Unmarshal(raw, &saved)
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels, inputs: saved.Inputs}}
	b.restorePanels()
	if b.prefs.AutomationContentRead || b.settingsDraft.AutomationContentRead == nil || !*b.settingsDraft.AutomationContentRead || b.automation.server != nil {
		t.Fatal("restored draft applied")
	}
	dir := filepath.Dir(prefPath())
	os.MkdirAll(filepath.Join(dir, "settings.json.tmp"), 0700)
	failed := a.ExecuteUICommand(a.pageCommandRequest("automation.configure", `{"contentRead":true}`))
	if failed.Status != "failed" || a.prefs.AutomationContentRead {
		t.Fatal("save failure applied", failed)
	}
	os.Remove(filepath.Join(dir, "settings.json.tmp"))
	auxiliaryRun(t, a, "automation.configure", uiCommandArgs{ContentRead: uiBool(true)})
	if !a.prefs.AutomationContentRead || a.prefs.AutomationEnabled || a.automation.server != nil {
		t.Fatal("content permission enabled listener")
	}
	raw, _ = os.ReadFile(prefPath())
	var applied prefs
	json.Unmarshal(raw, &applied)
	if !applied.AutomationContentRead || applied.AutomationEnabled {
		t.Fatal("independent preference not saved")
	}
	if !readingSettings(prefs{AutomationContentRead: true}, readingPrefs{}).AutomationContentRead {
		t.Fatal("absent draft cleared permission")
	}
}
func TestAutomationContextInputBounds(t *testing.T) {
	_, _, q := contextFixture(t)
	q.Kind = "file"
	q.Revision = "key"
	for _, change := range []func(*automation.Request){func(q *automation.Request) { q.Repository = "" }, func(q *automation.Request) { q.Kind = "path" }, func(q *automation.Request) { q.Revision = "" }, func(q *automation.Request) { q.StartLine = -1 }, func(q *automation.Request) { q.LineCount = 201 }, func(q *automation.Request) { q.StartLine = 1000000001 }, func(q *automation.Request) { q.RequestID = "id" }, func(q *automation.Request) { q.Method = "state" }} {
		r := q
		change(&r)
		if automation.Validate(r) == nil {
			t.Fatal("invalid query accepted", r)
		}
	}
}

func TestAutomationDiffContextSourcesIncludeRenameDeletionAndWorkingSnapshots(t *testing.T) {
	a, p, q := contextFixture(t)
	a.prefs.AutomationContentRead = true
	for _, tc := range []struct{ scope, status, oldRev, newRev string }{{"", "D", "before", "after"}, {"", "A", "before", "after"}, {"unstaged", "M", "INDEX", "WORKTREE"}, {"staged", "M", "HEAD", "INDEX"}, {"all", "M", "HEAD", "WORKTREE"}} {
		p.comparison.Scope = tc.scope
		p.file.Status = tc.status
		q.Kind = "summary"
		q.Revision = ""
		key := contextData(t, a.readAutomation(q))["revision"].(string)
		for _, side := range []string{"diff-old", "diff-new"} {
			r := q
			r.Kind = side
			r.Revision = key
			d := contextData(t, a.readAutomation(r))
			want := tc.newRev
			if side == "diff-old" {
				want = tc.oldRev
			}
			if d["sourceRevision"] != want {
				t.Fatal(tc, side, d)
			}
		}
	}
}
