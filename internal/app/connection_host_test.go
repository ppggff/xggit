package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature/catalog"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestConnectionReferenceMenuUsesOneSemanticRoot(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	catalog := a.catalog.Store().Snapshot()
	execution := catalog.Entries[entry].Sources[source].ExecutionID
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
	catalogRun(t, a, "catalog.profile.select", map[string]any{"kind": "execution", "target": execution})
	tt := ui.NewTester(a.catalogView, 1100, 800)
	menu := fmt.Sprintf(a.tr("引用来源：%d"), len(catalog.ExecutionRefs(execution)))
	if err := tt.Click(menu); err != nil {
		t.Fatal(err)
	}
	roots := len(a.commands.order)
	label := catalog.Entries[entry].Label() + " · " + catalog.SourceDisplay(catalog.Entries[entry].Sources[source])
	if err := tt.ChooseMenuItem(label); err != nil {
		t.Fatal(err)
	}
	if shownCatalog(a).Section != "repositories" || shownCatalog(a).Selected != source || len(a.commands.order) != roots+1 {
		t.Fatal("reference menu did not switch section and target in one root", a.error)
	}
	result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if result.Status != "completed" || result.CommandID != "catalog.select" || len(presentationFacts(result, "catalog.panel.changed")) != 1 {
		t.Fatal("reference selection missing actual fact", result.Status, result.Error)
	}
}
func TestConnectionSSHProbeUsesPublishedEditAndKeepsDraftUnapplied(t *testing.T) {
	a, _, wait := appSSHFixture(t)
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	var frame connectionFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.sshFrame(c) }, 700, 600)
	v := frame.model.Values()
	report := connectionui.Report{Actions: []connectionui.Action{
		{Kind: connectionview.EditField, Source: "button", Scene: v.Scene, PanelToken: v.PanelToken, DraftToken: v.DraftToken, Name: "host", Value: "host-a"},
		{Kind: connectionview.ProbeSSH, Source: "button", Scene: v.Scene, PanelToken: v.PanelToken, DraftToken: v.DraftToken},
	}}
	if err := a.consumeConnectionReport(frame, report); err != nil {
		t.Fatal(err)
	}
	result := wait(a.commands.order[len(a.commands.order)-1])
	if result.Status != "completed" || sshForm(a).Host != "host-a" || a.UIState().SSHProbe.Endpoint.Host != "host-a" || testedServer(a) == nil || a.sessions.Len() != 0 || len(a.prefs.SSHProfiles) != 0 {
		t.Fatal("probe used old draft or saved/opened repository", result.Status, result.Error)
	}
}
func TestConnectionSSHActualProbeButton(t *testing.T) {
	a, _, wait := appSSHFixture(t)
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	auxiliaryRun(t, a, "repo.draft", cmdexec.Args{Target: "ssh", Fields: []cmdexec.FormField{{Name: "host", Value: "host-a"}}})
	tt := ui.NewTester(a.sshOpenView, 700, 600)
	roots := len(a.commands.order)
	tt.SetLocale("en")
	if !tt.HasText("xggit uses your OpenSSH configuration. Set up public key login before testing the connection.") {
		t.Fatal("English SSH setup guidance is missing")
	}
	tt.SetLocale("zh-Hans")
	if !tt.HasText("xggit 使用系统 SSH 配置。请先配置公钥登录，再测试连接。") {
		t.Fatal("Chinese SSH setup guidance is missing")
	}
	if err := tt.Click(a.tr("测试连接")); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots+1 {
		t.Fatal("probe button not semantic root", a.error)
	}
	result := wait(a.commands.order[len(a.commands.order)-1])
	if result.Status != "completed" || testedServer(a) == nil || result.CommandID != "repo.ssh.probe" {
		t.Fatal("probe button failed", result.Status, result.Error)
	}
}
func TestConnectionSSHSetupGuideLink(t *testing.T) {
	a, _, _ := appSSHFixture(t)
	var opened []string
	a.openExternal = func(url string) error {
		opened = append(opened, url)
		return nil
	}
	if r := a.ExecuteUICommand(commandRequest("repo.ssh.help", `{}`)); r.Status == "completed" || len(opened) != 0 {
		t.Fatal("guide opened without its SSH dialog", r.Status, opened)
	}
	openTestPanel(t, a, "repo.ssh.dialog", cmdexec.Args{})
	auxiliaryRun(t, a, "repo.draft", cmdexec.Args{Target: "ssh", Fields: []cmdexec.FormField{{Name: "host", Value: "host-a"}}})
	draft := sshForm(a)
	tt := ui.NewTester(a.sshOpenView, 700, 600)
	tt.SetLocale("en")
	if _, ok := tt.AccessByRole(ui.RoleLink, "SSH setup guide"); !ok {
		t.Fatal("setup guide is missing its accessible link role")
	}
	if err := tt.Click("SSH setup guide"); err != nil {
		t.Fatal(err)
	}
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if result.CommandID != "repo.ssh.help" || result.Status != "completed" || len(presentationFacts(result, "ssh.help.opened")) != 1 {
		t.Fatal("setup guide did not record a browser handoff", result.Status, result.Error)
	}
	if len(opened) != 1 || opened[0] != "https://github.com/ppggff/xggit/blob/main/README.md#open-a-repository-over-ssh" || sshForm(a) != draft {
		t.Fatal("setup guide used the wrong target or altered the SSH draft", opened, sshForm(a))
	}
	a.openExternal = func(string) error { return errors.New("desktop handoff failed") }
	r := a.ExecuteUICommand(commandRequest("repo.ssh.help", `{}`))
	if r.Status == "completed" || len(presentationFacts(r, "ssh.help.opened")) != 0 || sshForm(a) != draft {
		t.Fatal("failed browser handoff was reported as successful or altered the draft", r.Status, r.Error)
	}
}
func TestConnectionWelcomeInputSubmitOpensItsPublishedPath(t *testing.T) {
	a, p, _, _ := catalogActivationFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	queue := fileSelectionQueue(a)
	tt := ui.NewTester(a.welcome, 1100, 800)
	if err := tt.Click(a.tr("本地 Git 仓库路径")); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(p.repo.Path)
	roots := len(a.commands.order)
	tt.Key(0, ui.KeyEnter)
	if len(a.commands.order) != roots+1 {
		t.Fatal("enter did not submit exactly once", a.catalog.State.Path(), a.error)
	}
	result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	result = waitReadLifecycle(t, a, queue, result)
	if result.Status != "completed" || result.CommandID != "repo.open" || a.current() == nil || a.current().repo.Location() != p.repo.Location() {
		t.Fatal("welcome did not open published draft", result.Status, result.Error)
	}
}

func TestConnectionCatalogPendingSaveCannotAdoptEquivalentStore(t *testing.T) {
	a, _, source := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": source})
	a.catalog.Store().Close()
	replacement, err := repocatalog.Open(filepath.Dir(prefPath()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { replacement.Close() })
	replace := false
	tt := ui.NewTester(func(c *ui.Context) {
		if replace {
			useCatalog(a, replacement)
			replace = false
		}
		a.catalogView(c)
	}, 1100, 800)
	bounds, ok := tt.Find(a.tr("保存"))
	if !ok {
		t.Fatal("save absent")
	}
	roots := len(a.commands.order)
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	replace = true
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	if len(a.commands.order) != roots {
		t.Fatal("pending save adopted a new Store instance", a.error)
	}
}
func TestConnectionWelcomePendingClickCannotOpenNewDefaultSource(t *testing.T) {
	a, entry, source := draftCatalogFixture(t)
	a.sessions = workspacenav.Tabs[*session]{}
	catalog := a.catalog.Store().Snapshot()
	name := catalog.Entries[entry].Label()
	replace := false
	tt := ui.NewTester(func(c *ui.Context) {
		if replace {
			if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
				e := c.Entries[entry]
				s := e.Sources[source]
				s.ID = "source-ui-replacement"
				s.Local = &repocatalog.LocalLocation{Path: "/nonexistent/ui-replacement"}
				s.CanonicalIdentity = ""
				s.TargetObserved = false
				e.Sources[s.ID] = s
				e.DefaultSourceID = s.ID
				c.Entries[entry] = e
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			replace = false
		}
		a.welcome(c)
	}, 1100, 800)
	bounds, ok := tt.Find(name)
	if !ok {
		t.Fatal("welcome row absent", name)
	}
	roots := len(a.commands.order)
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	replace = true
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	if len(a.commands.order) != roots || a.openJob.Busy {
		t.Fatal("old click opened replacement source", a.error)
	}
}

func TestConnectionCatalogReadingRestoresWithoutReplayingDraftOrJobs(t *testing.T) {
	a, _, source := draftCatalogFixture(t)
	openCatalogWindow(t, a)
	catalogRun(t, a, "catalog.select", map[string]any{"repository": source})
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": source, "kind": "ssh-git", "host": "pending host", "port": "2e"})
	setCatalog(a, func(v *catalog.SavedWindow) { v.ScrollY = 100000 })
	tt := ui.NewTester(a.catalogView, 620, 380)
	tt.Frame()
	_, reading, mounted := a.connectionUI.CatalogReading()
	if !mounted || reading.Y <= 0 || reading.Y >= 100000 {
		t.Fatal("native editor scroll not clamped", reading)
	}
	saved := a.catalog.Saved(a.catalogHost()).Catalog
	if saved.ScrollY != reading.Y {
		t.Fatal("snapshot missed final native reading", saved.ScrollY, reading.Y)
	}
	saved.ScrollY = 17
	roots := len(a.commands.order)
	version := a.catalog.Reading(a.catalogHost()).Version
	restoreCatalog(a, saved)
	if a.catalog.Reading(a.catalogHost()).Version <= version || a.catalog.Reading(a.catalogHost()).Y != 17 {
		t.Fatal("old component replaced installed reading")
	}
	tt.Frame()
	_, draft := a.catalog.Draft(source)
	if draft.Host != "pending host" || draft.Port != "2e" || len(a.commands.order) != roots || a.catalog.Slot().Busy || a.openJob.Busy || sshTask(a).Busy {
		t.Fatal("restoration submitted draft, executed probe or lost raw text", draft)
	}
}
func TestConnectionExecutionEditorActualSavePersistsEditedDraft(t *testing.T) {
	a, _, wait := sharedProfileFixture(t)
	openCatalogWindow(t, a)
	catalogRun(t, a, "catalog.section", map[string]any{"mode": "executions"})
	catalogRun(t, a, "catalog.profile.select", map[string]any{"kind": "execution", "target": "new"})
	wrapper := appGitWrapper(t)
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "execution", "target": "new", "mode": "local-git", "git": wrapper})
	tt := ui.NewTester(a.catalogView, 1100, 800)
	label, ok := tt.Find(a.tr("显示名称"))
	if !ok {
		t.Fatal("name absent")
	}
	tt.ClickAt(label.X+175, label.Y+label.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("UI local execution")
	if a.catalog.Profile("execution", "new").Name != "UI local execution" {
		t.Fatal("text did not use draft command", a.error)
	}
	roots := len(a.commands.order)
	if err := tt.Click(a.tr("保存")); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots+1 {
		t.Fatal("save has no single root", a.error)
	}
	result := wait(a.commands.order[len(a.commands.order)-1])
	if result.Status != "completed" || result.CommandID != "execution.configure" || len(presentationFacts(result, "execution.configured")) != 1 {
		t.Fatal("profile not actually configured", result.Status, result.Error)
	}
	found := false
	for _, profile := range a.catalog.Store().Snapshot().Executions {
		if profile.Name == "UI local execution" && profile.Git == wrapper {
			found = true
		}
	}
	if !found {
		t.Fatal("saved profile not in catalog")
	}
}
