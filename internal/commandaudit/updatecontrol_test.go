package commandaudit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func scanUpdateControl(t *testing.T, dir, name, source string) string {
	t.Helper()
	root := t.TempDir()
	writeSource(t, root, "base.go", fixture)
	path := filepath.Join(root, dir)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, name), []byte("package "+filepath.Base(dir)+"\n"+source), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(report.Violations, "\n")
}

func TestUpdateControlKeepsStatePrivateAndCannotInstall(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{`import "xggit/internal/app"; var _ app.App`, "imports authority"},
		{`import "github.com/egoist/mygo/ui"; func f(c *ui.Context){}`, "imports authority"},
		{`import x "xggit/internal/updateexec"; type Offer struct{ c x.Candidate }`, "imports authority"},
		{`import "xggit/internal/updateexec"; func f(){_ = updateexec.NewNative("", "")}`, "uses updateexec.NewNative"},
		{`import "xggit/internal/selfupdate"; func f(){_, _ = selfupdate.Open("", "", "", "", "")}`, "uses selfupdate.Open"},
		{`import "xggit/internal/updateexec"; type Offer struct{ Capability updateexec.Candidate }`, "exports state Offer.Capability"},
		{`type state struct{}; type Controller struct{ state }`, "embeds state in Controller"},
		{`type Controller map[string]bool`, "hides state behind Controller"},
		{`type Fact struct{ Offers []string }`, "receipt shares authority Fact"},
		{`type Result struct{ Run func() }`, "receipt shares authority Result"},
		{`type Fact = map[string]string`, "hides state behind Fact"},
		{`var last string`, "keeps package state"},
		{`func f(){go func(){}()}`, "starts its own goroutine"},
		{`import "time"; func f(){time.AfterFunc(time.Second, func(){})}`, "uses time.AfterFunc"},
		{`import "context"; func f(ctx context.Context){context.AfterFunc(ctx, func(){})}`, "uses context.AfterFunc"},
		{`func (c *Controller) f(){_ = c.offer.capability.Install}`, "calls Install"},
		{`func (c *Check) f(){_, _ = c.manager.Load()}`, "calls Load"},
		{`import "xggit/internal/updateexec"; type Offer struct{ capability updateexec.Candidate }; type Fact struct{ Target string }`, ""},
	} {
		t.Run(tc.source, func(t *testing.T) {
			issues := scanUpdateControl(t, "internal/updatecontrol", "check.go", tc.source)
			if tc.want == "" && strings.Contains(issues, "update control") || !strings.Contains(issues, tc.want) {
				t.Fatal("unexpected check control review", issues)
			}
		})
	}
}

func TestUpdateControlBelongsToApplicationHost(t *testing.T) {
	issues := scanUpdateControl(t, "internal/updatesui", "view.go", `import "xggit/internal/updatecontrol"; var _ updatecontrol.Result`)
	if !strings.Contains(issues, "update control used outside the application host") {
		t.Fatal("UI package reached check control", issues)
	}
}

func scanAppViolations(t *testing.T, name, body string) string {
	t.Helper()
	root := t.TempDir()
	writeSource(t, root, name, fixture+"\n"+body)
	report, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(report.Violations, "\n")
}

// Only the listed adapter methods may connect a controller to a task, and each
// reaches no more than it needs.
func TestUpdateAdaptersCannotGainAuthority(t *testing.T) {
	const shared, recovery = "update_commands.go", "update_recovery_commands.go"
	for _, tc := range []struct{ file, body string }{
		{shared, `func (r updateRun[F, R]) Retry(){r.a.updates.checkControl.ApplyCheck(h, v)}`},
		{shared, `func (h updateHost) Reset(){h.a.updates.checkControl.RejectLocalOffer()}`},
		{shared, `func (h updateHost) Closing() bool{h.a.updates.checkControl.RejectLocalOffer();return false}`},
		{shared, `func (r updateRun[F, R]) Report(){r.a.updates.checkControl.ApplyCheck(h, v)}`},
		{shared, `func (a *App) resolveUpdateCheck(){updateCheckHost{h, e, v}.Start(work)}`},
		{shared, `func (a *App) applyUpdateCheck(){_ = updateRun[F, R]{}}`},
		{recovery, `func (h updateRevealHost) Start(){h.a.updates.revealControl.ReleaseReveal(v)}`},
		{recovery, `func (h updateRevealHost) Start(){_ = h.a.updates.backend.revealer}`},
		{recovery, `func (h updateRevealHost) Retry(){_ = updateRun[F, R]{}}`},
		{recovery, `func (a *App) resolveUpdateRecovery(){updateRevealHost{h, e, v}.Start(work)}`},
		{recovery, `func (a *App) resolveUpdateRecovery(){_ = updateRun[F, R]{}}`},
		{recovery, `func (a *App) resolveUpdateRecovery(){_, _ = m.CaptureRecovery(tx)}`},
		{recovery, `func (a *App) applyUpdateRecovery(){a.updates.backend.revealer.RevealRecovery(ctx, "", "")}`},
		{recovery, `func (a *App) applyUpdateRecovery(){_ = a.updates.backend.RecoveryRevealer()}`},
		{shared, `func (a *App) resolveUpdateCheck(){_ = a.updates.backend.checker}`},
		{recovery, `func (a *App) resolveUpdateRecovery(){_ = a.updates.backend.revealer}`},
		{recovery, `func (a *App) resolveUpdateRecovery(){a.updates.backend.UpdateChecker().Check(ctx)}`},
	} {
		if !strings.Contains(scanAppViolations(t, tc.file, tc.body), "captures update execution authority") {
			t.Fatal("update adapter gained authority", tc.body)
		}
	}
}

func TestUpdateControlTypesCannotBeHeldElsewhere(t *testing.T) {
	for _, name := range []string{"control.RevealFacts", "control.RevealHost", "control.RevealController", "updateRun[F, R]", "updateRevealHost"} {
		root := t.TempDir()
		source := strings.Replace(fixture, "package app", "package app\nimport control \"xggit/internal/updatecontrol\"", 1)
		writeSource(t, root, "view.go", source+"\ntype Projection struct{ held "+name+" }")
		report, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(report.Violations) == 0 {
			t.Fatal("application type holds update authority", name)
		}
	}
}

func TestUpdateStepBelongsToOneFunction(t *testing.T) {
	const denied = "captures update execution authority"
	for _, tc := range []struct{ file, body string }{
		{"update_commands.go", `func (a *App) resolveUpdateCheck(){_ = o.InstallCapability()}`},
		{"update_cancel_commands.go", `func (a *App) applyUpdateCancelRequest(){a.updates.checkControl.RejectLocalOffer()}`},
		{"update_commands.go", `func (a *App) applyUpdateCheck(){a.updates.revealControl.ApplyReveal(h, v)}`},
		{"update_commands.go", `func (a *App) applyUpdateCheck(){_, _ = a.updates.checkControl.PrepareCheck(h, false)}`},
		{"update_commands.go", `func (a *App) resolveUpdateCheck(){_ = a.updates.checkControl.ValidCheck(h, v)}`},
		{"update_recovery_commands.go", `func (a *App) applyUpdateRecovery(){_, _ = a.updates.revealControl.PrepareReveal(h)}`},
		{"update_recovery_commands.go", `func (a *App) resolveUpdateRecovery(){_ = a.updates.revealControl.ValidReveal(h, v)}`},
		{"update_recovery_commands.go", `func (a *App) applyUpdateRecovery(){a.updates.checkControl.ApplyCheck(h, v)}`},
		{"update_recovery_commands.go", `func (a *App) updateRecoveryValid(){a.updates.revealControl.ReleaseReveal(v)}`},
		{"update_install_commands.go", `func (a *App) resolveUpdateInstall(){_ = o.InstallCapability()}`},
		{"update_install_commands.go", `func (a *App) applyUpdateInstall(){a.updates.checkControl.RetireOffer(o)}`},
	} {
		if !strings.Contains(scanAppViolations(t, tc.file, tc.body), denied) {
			t.Fatal("update step left its owner", tc.body)
		}
	}
	if issues := scanAppViolations(t, "update_install_commands.go", `func (a *App) applyUpdateInstall(){_ = o.InstallCapability()}`); strings.Contains(issues, denied) {
		t.Fatal("installation cannot read its own offer", issues)
	}
}

// Both tasks share one backend and must not borrow each other's capability.
func TestUpdateTasksKeepToTheirOwnCapability(t *testing.T) {
	for _, tc := range []struct{ file, body, want string }{
		{"check.go", `func f(){_ = b.RecoveryRevealer()}`, "calls RecoveryRevealer outside its step"},
		{"check.go", `func f(){_, _ = m.CaptureRecovery(t)}`, "calls CaptureRecovery outside its step"},
		{"task.go", `func f(){_, _ = r.RevealRecovery(ctx, "", "")}`, "calls RevealRecovery outside its step"},
		{"reveal.go", `func f(){_ = b.UpdateChecker()}`, "calls UpdateChecker outside its step"},
		{"reveal.go", `func showTool(){_, _ = r.RevealRecovery(ctx, "", "")}`, "calls RevealRecovery outside its step"},
		{"reveal.go", `func (c *RevealController) PrepareReveal(){_, _ = r.RevealRecovery(ctx, "", "")}`, "calls RevealRecovery outside its step"},
		{"reveal.go", `func (v *Reveal) Port() updateexec.Revealer {return v.task.backend.RecoveryRevealer()}`, "calls RecoveryRevealer outside its step"},
		{"reveal.go", `func (c *RevealController) ApplyReveal(){_, _ = m.CaptureRecovery(t); _, _ = b.RecoveryRevealer().RevealRecovery(ctx, "", "")}`, ""},
	} {
		issues := scanUpdateControl(t, "internal/updatecontrol", tc.file, tc.body)
		if tc.want == "" && strings.Contains(issues, "update control") || !strings.Contains(issues, tc.want) {
			t.Fatal("unexpected task capability review", tc.file, issues)
		}
	}
}

func TestRevealTaskKeepsSettlementPolicy(t *testing.T) {
	body := `func (h updateRevealHost) Start(){a, e := h.a, h.e; a.runTask(e, a.commands.activeTask, h.slot, "", "reveal-recovery", taskResources{}, settleCanceledTransaction, work)}`
	if issues := scanAppViolations(t, "update_recovery_commands.go", body); issues != "" {
		t.Fatal("reveal task was refused", issues)
	}
	for _, other := range []string{
		strings.Replace(body, "h updateRevealHost", "a *App", 1),
		strings.Replace(body, "Start()", "Retry()", 1),
		`func (h updateRevealHost) Start(){h.a.fileTask(h.slot, "reveal-recovery", work)}`,
		strings.Replace(body, "settleCanceledTransaction", "discardCanceledRead", 1),
	} {
		if scanAppViolations(t, "update_recovery_commands.go", other) == "" {
			t.Fatal("reveal settlement policy was not kept", other)
		}
	}
}

func TestUpdateControlCannotBeCopiedOrReplaced(t *testing.T) {
	const denied = "update control copied or replaced"
	for _, body := range []string{
		`func helper(b *App){a.updates.checkControl = b.updates.checkControl}`,
		`func restorePanels(){saved := a.updates.checkControl; _ = saved}`,
		`func view(c *u.Context){p := &a.updates.checkControl; reset(p)}`,
		`func helper(){f := a.updates.checkControl.Available; _ = f}`,
		`func helper(){a.updates = updateState{checkControl: next}}`,
		`func helper(b *App){a.updates.revealControl = b.updates.revealControl}`,
		`func helper(){p := &a.updates.revealControl; reset(p)}`,
	} {
		if !strings.Contains(scanAppViolations(t, "view.go", body), denied) {
			t.Fatal("check control left its owner", body)
		}
	}
	if issues := scanAppViolations(t, "view.go", `func view(c *u.Context){_, _ = a.updates.checkControl.Available()}`); strings.Contains(issues, "update") {
		t.Fatal("copied summary was refused", issues)
	}
}

// A new exported method must be classified before the application can use it.
func TestUpdateControlMethodsAreClassified(t *testing.T) {
	readOnly := []string{"Available", "CheckCancelRequested", "Checked", "Fact", "LocalRejected", "OfferVersion", "Owns", "Scope", "Summary", "TransactionID"}
	paths, err := filepath.Glob("../updatecontrol/*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !fn.Name.IsExported() {
				continue
			}
			found++
			if slices.Contains(readOnly, fn.Name.Name) == updateWriteCapability(fn.Name.Name) {
				t.Error("check control method needs exactly one classification", fn.Name.Name)
			}
		}
	}
	if found == 0 {
		t.Fatal("check control methods were not found")
	}
}

func TestUpdateControlFunctionsNeedReview(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "update_commands.go", fixture+"\nfunc (r updateRun[F, R]) Report(){}")
	dir := filepath.Join(root, "internal/updatecontrol")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "check.go"), []byte("package updatecontrol\nfunc (c *Controller) publish(){}"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, fn := range report.Functions {
		found[fn.Key] = true
	}
	for _, key := range []string{"internal/updatecontrol/check.go:*Controller.publish", "internal/app/update_commands.go:updateRun[F, R].Report"} {
		if !found[key] {
			t.Fatal("check control function left review", key)
		}
	}
}
