package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func commandReadingSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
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
		"commandText": {"index": "*readingcontrol.Text", "lifetime": "string", "identity": "string"},

		"definitionRuntime": {"store": "*commanddefs.Store", "texts": "map[string]*commandText"},
		"readerMount":       {"file": "*filereading.Model", "text": "*readingcontrol.Text", "document": "*commandText", "reading": "stdreader.ReadingState", "lifetime": "string", "args": "cmdexec.Args", "owner": "*session", "page": "*page", "identity": "string"},
		"readerIntent":      {"file": "*fileReaderIntent", "text": "*textReaderIntent", "args": "cmdexec.Args", "mountArgs": "cmdexec.Args", "owner": "*session", "page": "*page", "guard": "cmdkernel.Guard", "before": "cmdkernel.Target", "after": "cmdkernel.Target"},
		"textReaderIntent":  {"text": "*readingcontrol.Text", "beforeKey": "string", "after": "stdreader.ReadingState", "failure": "error"},
		"commandFrame":      {"model": "commandview.Snapshot", "run": "string", "library": "bool", "session": "uint64", "store": "*commanddefs.Store", "draft": "*definitionDraft", "source": "*commandText", "output": "*commandText", "execute": "UICommandRequest"},
		"uiCommandPanel":    {"result": "cmdexec.Result", "output": "*commandText", "lastPoll": "time.Time"},
	}
	// Move the old field whitelist to the private state types. The application
	// keeps only native handles and the exact embedded value from the feature.
	palette := featureName(rel) == "palette"
	if palette {
		types["State"] = map[string]string{
			"pageTarget": "uint64", "panelSession": "uint64", "readingVersion": "uint64", "bodyFocusSerial": "uint64", "formRevision": "uint64", "inputSession": "uint64",
			"bodyReveal": "bool", "open": "bool", "outputLimited": "bool", "outputExpanded": "bool",
			"id": "string", "resultJSON": "string", "resultKey": "string", "values": "map[string]string", "outputReading": "*stdreader.ReadingState", "scroll": "commandview.Reading",
		}
		types["Book"] = map[string]string{"revision": "uint64", "entries": "[]Entry", "key": "string", "status": "string", "drafts": "map[string]*Draft", "editing": "string"}
		types["Library"] = map[string]string{"panelSession": "uint64", "listVersion": "uint64", "detailsVersion": "uint64", "revealSerial": "uint64", "open": "bool", "query": "string", "kind": "string", "selected": "string", "source": "string", "revision": "uint64", "list": "commandview.Reading", "details": "commandview.Reading"}
		types["Draft"] = map[string]string{"ID": "string", "Name": "string", "Kind": "string", "BaseKey": "string", "SelectedStep": "string", "BaseRevision": "uint64", "Inputs": "[]InputDraft", "Steps": "[]StepDraft", "Source": "*string", "Reading": "*stdreader.ReadingState", "stamp": "*byte", "epoch": "uint64", "readerEpoch": "uint64", "bodyFocusSerial": "uint64", "bodyReveal": "bool", "nativeRejectSerial": "uint64"}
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
					value := ""
					switch x.Name.Name {
					case "uiCommandPanel":
						value = "palette.State"
					case "definitionRuntime":
						value = "palette.Book"
					}
					if value == "" || nodePublicationText(field.Type) != value || aliases["palette"] != featurePackage+"/palette" || rel != "internal/app/command_window_values.go" {
						issue("model hides embedded authority")
					}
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
