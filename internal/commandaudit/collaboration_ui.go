package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

// Collaboration UI receives detached data; the package cannot acquire the store
// or issue commands. Native controls only append value proposals to its report.
func collaborationUISource(r *Report, rel string, file *ast.File) {
	checkPageCollaborationWrites(r, rel, file)
	if !strings.HasPrefix(rel, "internal/collaborationui/") && !strings.HasPrefix(rel, "internal/collaborationview/") {
		return
	}
	issue := func() { r.Violations = append(r.Violations, "collaboration UI acquires execution authority: "+rel) }
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		valueCloneImport := rel == "internal/collaborationview/model.go" && slices.Contains([]string{"maps", "slices", "math", "reflect", "unicode/utf8"}, literal(imp.Path))
		rowCacheImport := rel == "internal/collaborationui/discussion_list.go" && literal(imp.Path) == "maps"
		dateFormatImport := rel == "internal/collaborationui/todo_metadata.go" && literal(imp.Path) == "time"
		if imp.Name != nil || !valueCloneImport && !rowCacheImport && !dateFormatImport && !slices.Contains([]string{"fmt", "strings", "encoding/json", "xggit/internal/collaborationview", "github.com/egoist/mygo/ui", "xggit/internal/collaboration", "xggit/internal/viewui"}, literal(imp.Path)) {
			issue()
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "time" && sel.Sel.Name != "UnixMilli" {
				issue()
			}
			// Reflection here is only a read-only scalar compatibility check.
			// Do not allow a clone helper to acquire callable/mutable handles.
			if rel == "internal/collaborationview/model.go" {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == "reflect" && !slices.Contains([]string{"Value", "ValueOf", "String", "Float32", "Float64", "Struct", "Pointer", "Slice", "Array", "Map"}, sel.Sel.Name) {
					issue()
				}
				if slices.Contains([]string{"Call", "CallSlice", "Method", "MethodByName", "Interface", "UnsafePointer", "UnsafeAddr", "Set", "SetPointer", "SetString", "SetMapIndex"}, sel.Sel.Name) {
					issue()
				}
			}

			if strings.HasPrefix(rel, "internal/collaborationui/") && nodePublicationText(sel) == "collaboration.Request" {
				issue()
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "collaboration" && !slices.Contains([]string{"Request", "DiscussionPosition", "DiscussionAnchor", "Todo", "Thread", "Comment", "Draft", "Grant", "Entry", "Anchor", "AnchorTag", "TodoComposite", "MaxTodoItems", "MaxTodoItemNote"}, sel.Sel.Name) {
				issue()
			}
		}
		if typ, ok := n.(*ast.TypeSpec); ok && slices.Contains([]string{"InputCapture", "Action", "Input"}, typ.Name.Name) {
			fields := map[string]map[string]string{
				"Action":       {"ID": "string", "Input": "Input"},
				"Input":        {"Kind": "string", "Target": "string", "Title": "string", "Body": "string", "Status": "string", "Source": "string", "ExpectedRevision": "uint64", "Reading": "*collaboration.DiscussionAnchor", "ItemChange": "*collaborationview.ReferenceEdit"},
				"InputCapture": {"Scene": "string", "Title": "string", "Body": "string", "Composing": "bool", "Queued": "bool", "Modified": "bool"},
			}[typ.Name.Name]
			// Both event values live in the checked view package. The widget
			// may only alias those exact declarations, never a request.
			if rel == "internal/collaborationui/view.go" && typ.Name.Name != "InputCapture" && typ.Assign.IsValid() && nodePublicationText(typ.Type) == "collaborationview."+typ.Name.Name {
				return true
			}
			if rel == "internal/collaborationview/actions.go" && typ.Name.Name == "Input" {
				fields["ItemChange"] = "*ReferenceEdit"
			}
			st, ok := typ.Type.(*ast.StructType)
			if !ok || typ.Assign.IsValid() {
				issue()
			} else {
				for _, field := range st.Fields.List {
					if len(field.Names) == 0 {
						issue()
					}
					for _, name := range field.Names {
						want := fields[name.Name]
						if want == "" || nodePublicationText(field.Type) != want {
							issue()
						}
					}
				}
			}
		}
		if field, ok := n.(*ast.Field); ok {
			if _, ok := field.Type.(*ast.FuncType); ok {
				issue()
			}
		}
		return true
	})
}

// Do not reintroduce direct writes to the retired page fields. The new
// discussion.State also has expression and typed ownership checks.
func checkPageCollaborationWrites(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		check := func(expr ast.Expr) {
			if !pageCollaborationWrite(expr) {
				return
			}
			r.Violations = append(r.Violations, "page collaboration state written outside its owner: "+rel)
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					check(lhs)
				}
			case *ast.IncDecStmt:
				check(n.X)
			case *ast.CallExpr:
				if fn, ok := n.Fun.(*ast.Ident); ok && (fn.Name == "delete" || fn.Name == "clear") && len(n.Args) > 0 {
					check(n.Args[0])
				}
			}
			return true
		})
	}
}

func pageCollaborationWrite(expr ast.Expr) bool {
	switch v := expr.(type) {
	case *ast.IndexExpr:
		return pageCollaborationWrite(v.X)
	case *ast.StarExpr:
		return pageCollaborationWrite(v.X)
	case *ast.ParenExpr:
		return pageCollaborationWrite(v.X)
	case *ast.SelectorExpr:
		switch v.Sel.Name {
		case "todo", "legacyTodo", "collaboration", "mountVersion":
			return true
		}
		if parent, ok := v.X.(*ast.SelectorExpr); ok && parent.Sel.Name == "collaboration" {
			return v.Sel.IsExported()
		}
		return pageCollaborationWrite(v.X)
	}
	return false
}
