package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scanChanged reviews one source file of this repository after a change. The
// text it replaces must still be there, so a case cannot outlive its code.
func scanChanged(t *testing.T, file, old, replacement string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../..", file))
	if err != nil {
		t.Fatal(err)
	}
	source := string(data)
	if old != "" {
		if strings.Count(source, old) != 1 {
			t.Fatal("the code of this case has changed", file, old)
		}
		source = strings.Replace(source, old, replacement, 1)
	} else {
		source += "\n" + replacement + "\n"
	}
	root := t.TempDir()
	writeSource(t, root, "base.go", fixture)
	path := filepath.Join(root, file)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	var issues []string
	for _, issue := range report.Violations {
		if strings.HasPrefix(issue, "update or restart") || strings.HasPrefix(issue, "update execution") || strings.HasPrefix(issue, "update control") || strings.HasPrefix(issue, "restart") || strings.HasPrefix(issue, "process") || strings.HasPrefix(issue, "UI helper") || strings.Contains(issue, "receipt fact") {
			issues = append(issues, issue)
		}
	}
	return strings.Join(issues, "\n")
}

type authorityCase struct{ file, old, replacement, want string }

func checkAuthority(t *testing.T, cases []authorityCase) {
	t.Helper()
	clean := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.file+" "+tc.replacement, func(t *testing.T) {
			if !clean[tc.file] {
				if issues := scanChanged(t, tc.file, "", ""); issues != "" {
					t.Fatal("reviewed code was refused", issues)
				}
				clean[tc.file] = true
			}
			if issues := scanChanged(t, tc.file, tc.old, tc.replacement); !strings.Contains(issues, tc.want) {
				t.Fatal("change was not refused", issues)
			}
		})
	}
}

const (
	updatesDir = "internal/feature/updates/"
	restartDir = "internal/feature/restart/"
	outside    = "step taken outside its owner"
)

func TestUpdateStepsKeepToTheirOwners(t *testing.T) {
	checkAuthority(t, []authorityCase{
		{updatesDir + "check.go", "", `func helper(u *Engine, h Host){u.control.PrepareCheck(facts{h, &u.task}, false)}`, outside},
		{updatesDir + "check.go", "", `func helper(u *Engine){u.control.ReleaseCheck(nil)}`, outside},
		{updatesDir + "check.go", "", `func helper(h Host){h.Worker(nil, nil)(feature.Work{})}`, outside},
		{updatesDir + "install.go", "", `func helper(u *Engine){f := u.control.ApplyInstall; _ = f}`, outside},
		{updatesDir + "install.go", "", `func (i installHost) Settled(){i.h.Updates().control.ReleaseInstall(nil, nil)}`, outside},
		{updatesDir + "install.go", "", `func (i installHost) Reset(){_, _ = i.h.Snapshot()}`, outside},
		{updatesDir + "install.go", "", `func (v *install) begin(){_, _ = v.manager.StageOnExit(nil, v.transaction, nil)}`, outside},
		{updatesDir + "install.go", "", `func (v *install) begin(){_, _ = v.manager.PrepareLocal(nil, "", "", "", nil)}`, outside},
		{updatesDir + "reveal.go", "", `func helper(u *Engine){_, _ = u.backend.revealer.RevealRecovery(nil, "", "")}`, outside},
		{updatesDir + "reveal.go", "", `func helper(u *Engine){_ = u.backend.RecoveryRevealer()}`, outside},
		{updatesDir + "reveal.go", "", `func helper(u *Engine){u.reveals.ApplyReveal(nil, nil)}`, outside},
		{updatesDir + "cancel.go", "", `func helper(u *Engine){u.control.RequestInstallCancel(nil, "")}`, outside},
		{updatesDir + "cancel.go", "", `func helper(v *cancel){v.install.LockProgress()()}`, outside},
		{updatesDir + "cancel.go", "", `func helper(u *Engine){_, _ = u.control.Running()}`, outside},
		{updatesDir + "confirm.go", "", `func helper(v *Confirmation){_ = v.manager.Healthy}`, outside},
		{updatesDir + "confirm.go", "", `func helper(v *Confirmation){_ = v.scope.Bind}`, outside},
		{updatesDir + "engine.go", "", `func helper(b *Backend){_ = b.checker}`, outside},
		{restartDir + "restart.go", "", `func helper(v *restart){_ = v.plan.authority.service.Launch}`, outside},
		{restartDir + "restart.go", "", `func helper(v *restart){v.h.Checkpoint("")}`, outside},
		{restartDir + "close.go", "", `func helper(c *Controller){c.authority.native.RequestQuit()}`, outside},
		{restartDir + "controller.go", "", `func helper(c *Controller){c.authority = nil}`, outside},
	})
}

func TestUpdateControllersCannotBeCopiedReplacedOrShared(t *testing.T) {
	const copied = "controller copied or replaced"
	checkAuthority(t, []authorityCase{
		{updatesDir + "engine.go", "", `func helper(u, other *Engine){u.control = other.control}`, copied},
		{updatesDir + "engine.go", "", `func helper(u *Engine){f := u.control.Available; _ = f}`, copied},
		{updatesDir + "engine.go", "", `func helper(u *Engine){p := &u.reveals; reset(p)}`, copied},
		{updatesDir + "engine.go", "", `var shared *Engine`, "kept for the whole package"},
		{updatesDir + "engine.go", "", `var send = prepareCheck`, "kept for the whole package"},
		{restartDir + "controller.go", "", `var shared *restart`, "kept for the whole package"},
		{updatesDir + "engine.go", "type Backend struct {", "type Backend struct {\n\tOwner any", "authority exposes a field"},
		{restartDir + "controller.go", "type Authority struct {", "type Authority struct {\n\tOwner any", "authority exposes a field"},
	})
}

func TestUpdateAndRestartAnswersHoldPlainValues(t *testing.T) {
	const leaks = "summary leaks authority"
	checkAuthority(t, []authorityCase{
		{updatesDir + "summary.go", "type Summary struct {", "type Summary struct {\n\tValues map[string]string", leaks},
		{updatesDir + "summary.go", "type Summary struct {", "type Summary struct {\n\tRun func()", leaks},
		{restartDir + "restart.go", "type Summary struct {", "type Summary struct {\n\tEnvironment []string", leaks},
		{restartDir + "controller.go", "type Status struct {", "type Status struct {\n\tPlan *restart", leaks},
		{restartDir + "controller.go", "func (c *Controller) Pending() bool {", "func (c *Controller) Pending() bool { c.generation++;", "query changes what it describes"},
		{restartDir + "controller.go", "func (c *Controller) Pending() bool {", "func (c *Controller) Pending() bool { c.current = nil;", "query changes what it describes"},
		{updatesDir + "engine.go", "func (u *Engine) InstallRunning() bool {", "func (u *Engine) InstallRunning() bool { u.State = State{};", "query changes what it describes"},
		{updatesDir + "engine.go", "func (u *Engine) InstallRunning() bool {", "func (u *Engine) InstallRunning() bool { u.task.Stop();", "query starts something"},
	})
}

func TestUpdateWorkSettlesAsItsCommandDeclares(t *testing.T) {
	const settles = "work changes how a cancellation settles"
	checkAuthority(t, []authorityCase{
		{updatesDir + "check.go", `work("check-update", false,`, `work("check-update", true,`, settles},
		{updatesDir + "install.go", `work("install-update", true,`, `work("install-update", false,`, settles},
		{updatesDir + "reveal.go", `work("reveal-recovery", true,`, `work("reveal-recovery", policy(),`, settles},
		{"internal/app/feature_work.go", "if w.Settles {", "if !w.Settles {", "work settles differently"},
		{"internal/app/feature_work.go", "taskResources{}, policy,", "taskResources{}, cmdkernel.DiscardCanceledRead,", "work settles differently"},
	})
}

func TestUpdateWindowActsOnlyForTheFrameThatDrewIt(t *testing.T) {
	const outlives = "control outlives the window"
	for _, old := range []string{"h.Closing() || ", "!u.State.open || ", "u.scene(h.Run()) != v.Scene || ", ", run, u.State.session", " || scene != v.Scene", " || key != p.keys[kind]", " || token != v.Token", " || u.Token(h.Run()) != v.Token"} {
		checkAuthority(t, []authorityCase{{updatesDir + "view.go", old, "", outlives}})
	}
}

func TestApplicationDrivesUpdatesAndRestartsOnlyInTheirLifecycle(t *testing.T) {
	const driven, copied, manager = "controller driven outside its lifecycle", "controller copied or replaced", "manager used by the application"
	var cases []authorityCase
	for body, want := range map[string]string{
		`func view(){a.updates.StartChecking(a.updatesHost())}`:             driven,
		`func restorePanels(){a.updates.Confirm(a.updatesHost())}`:          driven,
		`func helper(){a.updates.StopConfirming()}`:                         driven,
		`func helper(){a.updates.CheckDue(a.updatesHost())}`:                driven,
		`func helper(){a.restarts.Allow(nil)}`:                              driven,
		`func helper(){a.restarts.HandedOver()}`:                            driven,
		`func restorePanels(){a.restarts.Shutdown()}`:                       driven,
		`func helper(){f := a.restarts.Shutdown; _ = f}`:                    copied,
		`func helper(b *App){a.updates = b.updates}`:                        copied,
		`func helper(){p := &a.restarts; _ = p}`:                            copied,
		`func (h restartHost) again(){p := &h.a.restarts; _ = p}`:           copied,
		`func helper(){_, _ = a.updates.Manager().Install(ctx, tx, nil)}`:   manager,
		`func helper(manager *Manager){manager.Prepare(ctx, "", nil)}`:      manager,
		`func helper(){_ = a.updates.Manager().Capture}`:                    manager,
		`func helper(manager *Manager){_, _ = manager.StageOnExit(ctx, t)}`: outside,
		`func helper(){_, _ = a.updates.Manager().Healthy(ctx, tx, "")}`:    outside,
		`func view(){a.prepareApplicationClose()}`:                          outside,
		`func view(){_ = a.finishWorkspaceStartup}`:                         outside,
		`func restorePanels(){a.confirmUpdate()}`:                           outside,
		`func restorePanels(){_, _ = a.captureUpdateStateFiles()}`:          outside,
		`func workspaceSnapshot(){a.initRestart()}`:                         outside,
		`var wait = awaitRestartStartup`:                                    outside,
		`func helper(){_ = appexec.WaitForRestartParent}`:                   outside,
		`func helper(){_ = scope.Bind}`:                                     "scope bound by the application",
		`func helper(){awaitRestartStartup()}`:                              outside,
		`func helper(){_ = nativeRestartRuntime{}}`:                         outside,
		`func helper(){mygo.App.Relaunch()}`:                                outside,
		`func helper(){mygo.App.OnQuit(nil)}`:                               outside,
		`func helper(v restart.Runtime){v.RequestQuit()}`:                   outside,
		`func helper(){_ = updates.NewBackend(nil, nil)}`:                   outside,
		`func helper(){_ = restart.NewAuthority(nil, nil)}`:                 outside,
		`func (h restartHost) Prepare(){_ = &restartTask{}}`:                outside,
		`type Projection struct{ Backend *updates.Backend }`:                "authority held by the application",
		`type Projection map[string]*updates.Confirmation`:                  "authority held by the application",
		`type Projection struct{ Build func() *restart.Authority }`:         "authority held by the application",
		`type Alias = selfupdate.Scope`:                                     "authority held by the application",
		`var shared selfupdate.RecoveryLocation`:                            "authority held by the application",
	} {
		cases = append(cases, authorityCase{"internal/app/restart_pages.go", "", body, want})
	}
	checkAuthority(t, cases)
}

func TestUpdateAndProcessPackagesReachOnlyTheirOwners(t *testing.T) {
	for source, want := range map[string]string{
		`import exec "xggit/internal/updateexec"; type Projection struct{ Candidates []exec.Candidate }`: "package renamed",
		`import "xggit/internal/updateexec"; type Projection struct{ Checker updateexec.Checker }`:       "authority held by the application",
		`import "xggit/internal/updateexec"; func helper() updateexec.Checker { return nil }`:            "update execution used outside its owners",
		`import "xggit/internal/updatecontrol"; type Alias = updatecontrol.Install`:                      "update control used outside its feature",
		`import store "xggit/internal/selfupdate"; type Projection struct{ Scope store.Scope }`:          "package renamed",
		`import process "xggit/internal/appexec"; var shared process.Service`:                            "package renamed",
		`import "xggit/internal/appexec"; type Projection struct{ Plan appexec.Plan }`:                   "authority held by the application",
	} {
		if issues := scanUpdateControl(t, "internal/app", "view.go", source); !strings.Contains(issues, want) {
			t.Fatal("restricted package reached the application", source, issues)
		}
	}
	for _, dir := range []string{"internal/updatesui", "internal/feature/about"} {
		if issues := scanUpdateControl(t, dir, "view.go", `import "xggit/internal/updatecontrol"; var _ updatecontrol.Result`); !strings.Contains(issues, "update control used outside its feature") {
			t.Fatal("another package reached update control", dir, issues)
		}
	}
}

func TestStartingWaitsForTheProcessThatWasRestarted(t *testing.T) {
	const early = "restart parent barrier must precede every application store"
	for body, want := range map[string]string{
		`func Run(){awaitRestartStartup();a.loadWorkspace()}`:                          "",
		`func Run(){a.loadWorkspace();awaitRestartStartup()}`:                          early,
		`func Run(){a.loadCatalog()}`:                                                  early,
		`func Run(){awaitRestartStartup();win.OnClosed(func(){a.actions.Close(ctx)})}`: "restart receipt store closes before native handoff",
	} {
		issues := scanUpdateControl(t, "internal/app", "app.go", body)
		if want == "" && strings.Contains(issues, "restart") || !strings.Contains(issues, want) {
			t.Fatal("startup order was not kept", body, issues)
		}
	}
}
