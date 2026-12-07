package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func commandReadingSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "command reading "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." && path == "github.com/egoist/mygo/ui/editor" {
			issue("Core imports hidden native reader namespace")
		}
		aliases[name] = path
	}
	types := map[string]map[string]string{
		"commandText":       {"index": "*readingcontrol.Text", "lifetime": "string", "identity": "string"},
		"definitionRuntime": {"revision": "uint64", "store": "*commanddefs.Store", "entries": "[]definitionEntry", "key": "string", "status": "string", "drafts": "map[string]*definitionDraft", "editing": "string", "texts": "map[string]*commandText"},
		"readerMount":       {"file": "*filereading.Model", "text": "*readingcontrol.Text", "document": "*commandText", "reading": "stdreader.ReadingState", "lifetime": "string", "args": "uiCommandArgs", "owner": "*session", "page": "*page", "identity": "string"},
		"readerIntent":      {"file": "*fileReaderIntent", "text": "*textReaderIntent", "args": "uiCommandArgs", "mountArgs": "uiCommandArgs", "owner": "*session", "page": "*page", "guard": "commandKernelGuard", "before": "commandKernelTarget", "after": "commandKernelTarget"},
		"textReaderIntent":  {"text": "*readingcontrol.Text", "beforeKey": "string", "after": "stdreader.ReadingState", "failure": "error"},
		"commandFrame":      {"model": "commandview.Snapshot", "run": "string", "library": "bool", "session": "uint64", "store": "*commanddefs.Store", "draft": "*definitionDraft", "source": "*commandText", "output": "*commandText", "execute": "UICommandRequest"},
		"uiCommandPanel":    {},
	}
	panel := types["uiCommandPanel"]
	for typ, names := range map[string][]string{
		"uint64":            {"pageTarget", "panelSession", "readingVersion", "bodyFocusSerial", "formRevision", "inputSession"},
		"bool":              {"bodyReveal", "open", "outputLimited", "outputExpanded"},
		"string":            {"id", "resultJSON", "resultKey"},
		"map[string]string": {"values"}, "UICommandResult": {"result"}, "*commandText": {"output"}, "*stdreader.ReadingState": {"outputReading"}, "commandview.Reading": {"scroll"}, "time.Time": {"lastPoll"},
	} {
		for _, name := range names {
			panel[name] = typ
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			if slices.Contains([]string{"newDefinitionEditor", "definitionEditorState", "editorSources", "retainedReading", "retainedExpanded", "textCode"}, x.Name) {
				issue("retired native model or duplicate state returned")
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && aliases[id.Name] == "github.com/egoist/mygo/ui/editor" && slices.Contains([]string{"State", "DiffState", "ReadingControl"}, x.Sel.Name) {
				issue("Core retains native reader capability")
			}
		case *ast.TypeSpec:
			allowed, checked := types[x.Name.Name]
			if !checked {
				break
			}
			st, ok := x.Type.(*ast.StructType)
			if !ok {
				issue("model hides native alias")
				break
			}
			for _, field := range st.Fields.List {
				if len(field.Names) == 0 {
					issue("model hides embedded authority")
				}
				for _, name := range field.Names {
					if allowed[name.Name] == "" || allowed[name.Name] != settingsType(field.Type, aliases) {
						issue("model retains native or duplicate reading")
					}
				}
			}
		}
		return true
	})
}
