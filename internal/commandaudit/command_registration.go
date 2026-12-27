package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// Concrete handler symbols must be consumed by the actual preparation/query
// dispatcher. A metadata-only enum entry cannot make a new command executable.
func collectRegisteredHandlers(out map[string]bool, file *ast.File) {
	coordinators := map[string]*ast.FuncDecl{}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			coordinators[fn.Name.Name] = fn
		}
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "buildFormalCommandRoutes" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if _, ok := lit.Type.(*ast.MapType); !ok {
				return true
			}
			for _, element := range lit.Elts {
				kv, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				key, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				if registeredRouteExpression(kv.Value, coordinators) {
					out[key.Name] = true
				}
			}
			return false
		})
	}
}
func registeredRouteExpression(expr ast.Expr, coordinators map[string]*ast.FuncDecl) bool {
	return registeredRouteExpressionSeen(expr, coordinators, map[string]bool{})
}
func registeredRouteExpressionSeen(expr ast.Expr, coordinators map[string]*ast.FuncDecl, seen map[string]bool) bool {
	if call, ok := expr.(*ast.CallExpr); ok {
		name, ok := call.Fun.(*ast.Ident)
		if !ok {
			return false
		}
		if len(call.Args) == 0 && !seen[name.Name] {
			if factory := coordinators[name.Name]; factory != nil && factory.Body != nil && len(factory.Body.List) == 1 {
				if ret, ok := factory.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
					seen[name.Name] = true
					return registeredRouteExpressionSeen(ret.Results[0], coordinators, seen)
				}
			}
		}
		if !slices.Contains([]string{"typedCommandRoute", "argumentCommandRoute"}, name.Name) || len(call.Args) != 6 {
			return false
		}
		supported := false
		if id, ok := call.Args[0].(*ast.Ident); ok && id.Name != "nil" {
			supported = true
		}
		if c, ok := call.Args[0].(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "commandIDs" && len(c.Args) > 0 && !c.Ellipsis.IsValid() {
				supported = true
				for _, arg := range c.Args {
					if literal(arg) == "" {
						supported = false
					}
				}
			}
		}
		results, ok := call.Args[1].(*ast.CompositeLit)
		if !supported || !ok || len(results.Elts) == 0 {
			return false
		}
		for i, prefix := range []string{"resolve", "new", "apply"} {
			sel, ok := call.Args[i+2].(*ast.SelectorExpr)
			if !ok || !strings.HasPrefix(sel.Sel.Name, prefix) {
				return false
			}
		}
		if id, ok := call.Args[5].(*ast.Ident); ok && id.Name == "nil" {
			return false
		}
		return true
	}
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return false
	}
	prepared, query, accepts, results := false, false, false, false
	for _, field := range lit.Elts {
		kv, ok := field.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		if key.Name == "results" {
			if list, ok := kv.Value.(*ast.CompositeLit); ok && len(list.Elts) > 0 {
				results = true
			}
		}
		if key.Name == "accepts" {
			if id, ok := kv.Value.(*ast.Ident); ok {
				accepts = id.Name != "nil"
			}
			if c, ok := kv.Value.(*ast.CallExpr); ok {
				if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "commandIDs" && len(c.Args) > 0 {
					accepts = true
				}
			}
		}
		if key.Name == "query" {
			fn, ok := kv.Value.(*ast.FuncLit)
			query = ok && fn.Body != nil && len(fn.Body.List) > 0
		}
		if key.Name == "prepare" {
			id, ok := kv.Value.(*ast.Ident)
			if !ok {
				continue
			}
			fn := coordinators[id.Name]
			if fn == nil || fn.Body == nil {
				continue
			}
			typed, resolve := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if id, ok := call.Fun.(*ast.Ident); ok && (id.Name == "prepareTypedCommand" || id.Name == "prepareFeatureIntent") {
						typed = true
					}
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "resolve") {
						resolve = true
					}
				}
				return true
			})
			prepared = typed && resolve
		}
	}
	return results && accepts && prepared != query
}
func registeredContract(expr ast.Expr) (availability, state, result string) {
	call, ok := expr.(*ast.CallExpr)
	if !ok || len(call.Args) != 3 {
		return
	}
	name, ok := call.Fun.(*ast.Ident)
	if !ok || name.Name != "contract" {
		return
	}
	values := []*string{&availability, &state, &result}
	for i, arg := range call.Args {
		*values[i] = declaredName(arg)
	}
	return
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
	allowedFunctions := []string{"init", "valid", "query", "foreground", "info", "mustRegisterCommands", "registerCommands", "cloneCommandDefinition", "commandDefinitionAt", "builtinCommandExists", "commandDefinitions", "commandObservationCount", "commandObservationDefinition", "domainArguments", "findCommand", "commandFormFor"}
	allowedCalls := append(slices.Clone(allowedFunctions), "buildCommandDefinitions", "buildFormalCommandRoutes", "buildCommandAvailabilityProfiles", "commandDefinitionInfo", "registeredFeatures", "registerInverses", "registerWorkspace", "checkpointParts", "featureHandler", "addStateContracts", "make", "len", "append", "panic", "string")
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
					pkg.Name == "feature" && (sel.Sel.Name == "Undo" || sel.Sel.Name == "ValidateParameters") || pkg.Name == "inverseRegistry" && (sel.Sel.Name == "HasPolicy" || sel.Sel.Name == "Policy") || pkg.Name == "fmt" && sel.Sel.Name == "Errorf" || pkg.Name == "strings" && sel.Sel.Name == "TrimSpace" || pkg.Name == "slices" && sel.Sel.Name == "Clone"
			}
			allowed = allowed || nodePublicationText(call.Fun) == "d.Definition.Contract.Clone" && len(call.Args) == 0 || slices.Contains([]string{"valid", "Valid", "validate", "clone", "allowsAsync", "query", "foreground", "info"}, sel.Sel.Name)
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
				"f.IsExported", "f.Tag.Get", "t.Kind", "t.Elem", "t.Elem().Kind":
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
