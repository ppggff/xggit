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

func TestUpdateControlKeepsStatePrivateAndInstallsOnlyInItsWorker(t *testing.T) {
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
		{`func (c *Controller) f(){_ = c.offer.capability}`, "calls capability outside its step"},
		{`func (c *Controller) f(){_ = x.Install}`, "calls Install outside its step"},
		{`func (c *Check) f(){_, _ = c.manager.Load()}`, "calls Load outside its step"},
		{`func (c *Check) f(){_, _ = c.manager.Prepare(ctx, "", nil)}`, "calls Prepare outside its step"},
		{`func (c *Check) f(){_, _ = c.manager.PrepareLocal(ctx, "", "", "", nil)}`, "calls PrepareLocal outside its step"},
		{`func (c *Check) f(){_ = c.manager.StageOnExit}`, "calls StageOnExit outside its step"},
		{`func (c *Check) f(){_ = runInstall}`, "calls runInstall outside its step"},
		{`func (c *Check) f(){_ = c.manager.Recover}`, "calls Recover"},
		{`func (c *Check) f(){_ = c.manager.Backup}`, "calls Backup"},
		{`func (c *Check) f(){c.manager.Close()}`, "calls Close"},
		{`func (c *Check) f(){_ = c.manager.Healthy}`, "calls Healthy"},
		{`func (c *Check) f(){_ = c.manager.RecoveryScript}`, "calls RecoveryScript"},
		{`import "sync"; func f(){var w sync.WaitGroup; w.Go(work)}`, "uses sync.WaitGroup"},
		{`import "sync/atomic"; type Offer struct{ v atomic.Pointer[int] }`, "uses atomic.Pointer"},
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

func TestUpdateControlBelongsToItsFeature(t *testing.T) {
	issues := scanUpdateControl(t, "internal/updatesui", "view.go", `import "xggit/internal/updatecontrol"; var _ updatecontrol.Result`)
	if !strings.Contains(issues, "update control used outside its feature") {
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

func TestInstallWorkerIsTheOnlyInstaller(t *testing.T) {
	worker := `func runInstall(){_ = o.capability.Install; _ = m.Install; _ = m.StageOnExit; _ = m.Prepare; _ = m.PrepareLocal; _ = m.Load}
func (c *Controller) ApplyInstall(){runInstall()}`
	if issues := scanUpdateControl(t, "internal/updatecontrol", "install.go", worker); strings.Contains(issues, "update control") {
		t.Fatal("installation worker was refused", issues)
	}
	for _, body := range []string{
		`func (c *Controller) ApplyInstall(){_, _ = m.Install(ctx, tx, apply)}`,
		`func (c *Controller) publishInstall(){runInstall()}`,
		`func (v *Install) Port() updateexec.Candidate {return v.offer.capability}`,
		`func (p *progress) values(){_, _ = m.Load()}`,
		`func (p *progress) report(){_ = p.total.Load()}`,
	} {
		if !strings.Contains(scanUpdateControl(t, "internal/updatecontrol", "install.go", body), "outside its step") {
			t.Fatal("installation left its worker", body)
		}
	}
}

// A new exported method must be classified before the application can use it.
func TestUpdateControlMethodsAreClassified(t *testing.T) {
	readOnly := []string{"Available", "CancelRequested", "Canceled", "Checked", "Completed", "Err", "Fact", "LocalRejected", "OfferVersion", "Owns", "Progress", "Scope", "Staged", "Transaction", "TransactionID"}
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
			_, step := updateSteps["internal/feature/updates/"][fn.Name.Name]
			if slices.Contains(readOnly, fn.Name.Name) == step {
				t.Error("check control method needs exactly one classification", fn.Name.Name)
			}
		}
	}
	if found == 0 {
		t.Fatal("check control methods were not found")
	}
}

func TestUpdateControlFunctionsAreInventoried(t *testing.T) {
	root := t.TempDir()
	writeSource(t, root, "view.go", fixture)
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
	for _, key := range []string{"internal/updatecontrol/check.go:*Controller.publish"} {
		if !found[key] {
			t.Fatal("check control function left the inventory", key)
		}
	}
}
