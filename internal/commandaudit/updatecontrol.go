package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

const updateControlPackage = "xggit/internal/updatecontrol"

// Types from these packages can start, publish or install an update.
var updateAuthorityPackages = []string{"xggit/internal/selfupdate", "xggit/internal/updateexec", updateControlPackage}

func updateAuthorityType(name string) bool {
	return slices.Contains([]string{"Scope", "RecoveryLocation", "Native", "Checker", "Candidate", "Revealer"}, name) || updateControlAuthority(name)
}

func updateControlAuthority(name string) bool {
	return slices.Contains([]string{"Controller", "Check", "Offer", "Facts", "Host", "Run", "Backend"}, name)
}

// updateCheckAdapter lists what each method connecting the check controller to
// the application may reach.
func updateCheckAdapter(rel, name, capability string) bool {
	if rel != "internal/app/update_commands.go" {
		return false
	}
	allowed := map[string][]string{
		"*updateBackend.UpdateChecker": {"updateBackend", "UpdateChecker", "Checker", "checker"},
		"updateHost.Closing":           {"updateHost"},
		"updateHost.ProjectionToken":   {"updateHost"},
		"updateHost.Manager":           {"updateHost"},
		"updateHost.Job":               {"updateHost"},
		"updateHost.Backend":           {"updateHost", "Backend", "backend"},
		"updateCheckHost.Start":        {"updateCheckHost", "updateCheckRun", "Run"},
		"updateCheckHost.Recorded":     {"updateCheckHost"},
		"updateCheckHost.Failed":       {"updateCheckHost"},
		"updateCheckRun.Live":          {"updateCheckRun"},
		"updateCheckRun.Commit":        {"updateCheckRun", "updateCheckTaskGuard"},
		"updateCheckRun.Report":        {"updateCheckRun"},
		"updateCheckRun.Fail":          {"updateCheckRun"},
	}
	return slices.Contains(allowed[name], capability)
}

// updateOfferOwner keeps installing and retiring an offer with the one
// installation step that needs it.
func updateOfferOwner(rel, name, capability string) bool {
	owner, limited := map[string]string{
		"InstallableOffer":  "*App.resolveUpdateInstall",
		"HoldsOffer":        "*App.updateInstallValid",
		"InstallCapability": "*App.applyUpdateInstall",
		"RejectLocalOffer":  "*App.finishUpdateInstall",
		"RetireOffer":       "*App.installUpdateSettlement",
	}[capability]
	return !limited || rel == "internal/app/update_install_commands.go" && name == owner
}

// updateControlUse allows the application's controller field only as the
// receiver of a call. Private fields do not stop a copy or a replacement.
func updateControlUse(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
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
			if v.Sel.Name == "checkControl" && !receivers[v] {
				r.Violations = append(r.Violations, "update check control copied or replaced: "+rel)
			}
		case *ast.KeyValueExpr:
			if key, ok := v.Key.(*ast.Ident); ok && key.Name == "checkControl" {
				r.Violations = append(r.Violations, "update check control copied or replaced: "+rel)
			}
		}
		return true
	})
}

// updateControlSource keeps check decisions apart from installation, UI and the
// command kernel. The package boundary only protects state whose fields stay
// private, and receipts must stay plain values.
func updateControlSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/updatecontrol/") {
		return
	}
	issue := func(reason string) {
		r.Violations = append(r.Violations, "update check control "+reason+": "+rel)
	}
	for _, imp := range file.Imports {
		if imp.Name != nil || !slices.Contains([]string{"context", "fmt", "time", "xggit/internal/selfupdate", "xggit/internal/updateexec"}, literal(imp.Path)) {
			issue("imports authority")
		}
	}
	permitted := map[string][]string{
		"context":    {"Context", "WithTimeout"},
		"time":       {"Second"},
		"selfupdate": {"Manager", "Metadata", "Scope", "ValidVersion"},
		"updateexec": {"Candidate", "Checker", "CheckInfo", "Summary"},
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
			value := t.Name.Name == "Fact" || t.Name.Name == "Result"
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
					if !ok || !slices.Contains([]string{"string", "bool", "uint64"}, id.Name) {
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
			if slices.Contains([]string{"Backup", "CaptureRecovery", "Close", "Healthy", "Install", "Load", "Prepare", "PrepareLocal", "Recover", "RecoveryScript", "RevealRecovery", "StageOnExit"}, v.Sel.Name) {
				issue("calls " + v.Sel.Name)
			}
		}
		return true
	})
}
