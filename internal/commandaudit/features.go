package commandaudit

import (
	"errors"
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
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

// declaredName names a constant: by itself when the same package declares it,
// and with its package otherwise.
func declaredName(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		if pkg, ok := v.X.(*ast.Ident); ok {
			return pkg.Name + "." + v.Sel.Name
		}
	}
	return ""
}

// valueName is the key under which a constant declared in rel is kept, and
// declaredValue finds the constant that rel refers to by name.
func valueName(rel, name string) string {
	if pkg := featureName(rel); pkg != "" {
		return pkg + "." + name
	}
	if featureSupport(rel) {
		return "feature." + name
	}
	return name
}

func declaredValue(values map[string]string, rel, name string) string {
	v := values[valueName(rel, name)]
	if v == "" || strings.Contains(name, ".") {
		v = values[name]
	}
	if other, ok := strings.CutPrefix(v, sameAs); ok {
		return values[other]
	}
	return v
}

// sameAs marks a constant declared as another one, which follows by name.
const sameAs = "="

// featureExecution reports the code of features and what they build on. All of
// it is reviewed, wherever a feature puts its commands and state.
func featureExecution(rel string) bool { return featureSupport(rel) || featureName(rel) != "" }

// featureSideFiles are the application files that belong to a feature with a
// package of its own, by the list the structure check keeps. Each function in
// them is reviewed: what a feature leaves in the application acts for it.
func featureSideFiles(root string) (map[string]bool, error) {
	raw, err := os.ReadFile(filepath.Join(root, "internal/structure/files.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for line := range strings.Lines(string(raw)) {
		fields := strings.Fields(line)
		if len(fields) != 3 || strings.HasPrefix(line, "#") || fields[2] == "split" {
			continue
		}
		if info, err := os.Stat(filepath.Join(root, "internal/feature", fields[1])); err == nil && info.IsDir() {
			files["internal/app/"+fields[0]] = true
		}
	}
	return files, nil
}

// commandConstructors declare a command, by what it does: a change of its own,
// a text to copy, a file to write, a commit to show or an answer. All but the
// last share newCommand.
var commandConstructors = []string{"NewCommand", "NewCopy", "NewExport", "NewLocate", queryConstructor}

// queryConstructor declares a command that only observes, whatever its
// definition says.
const queryConstructor = "NewQuery"

// A feature declares each command in one call of a constructor, so that its
// listing, availability and preparation can be reviewed together.
func featureCommands(r *Report, rel string, file *ast.File, line func(token.Pos) int) []Command {
	issue := func(message string) { r.Violations = append(r.Violations, "feature "+message+": "+rel) }
	if featureSupport(rel) {
		for _, decl := range file.Decls {
			fn, _ := decl.(*ast.FuncDecl)
			ast.Inspect(decl, func(n ast.Node) bool {
				switch v := n.(type) {
				case *ast.Ident:
					declares := fn != nil && v == fn.Name
					shares := fn != nil && v.Name == "newCommand" && slices.Contains(commandConstructors, fn.Name.Name)
					if (v.Name == "newCommand" || slices.Contains(commandConstructors, v.Name)) && !declares && !shares {
						issue("command is declared outside its feature")
					}
				case *ast.CompositeLit:
					if v.Type != nil && strings.HasPrefix(nodePublicationText(v.Type), "Command[") && (fn == nil || fn.Name.Name != "newCommand" && fn.Name.Name != queryConstructor) {
						issue("command is declared outside its feature")
					}
				}
				return true
			})
		}
		return nil
	}
	name := featureName(rel)
	if name == "" {
		return nil
	}
	for _, imp := range file.Imports {
		if imp.Name != nil && slices.Contains([]string{featurePackage, executionPackage, kernelPackage}, literal(imp.Path)) {
			issue("package is reviewed by its own name")
		}
	}
	var commands []Command
	known := map[ast.Node]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.CallExpr:
			if !commandConstructor(v.Fun) {
				return true
			}
			known[v.Fun] = true
			if len(v.Args) != 2 {
				issue("command is not declared in one place")
				return true
			}
			lit, ok := v.Args[0].(*ast.CompositeLit)
			_, prepared := v.Args[1].(*ast.Ident)
			if !ok || !prepared || nodePublicationText(lit.Type) != "feature.Definition" {
				issue("command is not declared in one place")
				return true
			}
			known[lit.Type] = true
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
				case "Undo":
					c.Undo = declaredName(kv.Value)
				case "Availability":
					c.Availability = declaredName(kv.Value)
				case "State":
					c.State = declaredName(kv.Value)
				case "Result":
					c.Result = declaredName(kv.Value)
				}
			}
			if nodePublicationText(v.Fun) == "feature."+queryConstructor {
				if c.State != "" || c.Result != "" {
					issue("query declares a state or result of its own")
				}
				c.State, c.Result = "feature.StateObservation", "feature.ResultObservation"
			} else if c.State == "feature.StateObservation" {
				issue("command that is no query says it only observes")
			}
			if c.ID == "" || c.Title == "" {
				issue("command has no literal identity")
				return true
			}
			commands = append(commands, c)
		case *ast.SelectorExpr:
			if text := nodePublicationText(v); (commandConstructor(v) || text == "feature.Definition") && !known[v] {
				issue("command is not declared in one place")
			}
		}
		return true
	})
	return commands
}

func commandConstructor(expr ast.Expr) bool {
	name, ok := strings.CutPrefix(nodePublicationText(expr), "feature.")
	return ok && slices.Contains(commandConstructors, name)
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
			known[fn.Name] = rel == bindingFile || list
		}
		if list && !plainBindings(fn) {
			r.Violations = append(r.Violations, "feature joins the application outside the list: "+rel)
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
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && slices.Contains([]string{"Feature", "Pages"}, sel.Sel.Name) {
					known[id] = true
					bound = append(bound, "feature:"+nodePublicationText(sel.X))
				}
			case *ast.Ident:
				if known[v] {
					return true
				}
				outside := v.Name == "bindFeature"
				outside = outside || v.Name == "registeredFeatures" && !slices.Contains([]string{"internal/app/features.go", "internal/app/command_registry.go", "internal/app/command_availability.go"}, rel)
				outside = outside || slices.Contains([]string{"registeredFeature", "featureCommand", "featureRule"}, v.Name) && rel != bindingFile && !list
				if outside {
					r.Violations = append(r.Violations, "feature joins the application outside the list: "+rel)
				}
			}
			return true
		})
	}
	return bound
}

const bindingFile = "internal/app/command_domain_route.go"

// plainBindings reports a list that only binds features, so that nothing
// changes them on the way.
func plainBindings(fn *ast.FuncDecl) bool {
	if len(fn.Body.List) != 1 {
		return false
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	lit, ok := ret.Results[0].(*ast.CompositeLit)
	return ok && !slices.ContainsFunc(lit.Elts, func(e ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		return !ok || callName(call.Fun) != "bindFeature"
	})
}
