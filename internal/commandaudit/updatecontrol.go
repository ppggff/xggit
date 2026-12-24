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
