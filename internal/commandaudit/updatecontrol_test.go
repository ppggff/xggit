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

func scanUpdateControl(t *testing.T, dir, source string) string {
	t.Helper()
	root := t.TempDir()
	writeSource(t, root, "base.go", fixture)
	path := filepath.Join(root, dir)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "check.go"), []byte("package "+filepath.Base(dir)+"\n"+source), 0o644); err != nil {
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
			issues := scanUpdateControl(t, "internal/updatecontrol", tc.source)
			if tc.want == "" && strings.Contains(issues, "update check control") || !strings.Contains(issues, tc.want) {
				t.Fatal("unexpected check control review", issues)
			}
		})
	}
}

func TestUpdateControlBelongsToApplicationHost(t *testing.T) {
	issues := scanUpdateControl(t, "internal/updatesui", `import "xggit/internal/updatecontrol"; var _ updatecontrol.Result`)
	if !strings.Contains(issues, "update check control used outside the application host") {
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

// Only the listed adapter methods may connect the controller to a task, and
// each reaches no more than it needs.
func TestUpdateCheckAdapterCannotGainAuthority(t *testing.T) {
	for _, body := range []string{
		`func (r updateCheckRun) Retry(){r.a.updates.checkControl.ApplyCheck(h, r.check)}`,
		`func (h updateHost) Reset(){h.a.updates.checkControl.RejectLocalOffer()}`,
		`func (h updateHost) Closing() bool{h.a.updates.checkControl.RejectLocalOffer();return false}`,
		`func (r updateCheckRun) Report(){r.a.updates.checkControl.ApplyCheck(h, r.check)}`,
	} {
		if !strings.Contains(scanAppViolations(t, "update_commands.go", body), "captures update execution authority") {
			t.Fatal("check adapter gained authority", body)
		}
	}
}

func TestOfferInstallationBelongsToItsInstallStep(t *testing.T) {
	const denied = "captures update execution authority"
	for _, tc := range []struct{ file, body string }{
		{"update_commands.go", `func (a *App) resolveUpdateCheck(){_ = o.InstallCapability()}`},
		{"update_cancel_commands.go", `func (a *App) applyUpdateCancelRequest(){a.updates.checkControl.RejectLocalOffer()}`},
		{"update_install_commands.go", `func (a *App) resolveUpdateInstall(){_ = o.InstallCapability()}`},
		{"update_install_commands.go", `func (a *App) applyUpdateInstall(){a.updates.checkControl.RetireOffer(o)}`},
	} {
		if !strings.Contains(scanAppViolations(t, tc.file, tc.body), denied) {
			t.Fatal("offer authority left its install step", tc.body)
		}
	}
	if issues := scanAppViolations(t, "update_install_commands.go", `func (a *App) applyUpdateInstall(){_ = o.InstallCapability()}`); strings.Contains(issues, denied) {
		t.Fatal("installation cannot read its own offer", issues)
	}
}

func TestUpdateControlCannotBeCopiedOrReplaced(t *testing.T) {
	const denied = "update check control copied or replaced"
	for _, body := range []string{
		`func helper(b *App){a.updates.checkControl = b.updates.checkControl}`,
		`func restorePanels(){saved := a.updates.checkControl; _ = saved}`,
		`func view(c *u.Context){p := &a.updates.checkControl; reset(p)}`,
		`func helper(){f := a.updates.checkControl.Available; _ = f}`,
		`func helper(){a.updates = updateState{checkControl: next}}`,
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
	readOnly := []string{"Available", "CheckCancelRequested", "Checked", "Fact", "LocalRejected", "OfferVersion", "Owns", "Scope", "Summary"}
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
	writeSource(t, root, "update_commands.go", fixture+"\nfunc (r updateCheckRun) Report(){}")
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
	for _, key := range []string{"internal/updatecontrol/check.go:*Controller.publish", "internal/app/update_commands.go:updateCheckRun.Report"} {
		if !found[key] {
			t.Fatal("check control function left review", key)
		}
	}
}
