package commandaudit

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/token"
	"slices"
)

func auxiliaryPublicationSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	calls := map[*ast.SelectorExpr]*ast.CallExpr{}
	ast.Inspect(file, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				calls[sel] = call
			}
		}
		return true
	})
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"publishAuxiliary", "coordinatePanelClose"}, sel.Sel.Name) {
			call := calls[sel]
			valid := call != nil && len(call.Args) == 2
			if valid {
				root, ok := call.Args[0].(*ast.Ident)
				valid = ok && root.Name != "nil"
				if target, ok := call.Args[0].(*ast.SelectorExpr); ok {
					valid = rel == "internal/app/command_sequence_execution.go" && target.Sel.Name == "execution"
				}
			}
			if !valid {
				r.Violations = append(r.Violations, "auxiliary publication omits explicit execution or captures publisher: "+rel)
			}
		}
		return true
	})
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !slices.Contains([]string{"publishAuxiliary", "coordinatePanelClose"}, fn.Name.Name) {
			continue
		}
		if rel != "internal/app/auxiliary_commands.go" || fn.Type.Params == nil || len(fn.Type.Params.List) != 2 || nodePublicationText(fn.Type.Params.List[0].Type) != "*cmdexec.Execution" {
			r.Violations = append(r.Violations, "auxiliary publication loses typed execution: "+rel)
		}
		if fn.Name.Name == "publishAuxiliary" && !auxiliaryRootGuard(fn.Body) {
			r.Violations = append(r.Violations, "auxiliary publication lacks admission guard before callbacks: "+rel)
		}
		allowed := []string{"a.resolvePanelClose", "a.publishAuxiliary", "e.Fail", "err.Error"}
		if fn.Name.Name == "publishAuxiliary" {
			allowed = []string{"fmt.Errorf", "e.Kernel.Running", "applyStep", "v.validate", "v.persist", "e.Kernel.RequireEffects", "e.Kernel.CommitGuard", "e.Kernel.CommitRelated", "v.swap", "a.uiStateToken"}
		}
		guardedSwap := map[*ast.CallExpr]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch nodePublicationText(call.Fun) {
			case "e.Kernel.CommitGuard":
				if len(call.Args) != 4 {
					return true
				}
			case "e.Kernel.CommitRelated":
				if len(call.Args) != 5 || nodePublicationText(call.Args[0]) != "v.source" {
					r.Violations = append(r.Violations, "auxiliary publication lacks the prepared source: "+rel)
					return true
				}
			default:
				return true
			}
			if body, ok := call.Args[len(call.Args)-1].(*ast.FuncLit); ok {
				ast.Inspect(body, func(x ast.Node) bool {
					if c, ok := x.(*ast.CallExpr); ok && nodePublicationText(c.Fun) == "v.swap" {
						guardedSwap[c] = true
					}
					return true
				})
			}
			return true
		})
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Ident:
				if slices.Contains([]string{"active", "activeTask", "taskExecutor", "taskBinding", "taskSourceID"}, x.Name) {
					r.Violations = append(r.Violations, "auxiliary publication borrows ambient execution: "+rel)
				}
			case *ast.CallExpr:
				name := nodePublicationText(x.Fun)
				if name == "a.resolvePanelClose" && (len(x.Args) != 2 || nodePublicationText(x.Args[1]) != "true" || nodePublicationText(x.Args[0]) != "panels.CloseRequest{Panel: panel}") {
					r.Violations = append(r.Violations, "auxiliary publication loses the admitted panel source: "+rel)
				}
				if !slices.Contains(allowed, name) {
					r.Violations = append(r.Violations, "auxiliary publication calls unbounded helper: "+rel+":"+name)
				}
				if name == "v.swap" && !guardedSwap[x] {
					r.Violations = append(r.Violations, "auxiliary publication swaps outside formal commit: "+rel)
				}
			case *ast.AssignStmt:
				for _, lhs := range x.Lhs {
					if _, ok := lhs.(*ast.Ident); !ok {
						r.Violations = append(r.Violations, "auxiliary publication writes state outside formal commit: "+rel)
					}
				}
			case *ast.IncDecStmt:
				r.Violations = append(r.Violations, "auxiliary publication writes state outside formal commit: "+rel)
			}
			return true
		})
	}
}

func auxiliaryRootGuard(body *ast.BlockStmt) bool {
	if body == nil || len(body.List) == 0 {
		return false
	}
	guard, ok := body.List[0].(*ast.IfStmt)
	if !ok || guard.Init != nil || guard.Else != nil || len(guard.Body.List) != 1 {
		return false
	}
	ret, ok := guard.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	call, ok := ret.Results[0].(*ast.CallExpr)
	if !ok || nodePublicationText(call.Fun) != "fmt.Errorf" || len(call.Args) != 1 {
		return false
	}
	if _, ok := call.Args[0].(*ast.BasicLit); !ok {
		return false
	}
	terms := map[string]bool{}
	var collect func(ast.Expr)
	collect = func(expr ast.Expr) {
		if p, ok := expr.(*ast.ParenExpr); ok {
			collect(p.X)
			return
		}
		if b, ok := expr.(*ast.BinaryExpr); ok && b.Op == token.LOR {
			collect(b.X)
			collect(b.Y)
			return
		}
		terms[nodePublicationText(expr)] = true
	}
	collect(guard.Cond)
	for _, required := range []string{"e == nil", "e.Kernel == nil", "v == nil", "a.closing", "!e.Kernel.Running()", "e.Result.RequestID != e.Kernel.Result.ExecutionID", "e.Result.CommandID != e.Kernel.Result.CommandID"} {
		if !terms[required] {
			return false
		}
	}
	return true
}

func nodePublicationText(node ast.Node) string {
	var buf bytes.Buffer
	if err := format.Node(&buf, token.NewFileSet(), node); err != nil {
		return ""
	}
	return buf.String()
}
