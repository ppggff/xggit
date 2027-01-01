package commandaudit

import (
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"slices"
)

// Join command declarations to their concrete functions and the package list.
// A definition alone cannot make a command executable.
type registrations struct {
	declarations                                 []featureDeclaration
	functions, bound, ids                        map[string]bool
	availability, state, result, admission, undo map[string]string
}

func newRegistrations() *registrations {
	return &registrations{
		functions: map[string]bool{}, bound: map[string]bool{}, ids: map[string]bool{},
		availability: map[string]string{}, state: map[string]string{}, result: map[string]string{}, admission: map[string]string{}, undo: map[string]string{},
	}
}

func (s *registrations) collect(r *Report, rel string, file *ast.File, fset *token.FileSet) error {
	for _, name := range featureBindings(r, rel, file) {
		if s.bound[name] {
			r.Violations = append(r.Violations, "feature registered twice: "+name)
		}
		s.bound[name] = true
	}
	if !featureExecution(rel) {
		return nil
	}
	for _, d := range file.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Body != nil && len(fn.Body.List) > 0 {
			s.functions[path.Dir(rel)+"."+fn.Name.Name] = true
		}
	}
	collectRegisteredValues(s.availability, rel, file, "AvailabilityID")
	collectRegisteredValues(s.state, rel, file, "StateID")
	collectRegisteredValues(s.result, rel, file, "ResultID")
	collectRegisteredValues(s.admission, rel, file, "Admission")
	collectRegisteredValues(s.undo, rel, file, "Undo")
	for _, c := range featureCommands(r, rel, file, func(p token.Pos) int { return fset.Position(p).Line }) {
		if s.ids[c.ID] {
			return fmt.Errorf("duplicate feature command %s", c.ID)
		}
		s.ids[c.ID] = true
		s.declarations = append(s.declarations, c)
	}
	return nil
}

func (s *registrations) resolve(r *Report) {
	// Include features that only register observations. Their entry point
	// belongs to the package named by the list, just like a command.
	for name := range s.bound {
		if !s.functions["internal/feature/"+name+".Feature"] {
			r.Violations = append(r.Violations, "feature registration lacks an implemented handler: "+name+".Feature")
		}
	}
	for _, d := range s.declarations {
		c := d.Command
		owner := featureName(c.File)
		if !s.bound[owner] || !s.functions[d.implementation] {
			r.Violations = append(r.Violations, "command registration lacks an implemented handler: "+c.ID+":"+owner)
		}
		c.Handler = "feature:" + c.ID
		c.Admission = declaredValue(s.admission, c.File, c.Admission)
		if d.explicitUndo {
			c.Undo = declaredValue(s.undo, c.File, c.Undo)
		} else {
			c.Undo = "none"
		}
		c.Availability = declaredValue(s.availability, c.File, c.Availability)
		c.State = declaredValue(s.state, c.File, c.State)
		c.Result = declaredValue(s.result, c.File, c.Result)
		if c.Availability == "" || c.State == "" || c.Result == "" {
			r.Violations = append(r.Violations, "command registration lacks availability/state/effect/task/recovery contracts: "+c.ID)
		}
		if !slices.Contains([]string{"foreground", "resolved-target", "explicit-or-foreground"}, c.Admission) || !slices.Contains([]string{"none", "favorite", "filter", "condition", "scope", "close-page"}, c.Undo) {
			r.Violations = append(r.Violations, "command registration lacks target/undo contracts: "+c.ID)
		}
		if d.query != (c.State == "observation") || d.query != (c.Result == "observation") {
			r.Violations = append(r.Violations, "query registration disagrees with its lifecycle: "+c.ID)
		}
		if d.query && c.Undo != "none" {
			r.Violations = append(r.Violations, "query registration declares business undo: "+c.ID)
		}
		r.Commands = append(r.Commands, c)
	}
}

func handlerSelector(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "handler" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == "d"
}

func collectRegisteredValues(out map[string]string, rel string, file *ast.File, kind string) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || len(value.Values) != 1 {
				continue
			}
			if text := nodePublicationText(value.Type); value.Type != nil && (text == kind || text == "feature."+kind) {
				text := literal(value.Values[0])
				if name := declaredName(value.Values[0]); name != "" {
					text = sameAs + valueName(rel, name)
				}
				out[valueName(rel, value.Names[0].Name)] = text
			}
		}
	}
}

func registrySource(r *Report, rel string, file *ast.File) {
	commandRouteSource(r, rel, file)
	if featureSupport(rel) {
		parameterRegistration(r, rel, file)
	}
	if !application(rel) {
		return
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if fn.Name.Name == "commandDefinitionInfo" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "ID" {
					r.Violations = append(r.Violations, "registered inverse metadata reclassifies command ID: "+rel)
				}
				return true
			})
		}
		if fn.Name.Name == "executeUICommand" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"readLifecycleCommand", "readingPresentationCommand", "workspaceCommand", "clipboardCommand", "auxiliaryCommand", "undoReplayCommand"}, id.Name) {
					r.Violations = append(r.Violations, "registered admission reintroduces independent command classification: "+id.Name)
				}
				return true
			})
		}
	}
	owned := rel == "internal/app/command_registry.go"
	if !owned {
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "builtinCommandRegistry" {
				r.Violations = append(r.Violations, "registered catalog authority escapes private owner: "+rel)
			}
			return true
		})
		return
	}
	allowedFunctions := []string{"init", "commandBinding", "summary", "mustRegisterCommands", "registerCommands", "cloneCommandDefinition", "commandDefinitionAt", "builtinCommandExists", "commandDefinitions", "commandObservationCount", "commandObservationDefinition", "domainArguments", "findCommand", "commandFormFor", "commandWindows", "commandTargetPolicy", "commandSummaryFor"}
	allowedCalls := append(slices.Clone(allowedFunctions), "buildCommandDefinitions", "buildCommandAvailabilityProfiles", "commandDefinitionInfo", "registeredFeatures", "registerInverses", "registerWorkspace", "checkpointParts", "addStateContracts", "make", "len", "append", "panic")
	for _, imp := range file.Imports {
		if imp.Name != nil || !slices.Contains([]string{"fmt", "reflect", "slices", "strings", "xggit/internal/commandschema", featurePackage}, literal(imp.Path)) {
			r.Violations = append(r.Violations, "registered catalog imports execution authority: "+rel)
		}
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && !slices.Contains(allowedFunctions, fn.Name.Name) {
			r.Violations = append(r.Violations, "registered catalog adds unbounded helper: "+fn.Name.Name)
		}
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			for _, spec := range gen.Specs {
				if value, ok := spec.(*ast.ValueSpec); ok {
					if len(value.Names) != 1 || value.Names[0].Name != "builtinCommandRegistry" {
						r.Violations = append(r.Violations, "registered catalog retains extra global authority: "+rel)
					}
				}
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"App", "session", "readingPrefs", "workspaceRuntime", "Execution"}, id.Name) {
			r.Violations = append(r.Violations, "registered catalog retains writable business owner: "+rel+":"+id.Name)
		}
		if typ, ok := n.(*ast.TypeSpec); ok && typ.Name.Name == "commandSummary" {
			st, ok := typ.Type.(*ast.StructType)
			if !ok {
				r.Violations = append(r.Violations, "registered catalog hides command summary: "+rel)
			} else {
				for _, field := range st.Fields.List {
					if len(field.Names) == 0 || !slices.Contains([]string{"string", "bool", "feature.AvailabilityID"}, nodePublicationText(field.Type)) {
						r.Violations = append(r.Violations, "registered catalog exposes non-scalar summary: "+rel)
					}
				}
			}
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fun := call.Fun
		if indexed, ok := fun.(*ast.IndexExpr); ok {
			fun = indexed.X
		}
		allowed := false
		if id, ok := fun.(*ast.Ident); ok {
			allowed = slices.Contains(allowedCalls, id.Name)
		}
		if sel, ok := fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok {
				allowed = pkg.Name == "commandschema" && (sel.Sel.Name == "BuiltinID" || sel.Sel.Name == "CloneParameters") ||
					pkg.Name == "feature" && slices.Contains([]string{"DescribeRoute", "HandlerFor", "ValidateParameters"}, sel.Sel.Name) || pkg.Name == "inverseRegistry" && sel.Sel.Name == "AcceptsCommand" || pkg.Name == "fmt" && sel.Sel.Name == "Errorf" || pkg.Name == "strings" && sel.Sel.Name == "TrimSpace" || pkg.Name == "slices" && sel.Sel.Name == "Clone"
			}
			allowed = allowed || nodePublicationText(call.Fun) == "d.summary" && len(call.Args) == 0 || nodePublicationText(call.Fun) == "d.Definition.Contract.Clone" && len(call.Args) == 0 || nodePublicationText(call) == "d.contract.publications.BoundTo(d.ID)" || slices.Contains([]string{"Valid", "validate"}, sel.Sel.Name)
		}
		if !allowed {
			r.Violations = append(r.Violations, "registered catalog calls execution or unbounded helper: "+rel)
		}
		return true
	})
}

// Parameter validation keeps the same narrow reflection access it had in the
// catalog. It can inspect field declarations but never construct an executor.
func parameterRegistration(r *Report, rel string, file *ast.File) {
	owner := rel == "internal/feature/parameters.go"
	issue := func(reason string) { r.Violations = append(r.Violations, "parameter registration "+reason+": "+rel) }
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		allowed := fn.Name.Name == "ValidateParameters" || fn.Name.Name == "validateParameters"
		if owner && (!allowed || fn.Recv != nil) {
			issue("adds a helper")
		}
		if !owner && allowed {
			issue("outside its owner")
		}
	}
	if !owner {
		return
	}
	sharedSource(r, rel, file, map[string][]string{
		"fmt": {"Errorf"}, "strings": {"Split", "TrimSpace"},
		"reflect": {"Type", "VisibleFields", "Pointer", "String", "Uint64", "Int", "Bool", "Slice", "Struct"},
	})
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.CallExpr:
			switch nodePublicationText(v.Fun) {
			case "validateParameters", "len", "fmt.Errorf", "reflect.VisibleFields", "strings.Split", "strings.TrimSpace",
				"p.CheckCondition", "p.Conditional", "f.IsExported", "f.Tag.Get", "t.Kind", "t.Elem", "t.Elem().Kind":
			default:
				issue("calls an unreviewed helper")
			}
		case *ast.Ident:
			if slices.Contains([]string{"App", "session", "readingPrefs", "workspaceRuntime", "Execution"}, v.Name) {
				issue("mentions writable business owner")
			}
		}
		return true
	})
}
