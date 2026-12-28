package commandaudit

import (
	"go/ast"
	"go/token"
	"go/types"
	"xggit/internal/appsource"
)

const cliPackage = "xggit/internal/feature/cli"

var cliWriters = map[string][]string{
	cliPackage + ".SearchReceipt":    {"app/cli_ui_find.go:*App.cliUIFind"},
	cliPackage + ".ShowTicket":       {"app/cli_ui_show.go:*App.cliShow", "app/cli_ui_show.go:*App.applyCLIShow", "app/cli_ui_show.go:*App.revealCLILine", "app/reading_target.go:*App.openPreparedReading"},
	cliPackage + ".Admission":        {"app/cli_marks.go:*App.submitCLIMark"},
	appsource.Path + ".cliUIRuntime": {"app/automation.go:*App.reconcileAutomation"},
	cliPackage + ".ObjectLog":        {"app/automation.go:*App.reconcileAutomation", "app/object_ui.go:*App.submitObject"},
	cliPackage + ".ShowLog":          {"app/cli_ui_show.go:*App.cliShow"},
	cliPackage + ".ReferenceBook":    {"app/automation.go:*App.reconcileAutomation"},
	cliPackage + ".State":            {"app/automation.go:*App.reconcileAutomation", "app/automation.go:*App.syncCLIUsage", "app/cli_commands.go:cliHost.Coordinate"},
	cliPackage + ".Revision":         {"app/ui_command_types.go:*App.observeRevision"},
	// A whole-runtime replacement would also replace the guarded value.
	appsource.Path + ".automationRuntime": {},
	appsource.Path + ".uiCommandRuntime":  {},
}

// A dispatcher or summary table is never copied or borrowed. The only
// permitted references to its package variable are the direct registration
// and its specific call site. The public and internal readers are distinct.
type cliRegistry struct {
	initialize, constructor string
	calls                   map[string]string
}

var cliRegistries = map[string]cliRegistry{
	"observations":     {"app/ui_summaries.go:init", "Register", map[string]string{"Fill": "app/ui_state.go:*App.observeState"}},
	"cliViewSummaries": {"app/automation_routes.go:init", "Register", map[string]string{"Fill": "app/cli_ui_state.go:*App.cliUIState"}},
	"automationRoutes": {"app/automation_routes.go:init", "NewDispatcher", map[string]string{
		"Query": "app/automation.go:*App.queryAutomation", "Read": "app/automation.go:*App.readAutomation",
	}},
	"automationUI": {"app/automation_routes.go:init", "RegisterUI", map[string]string{"Execute": "app/cli_ui.go:*App.executeCLIUI"}},
}

func synchronousCLIUse(stack []ast.Node) bool {
	for _, n := range stack {
		switch n.(type) {
		case *ast.GoStmt, *ast.DeferStmt, *ast.FuncLit:
			return false
		}
	}
	return true
}

// The workspace owns the repository, page and display passes together.
// All remaining summary tables keep their original Fill-only contract.
func summaryRegistry(field string) cliRegistry {
	if field == "workspace" {
		return cliRegistry{"app/ui_summaries.go:init", "RegisterWorkspace", map[string]string{
			"Collect": "app/ui_state.go:*App.observeState", "Display": "app/ui_state.go:*App.observeState",
		}}
	}
	return cliRegistries["observations"]
}

func cliRegistryUse(pkg *appsource.Package, reg cliRegistry, owner string, id *ast.Ident, stack []ast.Node) bool {
	if !synchronousCLIUse(stack) {
		return false
	}
	i := len(stack) - 1
	var target ast.Expr = id
	if id.Name == "observations" {
		if i < 0 {
			return false
		}
		field, ok := stack[i].(*ast.SelectorExpr)
		if !ok || field.X != id {
			return false
		}
		target = field
		reg = summaryRegistry(field.Sel.Name)
		i--
	}
	if i < 0 {
		return false
	}
	if set, ok := stack[i].(*ast.AssignStmt); ok {
		if owner != reg.initialize || set.Tok != token.ASSIGN || len(set.Lhs) != 1 || set.Lhs[0] != target || len(set.Rhs) != 1 {
			return false
		}
		call, ok := set.Rhs[0].(*ast.CallExpr)
		if !ok {
			return false
		}
		fn := checkpointCallee(pkg, call.Fun)
		return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == cliPackage && fn.Name() == reg.constructor
	}
	method, ok := stack[i].(*ast.SelectorExpr)
	if !ok || method.X != target || reg.calls[method.Sel.Name] != owner || i == 0 {
		return false
	}
	call, ok := stack[i-1].(*ast.CallExpr)
	return ok && call.Fun == method
}

func checkCLIIdentifier(pkg *appsource.Package, owner string, id *ast.Ident, stack []ast.Node, issue func(string)) {
	obj := pkg.Info.Uses[id]
	if obj == nil {
		return
	}
	if reg, ok := cliRegistries[id.Name]; ok && obj == pkg.Host.Scope().Lookup(id.Name) {
		if !cliRegistryUse(pkg, reg, owner, id, stack) {
			issue("CLI registry escapes its owner")
		}
		return
	}
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil {
		return
	}
	i := len(stack) - 1
	var expr ast.Expr = id
	if i >= 0 {
		if sel, ok := stack[i].(*ast.SelectorExpr); ok && sel.Sel == id {
			expr = sel
			i--
		}
	}
	if fn.Pkg() == pkg.Host {
		if fn.Name() == "observeRevision" && fn.Signature().Recv() != nil {
			var call *ast.CallExpr
			if i >= 0 {
				call, _ = stack[i].(*ast.CallExpr)
			}
			if owner != "app/ui_state.go:*App.observeState" || call == nil || call.Fun != expr || !synchronousCLIUse(stack) {
				issue("CLI revision outside observation")
			}
		}
		return
	}
	if fn.Pkg().Path() != cliPackage {
		return
	}
	if recv := fn.Signature().Recv(); recv != nil {
		switch typeName(recv.Type()) {
		case cliPackage + ".Workspace", cliPackage + ".Table", cliPackage + ".Dispatcher", cliPackage + ".UIRoutes":
			// Accept only an expression rooted at the actual registered table.
			// The identifier check above enforces the method and owner.
			sel, ok := expr.(*ast.SelectorExpr)
			if ok {
				base := sel.X
				if field, ok := base.(*ast.SelectorExpr); ok {
					base = field.X
				}
				if root, ok := base.(*ast.Ident); ok {
					if _, known := cliRegistries[root.Name]; known && pkg.Info.Uses[root] == pkg.Host.Scope().Lookup(root.Name) {
						return
					}
				}
			}
			issue("unregistered CLI dispatcher")
		}
		return
	}
	switch fn.Name() {
	case "Register", "RegisterWorkspace", "RegisterUI", "NewDispatcher":
		// Only a direct assignment to one of the four package registries
		// may create a dispatcher. Aliases of the package are immaterial.
		if i >= 1 {
			call, ok := stack[i].(*ast.CallExpr)
			set, assignment := stack[i-1].(*ast.AssignStmt)
			if ok && assignment && call.Fun == expr && len(set.Rhs) == 1 && set.Rhs[0] == call && len(set.Lhs) == 1 {
				target := set.Lhs[0]
				fieldName := ""
				if field, ok := target.(*ast.SelectorExpr); ok {
					fieldName = field.Sel.Name
					target = field.X
				}
				if root, ok := target.(*ast.Ident); ok {
					reg, known := cliRegistries[root.Name]
					if root.Name == "observations" {
						reg = summaryRegistry(fieldName)
					}
					if known && reg.initialize == owner && reg.constructor == fn.Name() && pkg.Info.Uses[root] == pkg.Host.Scope().Lookup(root.Name) && synchronousCLIUse(stack) {
						return
					}
				}
			}
		}
		issue("CLI factory outside registration")
	}
}
