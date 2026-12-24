package commandaudit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const updateControlPackage = "xggit/internal/updatecontrol"

// Types from these packages can start, publish or install an update.
// reservedPackageNames keeps the names that rules read as text for the packages
// they mean. Another package of that name would pass for the kernel.
func reservedPackageNames(root string) ([]string, error) {
	var issues []string
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(file string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".go") {
			return err
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		for _, own := range []string{kernelPackage, executionPackage, updateControlPackage} {
			name := path.Base(own)
			if strings.TrimSuffix(parsed.Name.Name, "_test") == name && "xggit/"+path.Dir(rel) != own {
				issues = append(issues, "package takes the reviewed name "+name+": "+rel)
			}
			for _, imp := range parsed.Imports {
				if imp.Name != nil && imp.Name.Name == name && literal(imp.Path) != own {
					issues = append(issues, "import takes the reviewed name "+name+": "+rel)
				}
			}
		}
		return nil
	})
	return issues, err
}

var updateAuthorityPackages = []string{"xggit/internal/selfupdate", "xggit/internal/updateexec", updateControlPackage}

func updateAuthorityType(name string) bool {
	return slices.Contains([]string{"Scope", "RecoveryLocation", "Native", "Checker", "Candidate", "Revealer"}, name) || updateControlAuthority(name)
}

func updateControlAuthority(name string) bool {
	return slices.Contains([]string{"Backend", "BackendFacts", "Check", "Controller", "Facts", "Host", "Install", "InstallFacts", "InstallHost", "Offer", "Reveal", "RevealController", "RevealFacts", "RevealHost", "Run", "Settlement"}, name)
}

// updateAdapter lists what each method connecting an update controller to the
// application may reach.
func updateAdapter(key, capability string) bool {
	const shared, install, recovery = "internal/app/update_commands.go:", "internal/app/update_install_commands.go:", "internal/app/update_recovery_commands.go:"
	allowed := map[string][]string{
		shared + "*updateBackend.UpdateChecker":    {"updateBackend", "UpdateChecker", "Checker", "checker"},
		shared + "*updateBackend.RecoveryRevealer": {"updateBackend", "RecoveryRevealer", "Revealer", "revealer"},
		shared + "updateHost.Closing":              {"updateHost"},
		shared + "updateHost.ProjectionToken":      {"updateHost"},
		shared + "updateHost.Manager":              {"updateHost"},
		shared + "updateHost.Transaction":          {"updateHost"},
		shared + "updateHost.Job":                  {"updateHost"},
		shared + "updateHost.Backend":              {"updateHost", "Backend", "backend"},
		shared + "updateHost.Workspace":            {"updateHost"},
		shared + "updateRun[F, R].Live":            {"updateRun"},
		shared + "updateRun[F, R].Commit":          {"updateRun"},
		shared + "updateRun[F, R].Report":          {"updateRun"},
		shared + "updateRun[F, R].Fail":            {"updateRun"},
		shared + "updateCheckHost.Start":           {"updateCheckHost", "updateHost", "updateRun", "updateCheckTaskGuard", "Run"},
		shared + "updateCheckHost.Recorded":        {"updateCheckHost"},
		shared + "updateCheckHost.Failed":          {"updateCheckHost"},
		install + "updateInstallAdmission.Live":    {"updateInstallAdmission"},
		install + "updateInstallAdmission.Commit":  {"updateInstallAdmission", "updateInstallValid"},
		install + "updateInstallAdmission.Report":  {"updateInstallAdmission"},
		install + "updateInstallAdmission.Fail":    {"updateInstallAdmission"},
		install + "updateInstallHost.Checkpoint":   {"updateInstallHost"},
		install + "updateInstallHost.Snapshot":     {"updateInstallHost", "captureUpdateStateFiles"},
		install + "updateInstallHost.Start":        {"updateInstallHost", "updateHost", "updateRun", "updateInstallTaskGuard", "Run"},
		install + "updateInstallHost.Settled":      {"updateInstallHost", "Settlement"},
		recovery + "updateRevealHost.Start":        {"updateRevealHost", "updateHost", "updateRun", "updateRecoveryTaskGuard", "Run"},
	}
	return slices.Contains(allowed[key], capability)
}

// updateAdapterEmbeds lists the only adapters built on another one.
func updateAdapterEmbeds(owner, embedded string) bool {
	return map[string]string{
		"internal/app/update_commands.go:updateCheckHost":                "updateHost",
		"internal/app/update_commands.go:updateRun":                      "updateHost",
		"internal/app/update_install_commands.go:updateInstallHost":      "updateHost",
		"internal/app/update_install_commands.go:updateInstallAdmission": "updateInstallHost",
		"internal/app/update_recovery_commands.go:updateRevealHost":      "updateHost",
	}[owner] == embedded
}

// updateTransactionScheduler names the tasks whose returned outcome settles
// them even after cancellation.
func updateTransactionScheduler(key string) bool {
	return key == "internal/app/update_install_commands.go:updateInstallHost.Start" || key == "internal/app/update_recovery_commands.go:updateRevealHost.Start"
}

// updateStepOwner keeps each controller step with the one function that
// performs it.
func updateStepOwner(key, capability string) bool {
	const app = "internal/app/"
	owner, limited := map[string]string{
		"PrepareCheck":            app + "update_commands.go:*App.resolveUpdateCheck",
		"ValidCheck":              app + "update_commands.go:*App.updateCheckValid",
		"ApplyCheck":              app + "update_commands.go:*App.applyUpdateCheck",
		"RequestCheckCancel":      app + "update_cancel_commands.go:*App.applyUpdateCancelRequest",
		"ReleaseCheck":            app + "auxiliary_commands.go:*App.newAuxiliaryExecution",
		"PrepareReveal":           app + "update_recovery_commands.go:*App.resolveUpdateRecovery",
		"ValidReveal":             app + "update_recovery_commands.go:*App.updateRecoveryValid",
		"ApplyReveal":             app + "update_recovery_commands.go:*App.applyUpdateRecovery",
		"ReleaseReveal":           app + "auxiliary_commands.go:*App.newAuxiliaryExecution",
		"PrepareInstall":          app + "update_install_commands.go:*App.resolveUpdateInstall",
		"ValidInstall":            app + "update_install_commands.go:*App.updateInstallValid",
		"ApplyInstall":            app + "update_install_commands.go:*App.applyUpdateInstall",
		"CurrentInstall":          app + "update_cancel_commands.go:*App.prepareUpdateCancelTarget",
		"LockProgress":            app + "update_cancel_commands.go:*App.lockUpdateCancellation",
		"RequestInstallCancel":    app + "update_cancel_commands.go:*App.applyUpdateCancelRequest",
		"ReleaseInstall":          app + "auxiliary_commands.go:*App.newAuxiliaryExecution",
		"updateInstallHost":       app + "update_install_commands.go:*App.applyUpdateInstall",
		"updateInstallAdmission":  app + "update_install_commands.go:*App.applyUpdateInstall",
		"updateCheckHost":         app + "update_commands.go:*App.applyUpdateCheck",
		"updateRevealHost":        app + "update_recovery_commands.go:*App.applyUpdateRecovery",
		"checker":                 app + "updates.go:*App.initUpdates",
		"revealer":                app + "updates.go:*App.initUpdates",
		"captureUpdateStateFiles": app + "updates.go:*App.captureUpdateStateFiles",
		// Only the listed adapters or updatecontrol itself use these.
		"updateRun":        "",
		"UpdateChecker":    "",
		"RecoveryRevealer": "",
		"CaptureRecovery":  "",
		"RevealRecovery":   "",
		"PrepareLocal":     "",
		"StageOnExit":      "",
	}[capability]
	return !limited || key == owner
}

// updateControlUse allows the application's controller fields only as the
// receiver of a call. Private fields do not stop a copy or a replacement. The
// application holds the update manager but never installs with it.
func updateControlUse(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	receivers := map[*ast.SelectorExpr]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if method, ok := call.Fun.(*ast.SelectorExpr); ok {
				if field, ok := method.X.(*ast.SelectorExpr); ok {
					receivers[field] = true
				}
			}
		}
		return true
	})
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.SelectorExpr:
			if updateControlField(v.Sel.Name) && !receivers[v] {
				r.Violations = append(r.Violations, "update control copied or replaced: "+rel)
			}
			if field, ok := v.X.(*ast.SelectorExpr); ok && field.Sel.Name == "manager" && (v.Sel.Name == "Install" || v.Sel.Name == "Prepare") {
				r.Violations = append(r.Violations, "update manager installs outside update control: "+rel)
			}
		case *ast.KeyValueExpr:
			if key, ok := v.Key.(*ast.Ident); ok && updateControlField(key.Name) {
				r.Violations = append(r.Violations, "update control copied or replaced: "+rel)
			}
		}
		return true
	})
}

func updateControlField(name string) bool { return name == "checkControl" || name == "revealControl" }

// updateControlSource keeps update decisions apart from UI and the command
// kernel, and installation inside its one worker. The package boundary only
// protects state whose fields stay private, and receipts must stay plain values.
func updateControlSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/updatecontrol/") {
		return
	}
	issue := func(reason string) {
		r.Violations = append(r.Violations, "update control "+reason+": "+rel)
	}
	for _, imp := range file.Imports {
		if imp.Name != nil || !slices.Contains([]string{"context", "errors", "fmt", "sync", "sync/atomic", "time", "xggit/internal/selfupdate", "xggit/internal/updateexec"}, literal(imp.Path)) {
			issue("imports authority")
		}
	}
	permitted := map[string][]string{
		"context":    {"Canceled", "Context", "WithTimeout"},
		"sync":       {"Mutex"},
		"atomic":     {"Int64"},
		"time":       {"Minute", "Second"},
		"selfupdate": {"InstallOutcome", "Manager", "Metadata", "RecoveryMetadata", "Scope", "StateFile", "Transaction", "ValidVersion"},
		"updateexec": {"Candidate", "Checker", "CheckInfo", "Revealer", "RevealResult", "Summary"},
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		if gen.Tok == token.VAR {
			issue("keeps package state")
		}
		for _, spec := range gen.Specs {
			t, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			value := slices.Contains([]string{"Fact", "InstallFact", "Result", "RevealFact"}, t.Name.Name)
			st, ok := t.Type.(*ast.StructType)
			if !ok {
				if _, contract := t.Type.(*ast.InterfaceType); value || !contract {
					issue("hides state behind " + t.Name.Name)
				}
				continue
			}
			for _, field := range st.Fields.List {
				if value {
					id, ok := field.Type.(*ast.Ident)
					if !ok || !slices.Contains([]string{"string", "bool", "int", "int64", "uint64"}, id.Name) {
						issue("receipt shares authority " + t.Name.Name)
					}
					continue
				}
				if len(field.Names) == 0 {
					issue("embeds state in " + t.Name.Name)
				}
				for _, name := range field.Names {
					if name.IsExported() {
						issue("exports state " + t.Name.Name + "." + name.Name)
					}
				}
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.GoStmt:
			issue("starts its own goroutine")
		case *ast.SelectorExpr:
			if pkg, ok := v.X.(*ast.Ident); ok {
				if names, limited := permitted[pkg.Name]; limited && !slices.Contains(names, v.Sel.Name) {
					issue("uses " + pkg.Name + "." + v.Sel.Name)
				}
			}
			if slices.Contains([]string{"Backup", "Close", "Healthy", "Recover", "RecoveryScript"}, v.Sel.Name) {
				issue("calls " + v.Sel.Name)
			}
		}
		return true
	})
	// Each task reaches only its own half of the shared backend, from the steps
	// that need it. Declarations outside functions own none of it.
	for _, decl := range file.Decls {
		owner := ""
		if fn, ok := decl.(*ast.FuncDecl); ok {
			owner = rel + ":" + fn.Name.Name
			if fn.Recv != nil {
				owner = rel + ":" + nodePublicationText(fn.Recv.List[0].Type) + "." + fn.Name.Name
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "runInstall" && owner != updateInstallWorker && owner != "internal/updatecontrol/install.go:*Controller.ApplyInstall" {
				issue("calls runInstall outside its step")
			}
			if v, ok := n.(*ast.SelectorExpr); ok {
				if owner == "internal/updatecontrol/install.go:*progress.values" && updateProgressCounter(v) {
					return true
				}
				if owners := updateCapabilitySteps[v.Sel.Name]; owners != nil && !slices.Contains(owners, owner) {
					issue("calls " + v.Sel.Name + " outside its step")
				}
			}
			return true
		})
	}
}

// updateProgressCounter recognizes the atomic numbers, which are loaded by the
// same name as the journal.
func updateProgressCounter(v *ast.SelectorExpr) bool {
	field, ok := v.X.(*ast.SelectorExpr)
	return ok && v.Sel.Name == "Load" && (field.Sel.Name == "downloaded" || field.Sel.Name == "total")
}

// updateInstallWorker is the only function that may replace the application.
const updateInstallWorker = "internal/updatecontrol/install.go:runInstall"

var updateCapabilitySteps = map[string][]string{
	"UpdateChecker":    {"internal/updatecontrol/check.go:*Controller.PrepareCheck", "internal/updatecontrol/check.go:*Controller.ApplyCheck"},
	"RecoveryRevealer": {"internal/updatecontrol/reveal.go:*RevealController.PrepareReveal", "internal/updatecontrol/reveal.go:*RevealController.ApplyReveal"},
	"CaptureRecovery":  {"internal/updatecontrol/reveal.go:*RevealController.ApplyReveal"},
	"RevealRecovery":   {"internal/updatecontrol/reveal.go:*RevealController.ApplyReveal"},
	"capability":       {"internal/updatecontrol/check.go:*Controller.installableOffer", updateInstallWorker},
	"Install":          {updateInstallWorker},
	"Prepare":          {updateInstallWorker},
	"PrepareLocal":     {updateInstallWorker},
	"StageOnExit":      {updateInstallWorker},
	"Load":             {updateInstallWorker},
}
