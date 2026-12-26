package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// The feature keeps what was read as plain values. The component that draws
// them, and the only native reader, belong to logui.
func logReadingSource(r *Report, rel string, file *ast.File) {
	issue := func(reason string) { r.Violations = append(r.Violations, "log reading "+reason+": "+rel) }
	if application(rel) {
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && (id.Name == "diagnosticEditor" || id.Name == "detailEditors") {
				issue("retired native reader returned")
			}
			return true
		})
	}
	if rel == "internal/app/reader_pages.go" || rel == "internal/feature/body/reader.go" {
		for _, imp := range file.Imports {
			if literal(imp.Path) == "github.com/egoist/mygo/ui/editor" {
				issue("text commands reach the native reader")
			}
		}
	}
	if strings.HasPrefix(rel, "internal/readingcontrol/") {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "Placed" {
				placedReading(fn, issue)
			}
		}
	}
	if featureName(rel) != "logs" {
		return
	}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		if imp.Name != nil && slices.Contains([]string{"github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor", "xggit/internal/stdreader", "xggit/internal/readingcontrol", "xggit/internal/logui"}, path) {
			issue("package is reviewed by its own name")
		}
	}
	members := map[string][]string{
		"ui": {"Color"}, "editor": {"Theme"}, "logui": {"Action", "BodyReading", "ReaderIntent", "Reading", "Report"},
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && members[pkg.Name] != nil && !slices.Contains(members[pkg.Name], sel.Sel.Name) {
				issue("feature reaches the native component " + pkg.Name + "." + sel.Sel.Name)
			}
		}
		return true
	})
	calls := map[string][]string{
		"*Engine.Restore":            {"l.Stop", "l.State.restored", "splitKey"},
		"Restore":                    {"State{}.restored"},
		"State.restored":             {"savedResults.id", "savedSources.id", "savedKinds.id", "savedLevels.id", "savedSections.id", "joinKey", "readingcontrol.CloneReading"},
		"*Engine.installTextReading": {"fmt.Errorf", "float64", "math.IsNaN", "math.IsInf", "text.Len", "l.State.section", "l.State.withReading", "l.State.reading", "readingcontrol.Placed"},
	}
	guards := map[string][]string{
		"*Engine.installTextReading": {"v.Identity != m.identity", "v.Version != l.State.bodyVersion", "m.version != l.State.bodyVersion", "m.section != section", "m.record != l.State.console.Detail.Key", "s.Anchor > text.Len()", "s.Head > text.Len()", "readingcontrol.Placed(l.State.reading(section), r)"},
		"*Engine.drawnText":          {"m.section != l.State.section()", "m.record != l.State.console.Detail.Key", "m.version != l.State.bodyVersion", "v.Identity == m.identity", "v.Version == l.State.bodyVersion"},
		"*Engine.reading":            {"scene == l.scene", "v.Version == s.version"},
		"*Engine.Check":              {"h.Closing()", "h.Run() != p.run", "h.Store() != p.store", "l.State.Session() != p.epoch", "l.Token(h.Run()) != p.token", "l.State.console.Detail.Epoch != p.record", "l.State.bodyVersion != p.version"},
		"*Engine.Install":            {"report.Reading.Version != l.State.version", "l.record.texts[section] != p.text", "report.Body.Identity != d.ReaderToken", "report.Body.Version != d.ReaderVersion", "l.installTextReading(report.Body)"},
		"*Engine.Resolve":            {"action.Scene != v.Scene", "action.Token != v.Token", "l.Token(h.Run()) != p.token", "action.DetailScene != d.Scene", "args.ProjectionToken = p.token"},
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := fn.Name.Name
		if fn.Recv != nil {
			name = nodePublicationText(fn.Recv.List[0].Type) + "." + name
		}
		for _, guard := range guards[name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("loses identity or range guard: " + name + ": " + guard)
			}
		}
		if allowed := calls[name]; allowed != nil {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					if !slices.Contains(allowed, nodePublicationText(x.Fun)) {
						issue("restoring or following starts something: " + name)
					}
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						if text := nodePublicationText(lhs); name == "*Engine.installTextReading" && x.Tok != token.DEFINE && text != "l.State" {
							issue("position changes more than the state: " + text)
						}
					}
				}
				return true
			})
		}
	}
}

// placedReading holds Placed to its purpose: of what was seen it takes the
// selection and the position, never the search or the text to go to.
func placedReading(fn *ast.FuncDecl, issue func(string)) {
	taken := []string{"Selections", "X", "Y", "AnchorLine", "AnchorOffset"}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if name, ok := strings.CutPrefix(nodePublicationText(lhs), "chosen."); !ok || !slices.Contains(taken, name) {
					issue("position writes what the user chose")
				}
			}
		case *ast.CallExpr:
			if nodePublicationText(x.Fun) != "slices.Clone" {
				issue("position calls a helper")
			}
		case *ast.ReturnStmt:
			if len(x.Results) != 1 || nodePublicationText(x.Results[0]) != "chosen" {
				issue("position replaces what the user chose")
			}
		}
		return true
	})
	if !strings.Contains(nodePublicationText(fn.Body), "slices.Clone(seen.Selections)") {
		issue("position shares its selection")
	}
}
