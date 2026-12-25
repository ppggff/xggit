package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/repocatalog"
)

// catalogReport is one control of the window as it is drawn now.
func catalogReport(a *App, kind connectionview.ActionKind, source, value string) (connectionFrame, connectionui.Report) {
	var f connectionFrame
	_ = ui.NewTester(func(c *ui.Context) { f = a.catalogFrame(c) }, 900, 700)
	v := f.model.Values()
	return f, connectionui.Report{Actions: []connectionui.Action{{Kind: kind, Source: source, Value: value, Scene: v.Scene, PanelToken: v.PanelToken, DraftToken: v.DraftToken}}}
}

func TestClosingTheSSHWindowEndsOnlyItsOwnOpening(t *testing.T) {
	a, repo, _ := appSSHFixture(t)
	queue, wait := gitSettingQueue(t, a)
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	other := a.ExecuteUICommand(a.pageCommandRequest("git.probe", `{}`))
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(cmdexec.Args{Host: "own-opening", Path: repo, Adapter: "ssh-helper"}))))
	first, second := commandRecordCallback(t, queue), commandRecordCallback(t, queue)
	if !a.openJob.Busy || !gitTask(a).Busy {
		t.Fatal("not running", other.Status, r.Status)
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "ssh"})
	if a.openJob.Busy || !gitTask(a).Busy {
		t.Fatal("opening busy", a.openJob.Busy, "other command busy", gitTask(a).Busy)
	}
	first()
	second()
	if r = wait(r.RequestID); r.Status != "canceled" || a.sessions.Len() != 0 {
		t.Fatal(r.Status, r.Error)
	}
	if other = wait(other.RequestID); other.Status != "completed" {
		t.Fatal("the other command", other.Status, other.Error)
	}
}

func TestOpeningThatLostItsWindowIsRecordedAsCanceled(t *testing.T) {
	a, _, _ := operationFixture(t)
	task := &cmdexec.Task{}
	a.commands.activeTask = task
	defer func() { a.commands.activeTask = nil }()
	if a.sshWindowGone(false, 0) || task.Override != "" {
		t.Fatal("an opening without a window")
	}
	if !a.sshWindowGone(true, 0) || task.Override != "canceled" || a.openJob.Result != "canceled" {
		t.Fatal(task.Override, a.openJob.Result)
	}
}

func TestClosingTheCatalogEndsItsVerification(t *testing.T) {
	a, q, wait := sharedProfileFixture(t)
	catalogRun(t, a, "catalog.open", map[string]any{})
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
	r := a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"name":"old","kind":"local-git"}`))
	late := receiveProfileCallback(t, q)
	catalogRun(t, a, "catalog.open", map[string]any{"visible": false})
	if now, _ := a.UICommandResult(r.RequestID); now.Status != "canceled" || a.catalog.job.Busy {
		t.Fatal("the verification goes on", now.Status, a.catalog.job.Busy)
	}
	late()
	wait(r.RequestID)
}

func TestTestedServerIsNamedInTheLogs(t *testing.T) {
	a, _, wait := appSSHFixture(t)
	holdProbe(t, a)
	if at := sshTask(a).Location; !strings.HasPrefix(at, "ssh://") || !strings.Contains(at, "host-a") {
		t.Error(at)
	}
	wait(a.commands.order[len(a.commands.order)-1])
}

func TestCatalogFollowsTheGitProgramOfTheSettings(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	profiles := sharedProfiles{a}
	before, after, err := profiles.SyncGit("/new/git")
	if err != nil || after.Revision == before.Revision || after.Executions[repocatalog.LocalDefaultExecution].Git != "/new/git" {
		t.Fatal(err, before.Revision, after.Revision)
	}
	if before, after, err = profiles.SyncGit("/new/git"); err != nil || after.Revision != before.Revision {
		t.Fatal("the same program is written again", err)
	}
	a.openQueue = []string{"/waiting"}
	if a.catalogChangeDisabled() == "" {
		t.Fatal("changed while a repository waits to be opened")
	}
}

func TestUsedUpProfileDraftLeavesTheWindow(t *testing.T) {
	kind, target := connections.Execution, "used"
	key, other := connectionform.Key(kind, target), connectionform.Key(kind, "other")
	for name, c := range map[string]struct{ selected, saved, now string }{
		"saved":           {key, "stored", connectionform.Key(kind, "stored")},
		"removed":         {key, "", connectionform.Key(kind, connectionform.NewProfile)},
		"another removed": {other, "", other},
	} {
		a, _, _ := draftCatalogFixture(t)
		installCatalogPanelFixture(t, a)
		a.catalog.panel.ProfileSelected = c.selected
		a.catalog.panel.ProfileDrafts = map[string]*connectionform.Draft{key: {Name: "typed"}, other: {Name: "kept"}}
		epoch, input := a.catalog.panelEpoch, a.catalog.inputSession
		a.navigator.dirty = false
		effects, install := sharedProfiles{a}.Settle(connections.Settlement{Kind: kind, Target: target, Saved: c.saved, Owned: true})
		install()
		if p := a.catalog.panel; len(effects) != 1 || p.ProfileSelected != c.now || p.ProfileDrafts[key] != nil || p.ProfileDrafts[other] == nil {
			t.Error(name, len(effects), p.ProfileSelected)
		}
		if a.catalog.panelEpoch != epoch+1 || a.catalog.inputSession != input+1 || !a.navigator.dirty {
			t.Error(name, "leaves inputs, tokens or the palette as they were")
		}
	}
	a, _, _ := draftCatalogFixture(t)
	installCatalogPanelFixture(t, a)
	a.navigator.dirty = false
	if effects, install := (sharedProfiles{a}).Settle(connections.Settlement{Kind: kind, Target: target}); len(effects) != 0 {
		t.Error("a draft of someone else was used up")
	} else if install(); !a.navigator.dirty {
		t.Error("the palette keeps the old profiles")
	}
}

func TestCatalogWindowTellsOfItsLastCommandOnly(t *testing.T) {
	a, _, _ := operationFixture(t)
	p := &a.catalog.panel
	refused := &cmdkernel.Error{Message: "refused"}
	a.noteCatalogResult(cmdexec.Result{Status: "failed", Error: refused})
	if p.interactionError != "refused" {
		t.Fatal(p.interactionError)
	}
	a.noteCatalogResult(cmdexec.Result{Status: "accepted", RequestID: "running"})
	if p.interactionError != "" || p.interactionRequest != "running" {
		t.Fatal(p.interactionError, p.interactionRequest)
	}
	a.noteCatalogResult(cmdexec.Result{Status: "canceled", Error: refused})
	if p.interactionError != "" || p.interactionRequest != "" {
		t.Fatal("a canceled command is no failure", p.interactionError, p.interactionRequest)
	}
}

func TestCatalogRefusesWhatItDoesNotShow(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	installCatalogPanelFixture(t, a)
	for _, c := range []struct {
		kind          connectionview.ActionKind
		source, value string
	}{
		{connectionview.FollowReference, "menu", "gone"}, {connectionview.SelectSource, "menu", "gone"}, {connectionview.UseSource, "menu", "gone"},
		{connectionview.SelectRow, "internal", "gone"}, {connectionview.ActivateRow, "button", "gone"}, {connectionview.ArchiveRepository, "button", ""},
	} {
		roots := len(a.commands.order)
		if f, report := catalogReport(a, c.kind, c.source, c.value); a.consumeConnectionReport(f, report) == nil || len(a.commands.order) != roots {
			t.Error("accepted", c.kind)
		}
	}
	catalogRun(t, a, "catalog.select", map[string]any{"repository": source})
	if f, report := catalogReport(a, connectionview.ArchiveRepository, "button", ""); a.consumeConnectionReport(f, report) == nil {
		t.Error("archived without the menu that asks")
	}
	catalogRun(t, a, "catalog.select", map[string]any{"repository": "new"})
	f, report := catalogReport(a, connectionview.SelectRow, "internal", entry)
	report.Actions = append(report.Actions, report.Actions[0])
	report.Actions[1].Kind = connectionview.ActivateRow
	// Without a window the second command is refused, after it has been asked for.
	if err := a.consumeConnectionReport(f, report); err == nil || err.Error() != "此命令需要应用窗口" || a.catalog.panel.Selected != source {
		t.Error("a double click does not select and open", a.catalog.panel.Selected, err)
	}
}

func TestReportOfAnEarlierCatalogWindowIsLeftOut(t *testing.T) {
	a, _, _ := draftCatalogFixture(t)
	installCatalogPanelFixture(t, a)
	for name, change := range map[string]func(){
		"inputs":  func() { a.catalog.inputSession++ },
		"reading": func() { a.catalog.readingVersion++ },
		"closed":  func() { a.catalog.panel.Open = false },
	} {
		f, report := catalogReport(a, connectionview.FilterQuery, "internal", "typed")
		change()
		if err := a.consumeConnectionReport(f, report); err == nil || a.catalog.panel.Query != "" {
			t.Error("accepted after a change of", name)
		}
	}
	if a.installCatalogReading(1, connectionview.Reading{Version: 2}) == nil {
		t.Error("a position of an earlier list")
	}
}

func TestWelcomeOpensOnlyWhatItLists(t *testing.T) {
	a, _, _ := operationFixture(t)
	rows := []connectionview.Row{{ID: "/recent"}}
	recent := connectionui.Action{Kind: connectionview.OpenRecentLocal, Value: "/recent"}
	if order, err := a.welcomeOrder(connectionview.Values{}, rows)(connections.Tokens{}, recent); err != nil || order.Command != "repo.open" {
		t.Error(order, err)
	}
	if _, err := a.welcomeOrder(connectionview.Values{Available: true}, rows)(connections.Tokens{}, recent); err == nil {
		t.Error("the catalog lists the repositories")
	}
	recent.Value = "/gone"
	if _, err := a.welcomeOrder(connectionview.Values{}, rows)(connections.Tokens{}, recent); err == nil {
		t.Error("a path that is not listed")
	}
}

func TestSavedSettingsReachWhatDependsOnThem(t *testing.T) {
	a, _, p := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	p.readingOptions = nil
	was := a.prefs.Wrap
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Wrap = !was })
	editForm(a, func(f *preferences.Form) { f.GitExecutable = appGitWrapper(t) })
	a.navigator.dirty = false
	r := a.ExecuteUICommand(a.pageExportRequest("settings.apply", cmdexec.Args{}))
	if r = wait(r.RequestID); r.Status != "completed" || a.prefs.Wrap == was {
		t.Fatal(r.Status, r.Error)
	}
	if a.effectiveReadingOptions(p).Wrap != was {
		t.Error("an open page takes over a new default")
	}
	if !a.navigator.dirty {
		t.Error("what depends on the settings is not brought up to date")
	}
}

func TestAnotherGitProgramForgetsTheLastTest(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	installSettingsViewFixture(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("git.probe", string(cmdexec.EncodeArgs(cmdexec.Args{Executable: cmdexec.Text(appGitWrapper(t))}))))
	if r = wait(r.RequestID); r.Status != "completed" || gitProgram(a).Probe == nil {
		t.Fatal(r.Status, r.Error)
	}
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "gitExecutable", Value: "/another/git"}}})
	if gitProgram(a).Probe != nil {
		t.Fatal("shows the test of the earlier program")
	}
}

func TestServerOfARefusedCommitIsNotRemembered(t *testing.T) {
	a, _, _ := operationFixture(t)
	begin := func() *cmdexec.Execution {
		id := newCommandRequestID()
		k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: id, CommandID: "repo.ssh.open"})
		if err != nil {
			t.Fatal(err)
		}
		return cmdexec.New(cmdexec.Result{RequestID: id, CommandID: "repo.ssh.open"}, k, nil)
	}
	e := begin()
	e.Kernel.Cancel("canceled", "test")
	if a.rememberSSHServer(e, gitread.SSHConfig{Host: "late"}) || len(a.prefs.SSHProfiles) != 0 || len(e.Kernel.Snapshot().Receipts) != 0 {
		t.Fatal("remembered a server that no receipt tells of", a.prefs.SSHProfiles)
	}
	if e = begin(); !a.rememberSSHServer(e, gitread.SSHConfig{Host: "kept"}) || len(a.prefs.SSHProfiles) != 1 {
		t.Fatal("forgot the server", a.prefs.SSHProfiles)
	}
}

func TestProfileThatFailsOnItsSecondServerIsRecordedAsPartial(t *testing.T) {
	a, _, wait := sharedProfileFixture(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\ncase \"$*\" in *zeta*) exit 255;; esac\nfor last do :; done\nexec /bin/sh -c \"$last\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Cleanup(func() { a.sshTransport.Close() })
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		for _, name := range []string{"alpha", "zeta"} {
			if err := c.PutConnection(repocatalog.ConnectionProfile{ID: name, Name: name, Host: name}); err != nil {
				return err
			}
		}
		if err := c.PutExecution(repocatalog.ExecutionProfile{ID: "remote", Name: "Remote", Backend: repocatalog.SSHGit, Git: "git", Adapter: "ssh-native"}); err != nil {
			return err
		}
		_, err := c.RegisterObserved(repocatalog.Source{Kind: repocatalog.SSHGit, ExecutionID: "remote", CanonicalIdentity: "alpha", TargetObserved: true, SSH: &repocatalog.SSHLocation{ConnectionID: "alpha", Path: "/repo"}}, []string{"alpha:/repo"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	before := a.catalog.store.Snapshot().Revision
	r := wait(a.ExecuteUICommand(a.pageCommandRequest("execution.configure", `{"target":"remote","name":"Other","connection":"zeta"}`)).RequestID)
	if r.Status != "failed" || len(presentationFacts(r, "execution.probed")) != 1 || len(presentationFacts(r, "execution.configured")) != 0 || len(r.Tasks) != 2 || r.Tasks[0].Status != "ok" || r.Tasks[1].Status != "ssh-error" {
		t.Fatal("lost what the first server answered", r.Status, r.Error, r.Tasks)
	}
	record := retainedCommandRecord(t, a, r.ActionID)
	if record.Status != "partial" || !record.AfterApplied || record.Receipts == nil || len(record.Receipts.Items) != 1 || record.Receipts.Items[0].Effects[0].Kind != "execution.probed" {
		t.Fatal("recorded something else", record.Status, record.Receipts)
	}
	if a.catalog.store.Snapshot().Revision != before {
		t.Fatal("saved a profile that does not work everywhere")
	}
}
