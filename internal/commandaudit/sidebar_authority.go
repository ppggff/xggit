package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

var sidebarPublishers = []string{"resolveSidebarInteraction", "sidebarInteractionGuard", "beginSidebarInteraction", "coordinateSidebar", "applySidebarInteraction"}
var retiredSidebar = []string{"sideAction", "setSidebarClosed", "setSidebarExpanded", "activateSidebarRow", "moveSidebarCursor", "sidebarNavigation", "applyTreeExpansion", "applySidebarDirectory", "resolveTreeExpansion"}

func sidebarExecutionOwner(rel, name string) bool {
	return rel == "internal/app/sidebar_commands.go" && (name == "sidebarOf" || slices.Contains(sidebarPublishers, name)) || rel == "internal/app/command_domain_route.go" && name == "linkSidebar" ||
		rel == "internal/app/sidebar_host.go" && (name == "Navigate" || name == "Expand")
}

// changedValue reports whether expr is owner.With…(…), once or in a chain.
func changedValue(expr ast.Expr, owner string) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	change, ok := call.Fun.(*ast.SelectorExpr)
	return ok && strings.HasPrefix(change.Sel.Name, "With") && (nodePublicationText(change.X) == owner || changedValue(change.X, owner))
}

// newMap reports whether name stands for one thing in fn, a map literal. A
// second binding of any kind, or its address, could make it another map.
func newMap(fn *ast.FuncDecl, name string) bool {
	bound, literal := 0, false
	bind := func(expr ast.Expr) bool {
		id, ok := expr.(*ast.Ident)
		if ok && id.Name == name {
			bound++
			return true
		}
		return false
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			for i, left := range v.Lhs {
				if bind(ast.Unparen(left)) && len(v.Lhs) == len(v.Rhs) {
					if value, ok := v.Rhs[i].(*ast.CompositeLit); ok {
						_, literal = value.Type.(*ast.MapType)
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range v.Names {
				bind(id)
			}
		case *ast.Field:
			for _, id := range v.Names {
				bind(id)
			}
		case *ast.RangeStmt:
			bind(v.Key)
			bind(v.Value)
		case *ast.UnaryExpr:
			if v.Op == token.AND {
				bind(ast.Unparen(v.X))
			}
		}
		return true
	})
	return bound == 1 && literal
}

func sidebarSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			allowedIntent := map[ast.Node]bool{}
			if gen, ok := decl.(*ast.GenDecl); ok {
				for _, spec := range gen.Specs {
					if typ, ok := spec.(*ast.TypeSpec); ok {
						if rel == "internal/app/sidebar_commands.go" && typ.Name.Name == "sidebarInteractionIntent" {
							allowedIntent[typ.Name] = true
						}
					}
				}
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if t, ok := n.(*ast.TypeSpec); ok && (t.Name.Name == "sidebarInteractionSummary" || rel == "internal/feature/sidebar/interaction.go" && t.Name.Name == "InteractionSummary") {
					if st, ok := t.Type.(*ast.StructType); !ok {
						r.Violations = append(r.Violations, "sidebar interaction hides authority: "+rel)
					} else {
						for _, f := range st.Fields.List {
							id, ok := f.Type.(*ast.Ident)
							if !ok || !slices.Contains([]string{"string", "bool", "int"}, id.Name) {
								r.Violations = append(r.Violations, "sidebar interaction exposes shared state: "+rel)
							}
						}
					}
				}
				if id, ok := n.(*ast.Ident); ok && id.Name == "sidebarInteractionIntent" {
					allowed := allowedIntent[id]
					if !allowed {
						r.Violations = append(r.Violations, "declaration retains sidebar authority: "+rel)
					}
				}
				if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(sidebarPublishers, sel.Sel.Name) {
					r.Violations = append(r.Violations, "global captures sidebar publisher: "+rel)
				}
				if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"sortedRefs", "sidebarRefOrder"}, sel.Sel.Name) {
					r.Violations = append(r.Violations, "global captures sidebar reference cache: "+rel)
				}
				return true
			})
			continue
		}
		if fn.Body == nil {
			continue
		}
		name, key := fn.Name.Name, rel+":"+fn.Name.Name
		if rel == "internal/app/page_sidebar_state.go" && name == "detachedSidebarContext" {
			// The only admitted speculative context must clone the page and its
			// durable maps before rebinding the temporary session. A shallow
			// session copy would retain writable authority over the live page.
			expected := "{ p := *s.current() restorePageSidebar(&p, capturePageSidebar(&p)) return sidebarContext(s, &p) }"
			if strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != expected {
				r.Violations = append(r.Violations, "sidebar detached context must clone page and sidebar values: "+key)
			}
		}
		if slices.Contains(retiredSidebar, name) {
			r.Violations = append(r.Violations, "retired sidebar execution declaration: "+key)
		}
		ui := false
		ast.Inspect(fn.Type, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains([]string{"Context", "Menu", "InputEvent"}, sel.Sel.Name) {
				ui = true
			}
			return true
		})
		if slices.Contains(sidebarPublishers, name) && ui {
			r.Violations = append(r.Violations, "sidebar publisher accepts UI: "+key)
		}
		query := rel == "internal/feature/sidebar/cursor.go" && slices.Contains([]string{"EffectiveCursor", "CursorIndex", "RowKey", "KeyMatches"}, name) ||
			rel == "internal/feature/sidebar/observation.go" && (name == "PageState" || name == "DescribeSidebar") ||
			rel == "internal/app/sidebar_commands.go" && slices.Contains([]string{"sideRows", "sidebarEffectiveCursor", "sidebarRowsSnapshot", "cachedSidebarRows", "sidebarContainerRows", "sidebarProjectionToken", "sidebarBinding", "sidebarTokenForRows", "sidebarPageToken", "sidebarPageTokenForRows"}, name) ||
			rel == "internal/app/page_sidebar_state.go" && name == "pageSidebarState" ||
			rel == "internal/app/sidebar_commands.go" && slices.Contains([]string{"sidebarRowKey", "sidebarCursorIndex", "sidebarKeyMatches"}, name)
		if name == "sidebarRowsSnapshot" && fn.Type.Results != nil {
			ast.Inspect(fn.Type.Results, func(n ast.Node) bool {
				if star, ok := n.(*ast.StarExpr); ok {
					if id, ok := star.X.(*ast.Ident); ok && id.Name == "session" {
						r.Violations = append(r.Violations, "sidebar projection returns session authority: "+key)
					}
				}
				return true
			})
		}
		cacheReads := map[*ast.SelectorExpr]bool{}
		ast.Inspect(fn, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "sidebarInteractionIntent" && (!sidebarExecutionOwner(rel, name) || ui) {
				r.Violations = append(r.Violations, "UI/helper/restore holds sidebar intent: "+key)
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if sel.Sel.Name == "sortedRefs" && !cacheReads[sel] ||
					sel.Sel.Name == "sidebarRefOrder" && !(rel == "internal/app/sidebar_order.go" && name == "sortedRefs") {
					r.Violations = append(r.Violations, "sidebar reference cache escapes the Core row builder: "+key)
				}
				if sel.Sel.Name == "buildSidebarRows" && !(rel == "internal/app/sidebar_commands.go" && (name == "cachedSidebarRows" || name == "sidebarContainerRows")) {
					r.Violations = append(r.Violations, "helper captures sidebar row builder: "+key)
				}
				if slices.Contains(sidebarPublishers, sel.Sel.Name) && (!sidebarExecutionOwner(rel, name) || ui) {
					r.Violations = append(r.Violations, "UI/helper/restore captures sidebar publisher: "+key)
				}
				if slices.Contains(retiredSidebar, sel.Sel.Name) {
					r.Violations = append(r.Violations, "retired sidebar execution call: "+key)
				}
				if query && slices.Contains([]string{"ExecuteUICommand", "executeUICommand", "invokeCommand", "userOperation", "checkpoint", "save", "persistPrefs", "writePreferenceData", "historyOwnerGuard", "repositoryHost", "favoritesHost", "searchRecordsHost", "sidebarHost", "bindingForTask", "taskNamed", "runTask", "ReadFile", "WriteFile"}, sel.Sel.Name) {
					r.Violations = append(r.Violations, "sidebar query performs execution: "+key)
				}
			}
			if made, ok := n.(*ast.CompositeLit); ok && query {
				if id, ok := made.Type.(*ast.Ident); ok && slices.Contains([]string{"repositoryHost", "favoritesHost", "searchRecordsHost", "sidebarHost"}, id.Name) {
					r.Violations = append(r.Violations, "sidebar query performs execution: "+key)
				}
			}
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "buildSidebarRows" {
					owner := rel == "internal/app/sidebar_commands.go" && (name == "cachedSidebarRows" || name == "sidebarContainerRows")
					expected := "view"
					if name == "sidebarContainerRows" {
						expected = "expanded"
					}
					copyArg := false
					if len(call.Args) == 2 && nodePublicationText(call.Args[1]) == "a.sortedRefs(s)" {
						if addr, ok := call.Args[0].(*ast.UnaryExpr); ok {
							if id, ok := addr.X.(*ast.Ident); ok && id.Name == expected {
								copyArg = true
							}
						}
					}
					if !owner || !copyArg || ui {
						r.Violations = append(r.Violations, "sidebar row builder borrows live owner: "+key)
					} else if sorted, ok := call.Args[1].(*ast.CallExpr); ok {
						if read, ok := sorted.Fun.(*ast.SelectorExpr); ok {
							cacheReads[read] = true
						}
					}
				}
			}
			if query {
				safeWrite := func(left ast.Expr) bool {
					if index, ok := left.(*ast.IndexExpr); ok {
						id, ok := index.X.(*ast.Ident)
						return ok && newMap(fn, id.Name)
					}
					if sel, ok := left.(*ast.SelectorExpr); ok {
						if base, ok := sel.X.(*ast.Ident); ok && base.Name == "value" && sel.Sel.Name == "ClosedCount" {
							return true
						}
						return false
					}
					_, plain := left.(*ast.Ident)
					return plain
				}
				if inc, ok := n.(*ast.IncDecStmt); ok && !safeWrite(inc.X) {
					r.Violations = append(r.Violations, "sidebar query increments owner state: "+key)
				}
				if assign, ok := n.(*ast.AssignStmt); ok {
					for i, left := range assign.Lhs {
						if _, index := left.(*ast.IndexExpr); index && !safeWrite(left) {
							r.Violations = append(r.Violations, "sidebar query indexes writable owner: "+key)
						}
						if id, ok := left.(*ast.Ident); ok && (name == "cachedSidebarRows" || name == "sidebarContainerRows") && (id.Name == "view" || id.Name == "expanded") && len(assign.Rhs) == 1 {
							if nodePublicationText(assign.Rhs[0]) != "detachedSidebarContext(s)" {
								r.Violations = append(r.Violations, "sidebar query borrows owner pointer: "+key)
							}
						}
						if sel, ok := left.(*ast.SelectorExpr); ok {
							base := nodePublicationText(sel.X)
							allowed := slices.Contains([]string{"view.current()", "expanded.current()"}, base) && sel.Sel.Name == "sidebar" || base == "value" && slices.Contains([]string{"Cursor", "Filtered", "VisibleRows", "ClosedCount", "ExpansionKey"}, sel.Sel.Name)
							cache := name == "cachedSidebarRows" && base == "s.current()" && sel.Sel.Name == "sidebarRowsProjection"
							if !allowed && !cache {
								r.Violations = append(r.Violations, "sidebar query writes business owner: "+key)
							}
							if allowed && base != "value" && (len(assign.Lhs) != len(assign.Rhs) || !changedValue(assign.Rhs[i], nodePublicationText(left)) && !(name == "sidebarContainerRows" && base == "expanded.current()" && nodePublicationText(assign.Rhs[i]) == "expanded.current().sidebar.OpeningAll(rows, view.Collapsed)")) {
								r.Violations = append(r.Violations, "sidebar query replaces its detached state with another: "+key)
							}
						}
					}
				}
			}
			if name == "sidebar" {
				if index, ok := n.(*ast.IndexExpr); ok {
					if sel, ok := index.X.(*ast.SelectorExpr); ok && sel.Sel.Name == "sidebarRows" {
						r.Violations = append(r.Violations, "mounted sidebar frame indexes mutable model rows: "+key)
					}
				}
			}
			if name == "applyUICommand" {
				if clause, ok := n.(*ast.CaseClause); ok {
					for _, expr := range clause.List {
						if slices.Contains([]string{"sidebar.navigate", "tree.expand"}, literal(expr)) {
							r.Violations = append(r.Violations, "sidebar reenters retired dispatcher: "+key)
						}
					}
				}
			}
			return true
		})
	}
}
