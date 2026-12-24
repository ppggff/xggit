package commandaudit

import (
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strings"
)

const featurePackage = "xggit/internal/feature"

// featureName is the package of a feature that rel belongs to. The package
// internal/feature itself, which features build on, has none.
func featureName(rel string) string {
	rest, ok := strings.CutPrefix(path.Dir(rel), "internal/feature/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

func featureSupport(rel string) bool { return path.Dir(rel) == "internal/feature" }

// declaredName names a constant: by itself when it is declared in the same
// package or in internal/feature, with its package when a feature declares it.
func declaredName(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		if pkg, ok := v.X.(*ast.Ident); ok {
			if pkg.Name == "feature" {
				return v.Sel.Name
			}
			return pkg.Name + "." + v.Sel.Name
		}
	}
	return ""
}

// declaredValue looks up a constant that the file rel names.
func declaredValue(values map[string]string, rel, name string) string {
	if v := values[featureName(rel)+"."+name]; v != "" {
		return v
	}
	return values[name]
}

func importsPackage(file *ast.File, want string) bool {
	return slices.ContainsFunc(file.Imports, func(v *ast.ImportSpec) bool { return literal(v.Path) == want })
}

// featureExecution reports functions that prepare or run a feature's commands.
func featureExecution(rel string, file *ast.File) bool {
	return featureSupport(rel) || featureName(rel) != "" && importsPackage(file, executionPackage)
}

// A feature declares each command in one feature.NewCommand call, so that its
// listing, availability and preparation can be reviewed together.
func featureCommands(r *Report, rel string, file *ast.File, line func(token.Pos) int) []Command {
	name := featureName(rel)
	if name == "" {
		return nil
	}
	issue := func(message string) { r.Violations = append(r.Violations, "feature "+message+": "+rel) }
	var commands []Command
	known := map[ast.Node]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.CallExpr:
			if nodePublicationText(v.Fun) != "feature.NewCommand" {
				return true
			}
			known[v.Fun] = true
			if len(v.Args) != 3 {
				issue("command is not declared in one place")
				return true
			}
			lit, ok := v.Args[0].(*ast.CompositeLit)
			_, prepared := v.Args[2].(*ast.Ident)
			_, checked := v.Args[1].(*ast.Ident)
			if !ok || !prepared || !checked || nodePublicationText(lit.Type) != "feature.Definition" {
				issue("command is not declared in one place")
				return true
			}
			known[lit] = true
			c := Command{Handler: "feature:" + name, Undo: "undoNone", File: rel, Line: line(v.Pos())}
			for _, element := range lit.Elts {
				kv, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				switch nodePublicationText(kv.Key) {
				case "ID":
					c.ID = literal(kv.Value)
				case "Title":
					c.Title = literal(kv.Value)
				case "Admission":
					c.Admission = declaredName(kv.Value)
				case "Availability":
					c.Availability = declaredName(kv.Value)
				case "State":
					c.State = declaredName(kv.Value)
				case "Result":
					c.Result = declaredName(kv.Value)
				}
			}
			if c.ID == "" || c.Title == "" {
				issue("command has no literal identity")
				return true
			}
			commands = append(commands, c)
		case *ast.SelectorExpr:
			if nodePublicationText(v) == "feature.NewCommand" && !known[v] {
				issue("command is not declared in one place")
			}
		case *ast.CompositeLit:
			if v.Type != nil && nodePublicationText(v.Type) == "feature.Definition" && !known[v] {
				issue("command is not declared in one place")
			}
		case *ast.AssignStmt:
			for _, left := range v.Lhs {
				if executionField(left) {
					issue("changes an execution directly")
				}
			}
		case *ast.UnaryExpr:
			if v.Op == token.AND && executionField(v.X) {
				issue("changes an execution directly")
			}
		}
		return true
	})
	return commands
}

// executionField reports a field that belongs to the application's side of an
// execution. Features change it only through the methods of cmdexec.
func executionField(expr ast.Expr) bool {
	for {
		sel, ok := ast.Unparen(expr).(*ast.SelectorExpr)
		if !ok {
			return false
		}
		if slices.Contains([]string{"LocalReadCompletions", "OperationKind", "Observation", "DismissSource", "ApplicationControl", "Result", "Kernel"}, sel.Sel.Name) {
			return true
		}
		expr = sel.X
	}
}

// Features join the application in one list.
func featureBindings(r *Report, rel string, file *ast.File) []string {
	if !application(rel) {
		return nil
	}
	var bound []string
	for _, imp := range file.Imports {
		if imp.Name != nil && (literal(imp.Path) == featurePackage || strings.HasPrefix(literal(imp.Path), featurePackage+"/")) {
			r.Violations = append(r.Violations, "feature package is reviewed by its own name: "+rel)
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		list := rel == "internal/app/features.go" && fn != nil && fn.Recv == nil && fn.Name.Name == "registeredFeatures"
		known := map[ast.Node]bool{}
		if fn != nil {
			known[fn.Name] = rel == "internal/app/command_domain_route.go" || list
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.CallExpr:
				id, ok := v.Fun.(*ast.Ident)
				if !ok || id.Name != "bindFeature" || !list || len(v.Args) != 2 {
					return true
				}
				call, ok := v.Args[0].(*ast.CallExpr)
				if !ok || len(call.Args) != 0 {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Feature" {
					known[id] = true
					bound = append(bound, "feature:"+nodePublicationText(sel.X))
				}
			case *ast.Ident:
				if known[v] {
					return true
				}
				if v.Name == "bindFeature" || v.Name == "registeredFeatures" && !slices.Contains([]string{"internal/app/features.go", "internal/app/command_registry.go", "internal/app/command_availability.go"}, rel) {
					r.Violations = append(r.Violations, "feature joins the application outside the list: "+rel)
				}
			}
			return true
		})
	}
	return bound
}
