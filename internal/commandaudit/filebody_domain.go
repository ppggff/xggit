package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

func fileBodyDomainSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/filereading/") && !strings.HasPrefix(rel, "internal/readingcontrol/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "file reading domain "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		aliases[path[strings.LastIndex(path, "/")+1:]] = path
		if imp.Name != nil || !slices.Contains([]string{"fmt", "slices", "encoding/json", "github.com/egoist/mygo/ui/editor", "xggit/internal/filebodyview", "xggit/internal/readingcontrol"}, path) {
			issue("imports execution or UI authority")
		}
	}
	contracts := map[string][2][]string{
		"New": {{"filebodyview.Document", "bool"}, {"*Model", "error"}}, "Clone": {{}, {"*Model"}},
		"Document": {{}, {"filebodyview.Document"}}, "HasSource": {{}, {"bool"}}, "HasPatch": {{}, {"bool"}},
		"Reading": {{}, {"filebodyview.Reading"}}, "Install": {{"filebodyview.Reading"}, {}},
		"TextSnapshot": {{"string"}, {"editor.Snapshot", "bool"}},
		"Text":         {{"string"}, {"string", "error"}}, "Length": {{"string"}, {"int", "error"}},
		"PlanReaderChange": {{"string", "readingcontrol.Request", "filebodyview.Reading", "DiffOptions"}, {"ReaderChange", "error"}},
		"ReaderView":       {{"string", "filebodyview.Reading"}, {"View", "error"}},
		"PlanPosition":     {{"string", "int", "filebodyview.Reading", "DiffOptions"}, {"Position", "error"}},
		"DiffRow":          {{"filebodyview.Document", "string", "int"}, {"int"}},
		"PlanReader":       {{"string", "readingcontrol.Request", "filebodyview.Reading", "DiffOptions"}, {"filebodyview.Reading", "error"}},
		"DiffView":         {{"filebodyview.Reading", "DiffOptions"}, {"DiffView", "error"}},
		"Hunks":            {{}, {"[]editor.DiffHunk"}}, "Stats": {{}, {"int", "int"}},
		"PlanHunk":     {{"int", "filebodyview.Reading"}, {"filebodyview.Reading", "error"}},
		"CurrentHunk":  {{"filebodyview.Reading", "int"}, {"int", "bool"}},
		"Apply":        {{"stdreader.ReadingControl", "*stdreader.State", "Request"}, {"error"}},
		"NewCodeText":  {{"string", "string"}, {"*Text"}},
		"TextLifetime": {{"string", "string", "string"}, {"string"}},
		"PlanCode":     {{"stdreader.ReadingState", "string", "int"}, {"stdreader.ReadingState", "error"}},
		"NewText":      {{"string"}, {"*Text"}}, "String": {{}, {"string"}}, "Len": {{}, {"int"}},
		"CloneReading": {{"stdreader.ReadingState"}, {"stdreader.ReadingState"}},
		"Placed":       {{"stdreader.ReadingState", "stdreader.ReadingState"}, {"stdreader.ReadingState"}},
		"View":         {{"stdreader.ReadingState"}, {"TextView"}},
		"Plan":         {{"stdreader.ReadingState", "Request"}, {"stdreader.ReadingState", "error"}},
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok {
			if fn.Name.IsExported() {
				contract, exists := contracts[fn.Name.Name]
				if !exists || !closedRendererAPI(fn, aliases, contract) {
					issue("API leaks writable state")
				}
			}
			body := nodePublicationText(fn.Body)
			for _, guard := range map[string][]string{
				"TextSnapshot":     {"b, err := m.buffer(target)", "return b.Snapshot(), true"},
				"readerSnapshot":   {"state.SnapshotReading()", "readingcontrol.CloneReading(r)"},
				"ReaderView":       {"m.buffer(target)", "m.readerView(target, buffer, pose)"},
				"readerView":       {"readerSnapshot(state)"},
				"PlanPosition":     {"copyReading(pose)", "m.PlanReader("},
				"PlanReader":       {"m.buffer(target)", "m.planReader(target, buffer, request, pose, options)"},
				"PlanReaderChange": {"m.buffer(target)", "m.planReader(target, buffer, request, pose, options)", "m.readerView(target, buffer, pose)", "m.readerView(target, buffer, next)"},
				"planReader":       {"copyReading(pose)", "readerSnapshot(state)"},
				"copyReading":      {"return filebodyview.CloneReading(reading)"},
				"Reading":          {"copyReading(m.reading)"},
				"Install":          {"m.reading = copyReading(value)"},
				"Clone":            {"copyReading(m.reading)", "slices.Clone(m.hunks)", "slices.Clone(m.rangeOptions.Revealed)", "cloneDiffView(m.cache)"},
				"Hunks":            {"slices.Clone(m.hunks)"},
				"PlanHunk":         {"copyReading(pose)"},
				"DiffView":         {"slices.Clone(pose.Diff.Revealed)", "cloneDiffView(m.cache)"},
				"cloneDiffView":    {"slices.Clone(value.Regions)", "slices.Clone(value.Visible)", "slices.Clone(value.Headers)", "*next = *v", "h.Before = clone(h.Before)", "h.After = clone(h.After)"},
				"CloneReading":     {"slices.Clone(value.Selections)", "slices.Clone(value.FindScope)", "slices.Clone(value.Folds)", "origin := *value.GoToOrigin", "value.GoToOrigin = &origin"},
			}[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					issue("detached value guard missing " + fn.Name.Name)
				}
			}
			if fn.Name.Name == "Install" && (fn.Body == nil || len(fn.Body.List) != 1) {
				issue("snapshot installation executes actions")
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.ChanType, *ast.InterfaceType:
				issue("hides retained authority")
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue("aliases authority")
				}
				st, ok := x.Type.(*ast.StructType)
				if !ok {
					issue("aliases authority")
					break
				}
				for _, field := range st.Fields.List {
					typ := nodePublicationText(field.Type)
					if x.Name.Name == "Text" {
						for _, name := range field.Names {
							expected := map[string]string{"buffer": "*editor.Buffer", "search": "stdreader.FindSummaryCache"}[name.Name]
							if expected == "" || expected != typ {
								issue("text index retains reading or native authority")
							}
						}
					}
					if strings.Contains(typ, "stdreader.State") || strings.Contains(typ, "editor.State") || strings.Contains(typ, "stdreader.DiffState") || strings.Contains(typ, "editor.DiffState") || strings.Contains(typ, "stdreader.ReadingControl") {
						issue("retains native component state")
					}
					ast.Inspect(field.Type, func(n ast.Node) bool {
						if _, ok := n.(*ast.FuncType); ok {
							issue("retains callback authority")
						}
						return true
					})
					if strings.Contains(typ, "editor.Buffer") {
						for _, name := range field.Names {
							if !(slices.Contains([]string{"source", "old", "next"}, name.Name) || x.Name.Name == "Text" && name.Name == "buffer") || typ != "*editor.Buffer" {
								issue("leaks frozen text index")
							}
						}
					}
				}
			case *ast.Ident:
				if slices.Contains([]string{"any", "App", "page", "session", "Repo", "Store", "Binding"}, x.Name) {
					issue("retains owner or executor")
				}
			case *ast.SelectorExpr:
				if slices.Contains([]string{"Set", "Reset", "Edit", "RequestFocus", "Window", "Services", "OpenURL", "WriteClipboard"}, x.Sel.Name) {
					issue("mutates text or native UI")
				}
			}
			return true
		})
	}
}
