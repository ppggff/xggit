package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func previewResourceSource(r *Report, rel string, file *ast.File) {
	protocol := strings.HasPrefix(rel, "internal/previewresource/")
	app := application(rel)
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
		if protocol && (!slices.Contains([]string{"context", "errors", "fmt", "io/fs", "time", "net/url", "path", "strings", "github.com/egoist/mygo/ui"}, path) || name == "." || name == "_") {
			r.Violations = append(r.Violations, "resource client imports execution authority: "+rel)
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		key := rel + ":"
		if fn != nil {
			key += fn.Name.Name
		}
		if key == "internal/cmdexec/invocation.go:AdmitAction" {
			// No query, untyped intent or foreign execution may open a resource
			// lifecycle. Check the guard at its implementation as well as its call.
			const want = `{ if execution.IdentityMismatch(requestID, commandID) { return &cmdkernel.Error{Code: "missing_contract", Message: "正式准备返回了其它执行身份"} } if execution == nil || execution.Kernel == nil || execution.Observation || !execution.Typed() { if execution != nil && execution.Kernel != nil { execution.Kernel.Cancel("missing_contract", "missing formal command intent") } return &cmdkernel.Error{Code: "missing_contract", Message: "命令缺少正式执行合同"} } return nil }`
			if fn.Body == nil || strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ") != want {
				r.Violations = append(r.Violations, "resource admission loses typed execution check: "+key)
			}
		}
		if app && rel == "internal/app/markdown_preview.go" {
			ast.Inspect(decl, func(n ast.Node) bool {
				if spec, ok := n.(*ast.TypeSpec); ok && spec.Name.Name == "diagramPreview" {
					want := map[string]string{"mu": "sync.Mutex", "bitmap": "*ui.Bitmap", "err": "error", "done": "bool"}
					shape, ok := spec.Type.(*ast.StructType)
					valid := ok && !spec.Assign.IsValid() && spec.TypeParams == nil && len(shape.Fields.List) == len(want)
					if valid {
						for _, field := range shape.Fields.List {
							if len(field.Names) != 1 || want[field.Names[0].Name] != nodePublicationText(field.Type) {
								valid = false
							}
						}
					}
					if !valid {
						r.Violations = append(r.Violations, "diagram result aliases writable business state: "+key)
					}
				}
				return true
			})
		}
		if protocol {
			if fn != nil {
				parameters := map[string][]string{"NewPipe": {"<-chan struct{}", "<-chan struct{}"}, "Active": {}, "LoadImage": {"string"}, "RenderDiagram": {"string", "bool"}, "RenderVisibleDiagram": {"string", "bool", "<-chan struct{}"}, "request": {"Request", "time.Duration"}, "ResolvePath": {"string", "string"}}
				want, known := parameters[fn.Name.Name]
				var got []string
				if fn.Type.Params != nil {
					for _, field := range fn.Type.Params.List {
						count := len(field.Names)
						if count == 0 {
							count = 1
						}
						for i := 0; i < count; i++ {
							got = append(got, nodePublicationText(field.Type))
						}
					}
				}
				if !known || !slices.Equal(got, want) || fn.Type.TypeParams != nil {
					r.Violations = append(r.Violations, "resource client adds an authority-bearing API: "+key)
				}
				if fn.Recv != nil && (len(fn.Recv.List) != 1 || nodePublicationText(fn.Recv.List[0].Type) != "Client") {
					r.Violations = append(r.Violations, "resource client hides receiver authority: "+key)
				}
			}
			if general, ok := decl.(*ast.GenDecl); ok && general.Tok == token.VAR {
				r.Violations = append(r.Violations, "resource client retains global authority: "+key)
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.InterfaceType, *ast.FuncLit:
					r.Violations = append(r.Violations, "resource client hides callback or interface: "+key)
				case *ast.TypeSpec:
					if !slices.Contains([]string{"Kind", "Response", "Request", "Client"}, v.Name.Name) {
						r.Violations = append(r.Violations, "resource client adds unbounded carrier type: "+key)
					}
					if v.Name.Name == "Kind" && nodePublicationText(v.Type) != "uint8" {
						r.Violations = append(r.Violations, "resource kind hides authority: "+key)
					}
					shapes := map[string]map[string]string{
						"Client":   {"requests": "chan<- Request", "ready": "<-chan struct{}", "done": "<-chan struct{}"},
						"Request":  {"Kind": "Kind", "Destination": "string", "Source": "string", "Dark": "bool", "Deadline": "int64", "Canceled": "<-chan struct{}", "Hidden": "<-chan struct{}", "Reply": "chan<- Response"},
						"Response": {"Bitmap": "*ui.Bitmap", "Error": "string", "Code": "string"},
					}
					if want, ok := shapes[v.Name.Name]; ok {
						fields, ok := v.Type.(*ast.StructType)
						valid := ok && fields.Fields != nil && len(fields.Fields.List) == len(want)
						if valid {
							for _, field := range fields.Fields.List {
								text := nodePublicationText(field.Type)
								for alias, path := range aliases {
									if path == "github.com/egoist/mygo/ui" {
										text = strings.ReplaceAll(text, alias+".", "ui.")
									}
								}
								if len(field.Names) != 1 || want[field.Names[0].Name] != text {
									valid = false
								}
							}
						}
						if !valid {
							r.Violations = append(r.Violations, "resource client carrier hides shared authority: "+key)
						}
					}
				case *ast.Ident:
					if slices.Contains([]string{"any", "App", "page", "session", "prefs", "Repo", "Store", "Binding", "Renderer", "Lifetime"}, v.Name) {
						r.Violations = append(r.Violations, "resource client exposes business authority: "+key)
					}
				case *ast.Field:
					if _, ok := v.Type.(*ast.FuncType); ok {
						r.Violations = append(r.Violations, "resource client carries callback: "+key)
					}
				case *ast.MapType, *ast.ArrayType:
					r.Violations = append(r.Violations, "resource client shares business container: "+key)
				case *ast.StarExpr:
					allowed := false
					if s, ok := v.X.(*ast.SelectorExpr); ok {
						if pkg, ok := s.X.(*ast.Ident); ok {
							allowed = aliases[pkg.Name] == "github.com/egoist/mygo/ui" && s.Sel.Name == "Bitmap"
						}
					}
					if !allowed {
						r.Violations = append(r.Violations, "resource client shares writable authority pointer: "+key)
					}
				}
				return true
			})
		}
		calls := map[ast.Expr]*ast.CallExpr{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				calls[c.Fun] = c
			}
			return true
		})
		ast.Inspect(decl, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := sel.X.(*ast.Ident); ok {
				path := aliases[pkg.Name]
				if path == "xggit/internal/previewexec" && sel.Sel.Name == "New" && (key != "internal/app/markdown_preview.go:installMarkdownRead" || calls[sel] == nil) {
					r.Violations = append(r.Violations, "resource lifetime factory escapes body installer: "+key)
				}
				if path == "xggit/internal/previewresource" && sel.Sel.Name == "NewPipe" && (key != "internal/previewexec/internal/read/scope.go:New" || calls[sel] == nil) {
					r.Violations = append(r.Violations, "resource receiving endpoint escapes execution owner: "+key)
				}
			}
			if app && sel.Sel.Name == "RenderDiagram" && key != "internal/app/markdown_preview.go:mermaidViewWithCopier" {
				r.Violations = append(r.Violations, "resource request escapes component reading: "+key)
			}
			return true
		})
		if app {
			if fn != nil && slices.Contains([]string{"startPreviewResources", "stopPreviewResources", "stopAllPreviewResources"}, fn.Name.Name) {
				allowed := map[string][]string{"startPreviewResources": {"live.Keep", "live.CloseRemoved", "a.sessions.All", "s.pages.All", "s.navigation.All"}, "stopPreviewResources": {"p.previewResources.Close"}, "stopAllPreviewResources": {"lifetime.Close"}}[fn.Name.Name]
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok && !slices.Contains(allowed, nodePublicationText(call.Fun)) {
						r.Violations = append(r.Violations, "resource lifecycle calls unbounded coordinator: "+key)
					}
					if call, ok := n.(*ast.CallExpr); ok && fn.Name.Name == "startPreviewResources" {
						if expected, found := map[string]string{"live.Keep": "live.Keep(p.previewResources)", "live.CloseRemoved": "live.CloseRemoved(a.previewResources)"}[nodePublicationText(call.Fun)]; found && nodePublicationText(call) != expected {
							r.Violations = append(r.Violations, "resource lifecycle uses another page: "+key)
						}
					}
					if write, ok := n.(*ast.AssignStmt); ok {
						for _, lhs := range write.Lhs {
							if _, local := lhs.(*ast.Ident); local && write.Tok == token.DEFINE {
								continue
							}
							if nodePublicationText(lhs) != "a.previewResources" && nodePublicationText(lhs) != "p.previewResources" {
								r.Violations = append(r.Violations, "resource lifecycle writes unrelated business state: "+key)
							}
						}
					}
					return true
				})
			}
			if fn != nil && fn.Name.Name == "executeUICommand" && fn.Body != nil {
				admitted := false
				for _, stmt := range fn.Body.List {
					if guard, ok := stmt.(*ast.IfStmt); ok && aliases["cmdexec"] == executionPackage && guard.Init != nil && nodePublicationText(guard.Init) == "failure := cmdexec.AdmitAction(execution, result.RequestID, req.ID)" && nodePublicationText(guard.Cond) == "failure != nil" && len(guard.Body.List) == 1 && nodePublicationText(guard.Body.List[0]) == "return reject(failure.Code, failure.Message)" && guard.Else == nil {
						admitted = true
					}
					ast.Inspect(stmt, func(n ast.Node) bool {
						if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "startPreviewResources" && !admitted {
							r.Violations = append(r.Violations, "query or unadmitted root starts resource lifecycle: "+key)
						}
						return true
					})
				}
			}
			protected := map[string][]string{
				"installMarkdownRead":     {"internal/app/file_content.go:installFileContent"},
				"installFileIdentity":     {"internal/app/detail_requests.go:setFileIdentity", "internal/app/file_selection_execution.go:commitFileSelection", "internal/app/detail_read_result.go:installDetailResult"},
				"startPreviewResources":   {"internal/app/task_completion.go:completeTask", "internal/app/ui_command_execution.go:executeUICommand"},
				"stopAllPreviewResources": {"internal/app/app.go:Run"},
				"stopPreviewResources":    {"internal/app/markdown_preview.go:installMarkdownRead", "internal/app/page_display.go:installFileIdentity", "internal/app/app.go:clearCommitDetailsState", "internal/app/page_slots.go:retirePage", "internal/app/pages.go:stop", "internal/app/reading_target.go:openPreparedReading"},
				"previewImage":            {"internal/filecontent/reader.go:Read"},
			}
			parents := map[ast.Node]ast.Node{}
			var stack []ast.Node
			ast.Inspect(decl, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				if len(stack) > 0 {
					parents[n] = stack[len(stack)-1]
				}
				stack = append(stack, n)
				return true
			})
			ast.Inspect(decl, func(n ast.Node) bool {
				var name string
				var expr ast.Expr
				switch v := n.(type) {
				case *ast.Ident:
					if fn != nil && fn.Name == v {
						return true
					}
					name, expr = v.Name, v
				case *ast.SelectorExpr:
					name, expr = v.Sel.Name, v
				}
				if allowed, ok := protected[name]; ok {
					// Selector names are also Ident nodes, checked as part of their selector.
					if id, ok := expr.(*ast.Ident); ok {
						for selector := range calls {
							if s, ok := selector.(*ast.SelectorExpr); ok && s.Sel == id {
								return true
							}
						}
					}
					if !slices.Contains(allowed, key) || calls[expr] == nil {
						r.Violations = append(r.Violations, "resource lifecycle escapes concrete owner: "+key+":"+name)
					}
				}
				if field, ok := n.(*ast.SelectorExpr); ok && field.Sel.Name == "previewResources" {
					valid := slices.Contains([]string{"internal/app/markdown_preview.go:installMarkdownRead", "internal/app/markdown_preview.go:stopPreviewResources", "internal/app/markdown_preview.go:startPreviewResources", "internal/app/markdown_preview.go:stopAllPreviewResources"}, key)
					if key == "internal/app/ui_summary_page.go:summarizePagePreview" {
						getter, ok := parents[field].(*ast.SelectorExpr)
						if ok && getter.Sel.Name == "ID" {
							call, ok := parents[getter].(*ast.CallExpr)
							valid = ok && call.Fun == getter && len(call.Args) == 0
						}
					}
					if !valid {
						r.Violations = append(r.Violations, "resource lifetime leaks through owner reference: "+key)
					}
				}
				if kv, ok := n.(*ast.KeyValueExpr); ok && nodePublicationText(kv.Key) == "LoadImage" && (key != "internal/app/markdown_preview.go:installMarkdownRead" || nodePublicationText(kv.Value) != "client.LoadImage") {
					r.Violations = append(r.Violations, "SDK image loader captures execution outside client: "+key)
				}
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						if s, ok := lhs.(*ast.SelectorExpr); ok && s.Sel.Name == "LoadImage" {
							r.Violations = append(r.Violations, "SDK image loader replaced outside client: "+key)
						}
					}
				}
				return true
			})
			if fn != nil && fn.Name.Name == "installMarkdownRead" {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if callback, ok := n.(*ast.FuncLit); ok {
						ast.Inspect(callback.Body, func(x ast.Node) bool {
							if sel, ok := x.(*ast.SelectorExpr); ok && sel.Sel.Name == "New" {
								if pkg, ok := sel.X.(*ast.Ident); ok && aliases[pkg.Name] == "xggit/internal/previewexec" {
									r.Violations = append(r.Violations, "SDK callback constructs resource executor: "+key)
								}
							}
							return true
						})
					}
					return true
				})
			}
			if fn != nil && fn.Name.Name == "mermaidViewWithCopier" {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					worker, ok := n.(*ast.GoStmt)
					if !ok {
						return true
					}
					body, ok := worker.Call.Fun.(*ast.FuncLit)
					if !ok {
						r.Violations = append(r.Violations, "diagram worker hides resource executor: "+key)
						return true
					}
					selectors := map[*ast.Ident]bool{}
					ast.Inspect(body, func(x ast.Node) bool {
						if sel, ok := x.(*ast.SelectorExpr); ok {
							selectors[sel.Sel] = true
						}
						return true
					})
					ast.Inspect(body.Body, func(x ast.Node) bool {
						if id, ok := x.(*ast.Ident); ok && !selectors[id] && !slices.Contains([]string{"bitmap", "err", "client", "source", "dark", "state", "services", "nil", "true"}, id.Name) {
							r.Violations = append(r.Violations, "diagram worker captures unbounded owner: "+key)
						}
						if call, ok := x.(*ast.CallExpr); ok && !slices.Contains([]string{"client.RenderVisibleDiagram", "client.Active", "state.mu.Lock", "state.mu.Unlock", "services.Invalidate"}, nodePublicationText(call.Fun)) {
							r.Violations = append(r.Violations, "diagram worker calls unbounded helper: "+key)
						}
						return true
					})
					return true
				})
			}
		}
	}
}
