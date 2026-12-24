package app

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestDraftThemeRawTextValidPreviewAndAtomicRejection(t *testing.T) {
	a, _, _ := operationFixture(t)
	installSettingsViewFixture(a)
	themeRun(t, a, "theme.editor", cmdexec.Args{Target: "accent-dark"})
	prefsKey := cmdkernel.Key(a.prefs)
	role := a.themeEditor.Role
	color := a.themeEditor.Draft.Colors[role]
	token := a.draftFormState("theme", "").Token
	r := auxiliaryRun(t, a, "theme.draft", cmdexec.Args{ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "name", Value: ""}, {Name: "hex", Value: "#12"}}})
	if a.themeEditor.Draft.Name != "" || a.themeEditor.Hex != "#12" || a.themeEditor.Error == "" || a.themeEditor.Draft.Colors[role] != color || !a.themeEditor.ReturnSettings || a.UIState().Drafts.ThemeEditor.Valid {
		t.Fatal("incomplete draft/last valid color lost", a.themeEditor)
	}
	if len(presentationFacts(r, "theme.draft.applied")) != 1 || auxiliaryOf(a.commands.executions[r.RequestID]).swap != nil {
		t.Fatal("missing fact or retained closure", r)
	}
	before := a.themeEditorSnapshot()
	for _, args := range []cmdexec.Args{
		{Fields: []cmdexec.FormField{{Name: "name", Value: "partial"}, {Name: "bogus", Value: "bad"}}},
		{Fields: []cmdexec.FormField{{Name: "name", Value: "first"}, {Name: "name", Value: "second"}}},
		{Role: "missing", Fields: []cmdexec.FormField{{Name: "hex", Value: "#aabbcc"}}},
		{ProjectionToken: token, Fields: []cmdexec.FormField{{Name: "name", Value: "stale"}}},
	} {
		r := a.ExecuteUICommand(a.pageCommandRequest("theme.draft", string(cmdexec.EncodeArgs(args))))
		if r.Status != "rejected" || len(r.Receipts) != 0 || !reflect.DeepEqual(a.themeEditorSnapshot(), before) {
			t.Fatal("invalid batch partly applied", r)
		}
	}
	auxiliaryRun(t, a, "theme.draft", cmdexec.Args{Role: "ui.Background", Fields: []cmdexec.FormField{{Name: "hex", Value: "#AABBCC"}}})
	if a.themeEditor.Hex != "#AABBCC" || a.themeEditor.Draft.Colors["ui.Background"] != "#aabbcc" || a.theme.Background != ui.Hex("#aabbcc") || a.themeEditor.Error != "" {
		t.Fatal("valid color did not preview independently of empty name")
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("theme.save", "{}")); r.Status != "rejected" || len(r.Receipts) != 0 || cmdkernel.Key(a.prefs) != prefsKey {
		t.Fatal("empty name saved", r)
	}
	auxiliaryRun(t, a, "theme.draft", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "name", Value: "New theme"}}})
	themeRun(t, a, "theme.save", cmdexec.Args{})
	if !a.settings || a.themeEditor.Open || a.prefs.CustomThemes[a.prefs.Theme].Name != "New theme" {
		t.Fatal("explicit save/return to settings changed")
	}
}

func draftCatalogFixture(t *testing.T) (*App, string, string) {
	t.Helper()
	a, s, _ := operationFixture(t)
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	ref, _ := a.catalog.store.Snapshot().Resolve(s.repo.Location())
	err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		c.Connections["test-connection"] = repocatalog.ConnectionProfile{ID: "test-connection", Name: "Test", Host: "host-a", Port: 2222}
		c.Executions["test-execution"] = repocatalog.ExecutionProfile{ID: "test-execution", Name: "Remote", Backend: repocatalog.SSHGit, Adapter: "ssh-helper", Git: "/shared/git", Python: "/shared/python"}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return a, ref.EntryID, ref.SourceID
}

func TestDraftCatalogOwnerTransitionsDetachAndRejectedCandidate(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	catalogKey := cmdkernel.Key(a.catalog.store.Snapshot())
	prefsKey := cmdkernel.Key(a.prefs)
	installCatalogPanelFixture(t, a)
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": entry, "name": "", "port": "2e", "kind": "ssh-git", "connection": "test-connection", "execution": "test-execution", "favorite": true})
	d := a.catalog.panel.Drafts[source]
	if d == nil || d.Name != "" || d.Port != "2e" || d.Execution != "test-execution" || !d.Favorite || a.catalog.panel.Selected != source {
		t.Fatal("raw draft/owner not preserved", d)
	}
	baseline := d.Baseline
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": source, "execution": "", "git": ""})
	if d.Git != "" || d.Python != "/shared/python" || d.Adapter != "ssh-helper" || d.Execution != "" || d.Baseline != baseline {
		t.Fatal("detach lost effective values/explicit clear/baseline", d)
	}
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": "new", "name": "Other draft"})
	before := a.catalogPanelSnapshot()
	for _, args := range []map[string]any{
		{"repository": source, "name": "partial", "kind": "bad"},
		{"repository": source, "name": "partial", "adapter": "bad"},
		{"repository": source, "projectionToken": "old", "path": "partial"},
		{"repository": "missing", "name": "invalid owner"},
	} {
		raw, _ := json.Marshal(args)
		r := a.ExecuteUICommand(a.pageCommandRequest("catalog.draft", string(raw)))
		if r.Status != "rejected" || !reflect.DeepEqual(a.catalogPanelSnapshot(), before) {
			t.Fatal("rejected edit mutated drafts", r)
		}
	}
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": source, "name": "Fixed owner"})
	if d.Name != "Fixed owner" || a.catalog.panel.Drafts["new"].Name != "Other draft" {
		t.Fatal("edited foreground draft")
	}
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": source, "kind": "local-git"})
	if d.Connection != "" || d.Execution != "" || d.Adapter != "local" || d.Port != "2e" {
		t.Fatal("source transition not atomic/raw fields cleared", d)
	}
	if cmdkernel.Key(a.catalog.store.Snapshot()) != catalogKey || cmdkernel.Key(a.prefs) != prefsKey || a.catalog.job.Busy || a.openJob.Busy || sshTask(a).Busy {
		t.Fatal("draft committed or probed")
	}
}

func TestDraftProfilesRawValuesAndBackendCandidate(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	key := cmdkernel.Key(a.catalog.store.Snapshot())
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "connection", "target": "test-connection", "name": "", "port": "-", "host": "unfinished host"})
	d := a.profileDraftFor("connection", "test-connection")
	if d.Name != "" || d.Port != "-" || d.Host != "unfinished host" {
		t.Fatal(d)
	}
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "execution", "target": "new", "mode": "ssh-git", "git": "", "python": "unfinished python", "connection": "test-connection"})
	e := a.profileDraftFor("execution", "new")
	if e.Adapter != "ssh-native" || e.Git != "" || e.Python != "unfinished python" {
		t.Fatal(e)
	}
	before := a.catalogPanelSnapshot()
	r := a.ExecuteUICommand(a.pageCommandRequest("catalog.profile.draft", `{"kind":"execution","name":"partial","mode":"bad"}`))
	if r.Status != "rejected" || !reflect.DeepEqual(before, a.catalogPanelSnapshot()) {
		t.Fatal("invalid candidate mutated profile", r)
	}
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "execution", "mode": "local-git"})
	if e.Adapter != "local" || e.Python != "unfinished python" || cmdkernel.Key(a.catalog.store.Snapshot()) != key {
		t.Fatal("backend edit saved/reset hidden text")
	}
	// The exposed form belongs to the visible section even if the last selected
	// profile was of the other kind; queries must not silently create a draft.
	catalogRun(t, a, "catalog.profile.select", map[string]any{"kind": "connection", "target": "test-connection"})
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
	before = a.catalogPanelSnapshot()
	f := a.UIState().DraftForms["profile"]
	if f.Target != "execution/new" || !reflect.DeepEqual(before, a.catalogPanelSnapshot()) {
		t.Fatal("query used the other section or created draft", f)
	}
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "execution", "target": "new", "projectionToken": f.Token, "connection": "unsent-reference"})
	if a.profileDraftValue("execution", "new").Connection != "unsent-reference" {
		t.Fatal("incomplete reference lost")
	}
}

func TestDraftAllFormsRecoveryNoReplayOrSavedSettings(t *testing.T) {
	a, entry, _ := draftCatalogFixture(t)
	installSettingsViewFixture(a)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	auxiliaryRun(t, a, "theme.draft", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "name", Value: ""}, {Name: "hex", Value: "#1e"}}})
	auxiliaryRun(t, a, "repo.draft", cmdexec.Args{Target: "local", Fields: []cmdexec.FormField{{Name: "path", Value: "unfinished local path"}}})
	auxiliaryRun(t, a, "repo.draft", cmdexec.Args{Target: "ssh", Fields: []cmdexec.FormField{{Name: "host", Value: "pending-host"}, {Name: "port", Value: "2e"}, {Name: "path", Value: "relative path"}, {Name: "python", Value: "hidden python"}, {Name: "adapter", Value: "ssh-native"}}})
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": entry, "path": "pending catalog", "port": "-"})
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "connection", "name": "", "port": "1e"})
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	state := a.UIState()
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var w workspaceState
	if err := json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &w.Panels}}
	b.catalog.store = a.catalog.store
	b.restorePanels()
	if !reflect.DeepEqual(b.themeEditor, a.themeEditor) || sshForm(b) != sshForm(a) || b.pathInput != a.pathInput || !reflect.DeepEqual(b.catalogPanelSnapshot(), a.catalogPanelSnapshot()) || len(b.commands.executions) != 0 || b.openJob.Busy || sshTask(b).Busy || b.catalog.job.Busy {
		t.Fatal("raw drafts not restored or commands replayed")
	}
	for panel, old := range state.DraftForms {
		if b.UIState().DraftForms[panel].Token == old.Token {
			t.Fatal("runtime CAS survived restart", panel)
		}
	}
	if _, err := os.Stat(prefPath()); !os.IsNotExist(err) {
		t.Fatal("draft wrote settings", err)
	}
	for _, raw := range []string{`{"target":"ssh","fields":[{"name":"port","value":"first"},{"name":"bogus","value":"bad"}]}`, `{"target":"ssh","fields":[{"name":"port","value":null}]}`, `{"target":"ssh","fields":[{"name":"adapter","value":"bad"}]}`} {
		before := sshForm(b)
		r := b.ExecuteUICommand(b.pageCommandRequest("repo.draft", raw))
		if r.Status != "rejected" || sshForm(b) != before {
			t.Fatal("bad SSH batch changed draft", r)
		}
	}
}

func TestDraftSSHCloseOwnsJobsAndRejectsLateSession(t *testing.T) {
	a, _, _ := appSSHFixture(t)
	holdProbe(t, a) // there is no window yet
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	session := a.connections.State.Session()
	a.openJob = cmdexec.Slot{Busy: true, Seq: 5}
	a.connections.State = a.connections.State.WithOpening(4) // another open replaced the dialog's job
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "ssh"})
	if !a.openJob.Busy || !sshTask(a).Busy || sshForm(a).Open {
		t.Fatal("closed unrelated job")
	}
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	if !a.sshWindowGone(true, session) || a.sshWindowGone(false, session) {
		t.Fatal("reopened session accepted old result")
	}
	a.connections.State = a.connections.State.WithOpening(a.openJob.Seq)
	sshTask(a).Stop()
	holdProbe(t, a)
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "ssh"})
	if a.openJob.Busy || sshTask(a).Busy {
		t.Fatal("owned jobs not stopped")
	}
}

func TestDraftSSHDismissReopenPendingOpenAndProbe(t *testing.T) {
	for _, id := range []string{"repo.ssh.open", "repo.ssh.probe"} {
		t.Run(id, func(t *testing.T) {
			a, repo, wait := appSSHFixture(t)
			openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
			args := cmdexec.Args{Host: "host-a"}
			if id == "repo.ssh.open" {
				args.Path = repo
			}
			r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "ssh"})
			openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
			if done := wait(r.RequestID); done.Status != "canceled" {
				t.Fatal(done)
			}
			if a.sessions.Len() != 0 || len(a.prefs.SSHProfiles) != 0 || testedServer(a) != nil {
				t.Fatal("late result applied after reopen")
			}
		})
	}
}

func TestDraftWidgetsUseCommandsAndKeepNativeInputIdentity(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	a.refreshTheme()
	installCatalogPanelFixture(t, a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": "new"})
	bounds := map[string]ui.Rect{}
	newTester := func(body func(*ui.Context), width, height int) *ui.Tester {
		tt := ui.NewTester(func(c *ui.Context) {
			a.beginWorkspaceFrame()
			c.SetTheme(a.theme)
			ui.Box(c).Fill()
			body(c)
			a.endWorkspaceFrame(c)
			bounds = map[string]ui.Rect{}
			for _, key := range a.keyboardUI.InputKeys() {
				bounds[key], _ = a.keyboardUI.InputBounds(key)
			}
		}, width, height)
		tt.Frame()
		tt.Frame()
		return tt
	}
	clickInput := func(tt *ui.Tester, key string) {
		t.Helper()
		r, ok := bounds[key]
		if !ok || r.W == 0 {
			t.Fatal("input missing", key, r)
		}
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	}
	tt := newTester(a.catalogView, 1100, 800)
	clickInput(tt, "catalog/new/name")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("zhong", 5)
	tt.Type("中文草稿")
	if a.catalogDraftFor("new").Name != "中文草稿" {
		t.Fatal("composition draft lost")
	}
	assertCommand := func(id string) {
		t.Helper()
		if len(a.commands.order) == 0 || a.commands.executions[a.commands.order[len(a.commands.order)-1]].Result.CommandID != id {
			t.Fatal("widget bypassed command", id)
		}
	}
	assertCommand("catalog.draft")
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "connections"})
	tt.Frame()
	tt.Frame()
	clickInput(tt, "profile/connection/new/port")
	tt.Type("1e")
	assertCommand("catalog.profile.draft")
	if a.profileDraftFor("connection", "new").Port != "1e" {
		t.Fatal("port normalized")
	}
	// The actual theme widget shares the same command path and keeps invalid Hex.
	a.catalog.panel.Open = false
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	tt = newTester(a.themeEditorView, 900, 850)
	clickInput(tt, "theme/hex")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12")
	if a.themeEditor.Hex != "#12" {
		t.Fatal(a.themeEditor.Hex)
	}
	assertCommand("theme.draft")
	themeRun(t, a, "theme.cancel", cmdexec.Args{})
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	tt = newTester(a.sshOpenView, 900, 850)
	clickInput(tt, "ssh/port")
	tt.Type("2e")
	if sshForm(a).Port != "2e" {
		t.Fatal(sshForm(a).Port)
	}
	assertCommand("repo.draft")
	tt.Key(0, ui.KeyEscape)
	if sshForm(a).Open {
		t.Fatal("Escape did not close")
	}
	assertCommand("panel.close")
	// Welcome path edits must never run the path being typed.
	a.sessions = workspacenav.Tabs[*session]{}
	tt = newTester(a.welcome, 1100, 850)
	clickInput(tt, "path")
	tt.Type("/incomplete/path")
	if a.pathInput != "/incomplete/path" || a.openJob.Busy {
		t.Fatal("welcome executed draft")
	}
	assertCommand("repo.draft")
	// Stable runtime results are bounded summaries rather than raw input copies.
	last := a.commands.executions[a.commands.order[len(a.commands.order)-1]].Result.RequestID
	result, _ := a.UICommandResult(last)
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), "/incomplete/path") {
		t.Fatal("receipt retained raw path")
	}
}
