package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// Markdown is the first complete renderer domain. These constraints apply to
// every file in its packages, including helpers and future nested packages;
// refreshing a review cannot grant new authority to a UI dependency or API.
func markdownUISource(r *Report, rel string, file *ast.File) {
	view := strings.HasPrefix(rel, "internal/markdownui/")
	model := strings.HasPrefix(rel, "internal/markdownview/")
	host := rel == "internal/app/markdown_host.go"
	if !view && !model && !host {
		return
	}
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
		allowed := []string{"slices"}
		if view {
			allowed = []string{"fmt", "strings", "sync", "time", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/markdown", "github.com/egoist/mygo/ui/markdown/parser", "xggit/internal/markdownview", "xggit/internal/previewresource", "xggit/internal/viewui"}
		}
		if !host && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			r.Violations = append(r.Violations, "Markdown UI imports authority: "+rel+":"+path)
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		key := rel + ":"
		if fn != nil {
			key += fn.Name.Name
		}
		if !host {
			if global, ok := decl.(*ast.GenDecl); ok && global.Tok == token.VAR {
				r.Violations = append(r.Violations, "Markdown UI retains global authority: "+key)
			}
			if fn != nil {
				if fn.Name.IsExported() {
					contracts := map[string][2][]string{
						"New":    {{"Values", "[]Heading", "[]CodeBlock"}, {"Snapshot"}},
						"Values": {{}, {"Values"}}, "HeadingCount": {{}, {"int"}},
						"Heading": {{"int"}, {"Heading", "bool"}}, "CodeBlock": {{"int"}, {"CodeBlock", "bool"}},
					}
					if view {
						contracts = map[string][2][]string{
							"New":             {{"string", "previewresource.Client", "*DiagramBudget"}, {"*Runtime"}},
							"Outline":         {{"*ui.Context", "markdownview.Snapshot", "Style"}, {"Report"}},
							"Document":        {{"*ui.Context", "markdownview.Snapshot", "Style"}, {"Report"}},
							"ReleaseDiagrams": {{}, {}},
							"CopyCompleted":   {{"int", "string"}, {}},
							"SnapshotReading": {{}, {"string", "markdownview.Reading", "bool"}},
						}
					}
					contract, known := contracts[fn.Name.Name]
					for index, fields := range []*ast.FieldList{fn.Type.Params, fn.Type.Results} {
						var got []string
						if fields != nil {
							for _, field := range fields.List {
								text := nodePublicationText(field.Type)
								for alias, path := range aliases {
									canonical := map[string]string{"github.com/egoist/mygo/ui": "ui", "xggit/internal/markdownview": "markdownview", "xggit/internal/previewresource": "previewresource"}[path]
									if canonical != "" {
										text = strings.ReplaceAll(text, alias+".", canonical+".")
									}
								}
								count := max(1, len(field.Names))
								for range count {
									got = append(got, text)
								}
							}
						}
						if !known || !slices.Equal(got, contract[index]) {
							r.Violations = append(r.Violations, "Markdown API contract permits hidden authority: "+key)
						}
					}
				}
				ast.Inspect(fn.Type, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && id.Name == "error" {
						r.Violations = append(r.Violations, "Markdown API receives behavioral error carrier: "+key)
					}
					if typ, ok := n.(*ast.FuncType); ok && typ != fn.Type {
						r.Violations = append(r.Violations, "Markdown UI receives callback authority: "+key)
					}
					if view {
						switch n.(type) {
						case *ast.ArrayType, *ast.MapType:
							r.Violations = append(r.Violations, "Markdown UI accepts shared container: "+key)
						}
					}
					if model {
						switch n.(type) {
						case *ast.StarExpr, *ast.MapType:
							r.Violations = append(r.Violations, "Markdown projection exposes writable reference: "+key)
						case *ast.ArrayType:
							if fn.Name.Name != "New" {
								r.Violations = append(r.Violations, "Markdown projection returns shared container: "+key)
							}
						}
					}
					return true
				})
				if fn.Name.IsExported() {
					known := []string{"New", "Values", "HeadingCount", "Heading", "CodeBlock"}
					if view {
						known = []string{"New", "Outline", "Document", "CopyCompleted", "ReleaseDiagrams", "SnapshotReading"}
					}
					if !slices.Contains(known, fn.Name.Name) {
						r.Violations = append(r.Violations, "Markdown UI adds unbounded API: "+key)
					}
				}
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.ChanType:
					// The sole component-owned signal is closed when a visible
					// diagram retires. It carries no values or application handle.
					valid := false
					if view && fn != nil && fn.Name.Name == "scheduleDiagrams" {
						ast.Inspect(fn.Body, func(n ast.Node) bool {
							if assign, ok := n.(*ast.AssignStmt); ok && nodePublicationText(assign) == "state.hidden = make(chan struct{})" {
								call := assign.Rhs[0].(*ast.CallExpr)
								valid = valid || call.Args[0] == x
							}
							return !valid
						})
					}
					if gen, ok := decl.(*ast.GenDecl); ok && len(gen.Specs) == 1 {
						if spec, ok := gen.Specs[0].(*ast.TypeSpec); ok && spec.Name.Name == "diagramPreview" {
							if fields, ok := spec.Type.(*ast.StructType); ok {
								for _, f := range fields.Fields.List {
									if f.Type == x && len(f.Names) == 1 && f.Names[0].Name == "hidden" && nodePublicationText(x) == "chan struct{}" {
										valid = true
									}
								}
							}
						}
					}
					if !valid {
						r.Violations = append(r.Violations, "Markdown UI hides authority carrier: "+key)
					}
				case *ast.InterfaceType:
					r.Violations = append(r.Violations, "Markdown UI hides authority carrier: "+key)
				case *ast.Ident:
					if slices.Contains([]string{"any", "App", "page", "session", "Store", "Repo", "Binding", "Renderer", "Lifetime"}, x.Name) {
						r.Violations = append(r.Violations, "Markdown UI retains business owner: "+key)
					}
				case *ast.TypeSpec:
					if model {
						if fields, ok := x.Type.(*ast.StructType); ok {
							for _, field := range fields.Fields.List {
								allowed := slices.Contains([]string{"string", "int", "bool", "uint64", "float32", "Owner", "Reading", "Labels"}, nodePublicationText(field.Type))
								if x.Name.Name == "Snapshot" && len(field.Names) == 1 {
									allowed = field.Names[0].Name == "values" && nodePublicationText(field.Type) == "Values" || field.Names[0].Name == "headings" && nodePublicationText(field.Type) == "[]Heading" || field.Names[0].Name == "blocks" && nodePublicationText(field.Type) == "[]CodeBlock"
								}
								if !allowed {
									r.Violations = append(r.Violations, "Markdown projection field leaks writable container: "+key)
								}
							}
						}
					}
					if x.Assign.IsValid() {
						r.Violations = append(r.Violations, "Markdown UI aliases authority: "+key)
					}
					if _, ok := x.Type.(*ast.FuncType); ok {
						r.Violations = append(r.Violations, "Markdown UI aliases callback authority: "+key)
					}
				case *ast.Field:
					if _, ok := x.Type.(*ast.FuncType); ok {
						r.Violations = append(r.Violations, "Markdown UI stores callback authority: "+key)
					}
				case *ast.StarExpr:
					if view {
						allowed := slices.Contains([]string{"Runtime", "diagramPreview", "DiagramBudget"}, nodePublicationText(x.X))
						if sel, ok := x.X.(*ast.SelectorExpr); ok {
							if pkg, ok := sel.X.(*ast.Ident); ok {
								path := aliases[pkg.Name]
								allowed = path == "github.com/egoist/mygo/ui" && slices.Contains([]string{"Context", "SVG", "Bitmap"}, sel.Sel.Name) || path == "github.com/egoist/mygo/ui/markdown" && slices.Contains([]string{"Options", "CodeBlockView"}, sel.Sel.Name) || path == "github.com/egoist/mygo/ui/markdown/parser" && sel.Sel.Name == "Document"
							}
						}
						if !allowed {
							r.Violations = append(r.Violations, "Markdown UI retains writable pointer: "+key)
						}
					}
				case *ast.SelectorExpr:
					if view {
						if pkg, ok := x.X.(*ast.Ident); ok && aliases[pkg.Name] == "github.com/egoist/mygo/ui" && !slices.Contains([]string{"Bitmap", "Box", "Button", "InputEvent", "InputKeyDown", "KeyEnter", "KeyUp", "KeyDown", "KeyEscape", "ButtonBase", "Center", "Color", "Column", "Context", "Element", "Icon", "Image", "LeftToRight", "MustParseSVG", "Popover", "RoleButton", "RoleGroup", "Row", "SVG", "Scroll", "ScrollState", "Segmented", "Spacer", "Stretch", "Text"}, x.Sel.Name) {
							r.Violations = append(r.Violations, "Markdown renderer uses unreviewed SDK entry: "+key)
						}
					}
					if view && slices.Contains([]string{"Window", "Application", "WriteClipboard", "WriteClipboardData", "FileImages", "DefaultCodeBlock", "CopyButton", "OpenURL", "Exec", "Run", "ReadFile", "WriteFile", "FileDialog"}, x.Sel.Name) {
						r.Violations = append(r.Violations, "Markdown UI executes outside semantic port: "+key)
					}
				}
				return true
			})
		}
		if model && fn != nil && fn.Name.Name == "New" {
			// Every input container is detached once; callers cannot mutate a
			// projection using an argument retained by its constructor.
			for _, name := range []string{"headings", "blocks"} {
				want := name + ": slices.Clone(" + name + ")"
				if !strings.Contains(nodePublicationText(fn.Body), want) {
					r.Violations = append(r.Violations, "Markdown projection retains constructor container: "+key+":"+name)
				}
			}
		}
		// Apply the resource-worker fence to helpers as well as render entry points.
		if view && fn != nil && fn.Body != nil {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				worker, ok := n.(*ast.GoStmt)
				if !ok {
					return true
				}
				body, ok := worker.Call.Fun.(*ast.FuncLit)
				if !ok {
					r.Violations = append(r.Violations, "Markdown worker hides executor: "+key)
					return false
				}
				selectors := map[*ast.Ident]bool{}
				ast.Inspect(body, func(x ast.Node) bool {
					if s, ok := x.(*ast.SelectorExpr); ok {
						selectors[s.Sel] = true
					}
					return true
				})
				ast.Inspect(body.Body, func(x ast.Node) bool {
					if id, ok := x.(*ast.Ident); ok && !selectors[id] && !slices.Contains([]string{"bitmap", "err", "client", "source", "dark", "hidden", "state", "services", "nil", "true"}, id.Name) {
						r.Violations = append(r.Violations, "Markdown worker captures owner: "+key)
					}
					if call, ok := x.(*ast.CallExpr); ok && !slices.Contains([]string{"client.RenderVisibleDiagram", "client.Active", "state.mu.Lock", "state.mu.Unlock", "err.Error", "services.Invalidate"}, nodePublicationText(call.Fun)) {
						r.Violations = append(r.Violations, "Markdown worker calls authority helper: "+key)
					}
					return true
				})
				return true
			})
		}
		if host && fn != nil && slices.Contains([]string{"markdownTOCButton", "markdownPreview"}, fn.Name.Name) {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					r.Violations = append(r.Violations, "Markdown assembly captures business closure: "+key)
				}
				if call, ok := n.(*ast.CallExpr); ok && !(fn.Name.Name == "markdownPreview" && nodePublicationText(call.Fun) == "a.visibleMarkdown.ReleaseDiagrams") && !slices.Contains([]string{"a.markdownProjection", "a.markdownStyle", "a.consumeMarkdownReport", "a.bindDiagnosticServices", "p.md.Outline", "p.md.Document", "err.Error"}, nodePublicationText(call.Fun)) {
					r.Violations = append(r.Violations, "Markdown assembly constructs UI or executes helper: "+key)
				}
				if write, ok := n.(*ast.AssignStmt); ok && write.Tok != token.DEFINE {
					for _, lhs := range write.Lhs {
						field := nodePublicationText(lhs)
						if field != "a.error" && !(fn.Name.Name == "markdownPreview" && slices.Contains([]string{"a.visibleMarkdown", "a.markdownRendered"}, field)) {
							r.Violations = append(r.Violations, "Markdown assembly writes business state: "+key)
						}
					}
				}
				return true
			})
		}
	}
}
