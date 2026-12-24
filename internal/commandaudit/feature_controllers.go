package commandaudit

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// controllerRule says what the application may do with something a feature
// owns. Methods named in neither list are refused.
type controllerRule struct {
	asks   []string            // methods that only answer
	steps  map[string][]string // methods that act, with the functions that may use them
	keeper string              // the function that hands it to its feature; without one it may be passed on
}

var controllerRules = map[string]controllerRule{
	updatesFeature + ".Engine": {
		asks: []string{"Manager", "Task", "RevealTask", "InstallRunning", "Token", "TaskToken", "AvailableVersion", "Offers", "LatestCheck", "Confirming", "Panel", "Summary", "Unavailable"},
		steps: map[string][]string{
			"Start":         {"updates_pages.go:*App.initUpdates"},
			"Load":          {"updates_pages.go:*App.initUpdates"},
			"StartChecking": {"app.go:Run"},
			"Reschedule":    {"reading.go:*App.syncReadingSettings"},
			"WatchInbox":    {"external_host.go:*App.startExternalMonitor"},
			"Confirm":       {"updates_pages.go:*App.confirmUpdate"},
			"Confirmed":     {"updates_pages.go:*App.confirmUpdate"},
			"Stop":          {"app.go:Run"},
		},
		keeper: "updates_pages.go:updatesHost.Updates",
	},
	restartFeature + ".Controller": {
		asks: []string{"Pending", "Token", "Status", "Unavailable"},
		steps: map[string][]string{
			"Allow":      {"native_process_host.go:*App.initRestart"},
			"Refuse":     {"native_process_host.go:*App.initRestart"},
			"Closable":   {"restart_pages.go:*App.prepareApplicationClose"},
			"Saved":      {"restart_pages.go:*App.prepareApplicationClose"},
			"Shutdown":   {"app.go:Run"},
			"HandedOver": {"app.go:Run"},
			"Survives":   {"ui_command_execution.go:*App.cancelUICommands"},
		},
		keeper: "restart_pages.go:restartHost.Restarts",
	},
	// The application opens and closes the manager. What it installs and
	// restores is up to the two features.
	"xggit/internal/selfupdate.Manager": {asks: []string{"Close", "Load", "Metadata"}},
}

// checkFeatureControllers judges by type, so that another name for the
// application or for a controller does not get around it.
func checkFeatureControllers(r *Report, packages []*appsource.Package) {
	for _, pkg := range packages {
		if pkg.Path != "xggit/internal/app" {
			continue
		}
		for _, file := range pkg.Files {
			rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
			for _, decl := range file.Decls {
				owner := ""
				if fn, ok := decl.(*ast.FuncDecl); ok {
					owner = strings.TrimPrefix(rel, "internal/app/") + ":" + FunctionName(pkg.FileSet, fn)
				}
				issue := func(what string) {
					r.Violations = append(r.Violations, "feature controller "+what+": "+rel+":"+owner)
				}
				ast.PreorderStack(decl, nil, func(n ast.Node, stack []ast.Node) bool {
					expr, ok := n.(ast.Expr)
					if !ok {
						return true
					}
					if sel, ok := expr.(*ast.SelectorExpr); ok {
						if s := pkg.Info.Selections[sel]; s != nil && s.Kind() != types.FieldVal {
							rule, limited := controllerRules[typeName(s.Obj().(*types.Func).Signature().Recv().Type())]
							if limited && !slices.Contains(rule.asks, sel.Sel.Name) && !slices.Contains(rule.steps[sel.Sel.Name], owner) {
								issue("driven outside its lifecycle by " + sel.Sel.Name)
							}
						}
					}
					rule := controllerRules[typeName(pkg.Info.TypeOf(expr))]
					if rule.keeper != "" && pkg.Info.Types[expr].IsValue() && rule.keeper != owner && !usedInPlace(pkg.Info, expr, stack) {
						issue("copied, replaced or shared")
					}
					return true
				})
			}
		}
	}
}

// typeName names the type of a value or of what it points to.
func typeName(t types.Type) string {
	if t == nil {
		return ""
	}
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		t = p.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return ""
	}
	return named.Obj().Pkg().Path() + "." + named.Obj().Name()
}

// usedInPlace reports a value whose field is read or whose method is called.
func usedInPlace(info *types.Info, expr ast.Expr, stack []ast.Node) bool {
	sel, ok := stack[len(stack)-1].(*ast.SelectorExpr)
	if !ok {
		_, ok = stack[len(stack)-1].(*ast.ParenExpr)
		return ok
	}
	if s := info.Selections[sel]; s == nil || s.Kind() == types.FieldVal {
		return s != nil
	}
	call, ok := stack[len(stack)-2].(*ast.CallExpr)
	return ok && call.Fun == ast.Expr(sel)
}
