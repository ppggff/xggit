package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// All descendants are checked, including new helpers. Native editors are
// private component instances created from values; public APIs stay closed.
func commandUISource(r *Report, rel string, file *ast.File) {
	view, model := strings.HasPrefix(rel, "internal/commandui/"), strings.HasPrefix(rel, "internal/commandview/")
	host, reading := rel == "internal/app/command_host.go", rel == "internal/app/command_component_reading.go"
	if !view && !model && !host && !reading {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "command "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
		allowed := []string{"maps", "slices", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor"}
		if view {
			allowed = []string{"fmt", "strconv", "time", "unicode/utf8", "slices", "github.com/egoist/mygo/ui", "github.com/egoist/mygo/ui/editor", "xggit/internal/commandview", "xggit/internal/viewui"}
		}
		if (view || model) && (!slices.Contains(allowed, path) || name == "." || name == "_") {
			issue("UI imports authority")
		}
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if host || reading {
			if fn == nil {
				continue
			}
			body := nodePublicationText(fn.Body)
			required := map[string][]string{
				"commandFrameValid":              {"a.commandRun() != f.run", "a.commands.definitions.store != f.store", "a.commands.library.Session() == f.session", "a.commands.panel.Session() == f.session"},
				"consumeCommandReport":           {"a.commandFrameToken(f.library) != token", "action.Scene != scene", "action.Token != token", "a.commandFrameToken(f.library) != expected", "a.acceptCommandSource(f, native)", "a.ExecuteUICommand(UICommandRequest", "request := f.execute"},
				"acceptCommandSource":            {"!a.commands.definitions.SameDraft(v.Definition.ID, f.draft)", "body.Identity != original.Identity", "body.ReadingVersion != original.ReadingVersion", "a.invokeCommand(\"commands.definition.draft\"", "InputVersion: body.InputVersion", "a.commandUI.SourceOutcome(outcome)"},
				"installCommandComponentReading": {"reading.Lifetime != lifetime", "reading.Identity != mount.identity", "reading.ReadingVersion != version", "reading.Text != mount.text.String()", "palette.ValidateSourceReading", "readingcontrol.Placed"},
			}
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					issue("original owner or native edit guard missing")
				}
			}

			if reading && fn.Name.Name == "installCommandComponentReading" {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.AssignStmt:
						for _, lhs := range x.Lhs {
							if _, ok := lhs.(*ast.Ident); !ok && !slices.Contains([]string{"a.commands.definitions.Book = a.commands.definitions.WithReading(mount.args.Source, value)", "a.commands.panel.State = a.commands.panel.WithReading(&value)"}, nodePublicationText(x)) {
								issue("component installer writes business state")
							}
						}
					case *ast.CallExpr:
						if !slices.Contains([]string{"a.commandBodyBinding", "fmt.Sprintf", "a.commandRun", "mount.text.String", "fmt.Errorf", "palette.ValidateSourceReading", "readingcontrol.Placed", "a.commands.definitions.WithReading", "a.commands.panel.WithReading"}, nodePublicationText(x.Fun)) {
							issue("component installer calls business helper")
						}
					}
					return true
				})
			}
			if host && slices.Contains([]string{"commandConsoleView", "commandPanelView", "commandLibraryView"}, fn.Name.Name) {
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					switch x := n.(type) {
					case *ast.FuncLit:
						issue("assembly captures business closure")
					case *ast.CallExpr:
						if !slices.Contains([]string{"commandui.New", "a.commands.library.Open", "a.commands.panel.Open", "a.commandProjection", "frame.model.Values", "a.registerCommandNativeFocus", "a.releaseClosedCommandComponents", "a.commandUI.Library", "a.commandUI.Panel", "a.consumeCommandReport", "a.commandConsoleView", "err.Error"}, nodePublicationText(x.Fun)) {
							issue("assembly executes unbounded helper")
						}
					case *ast.AssignStmt:
						if x.Tok != token.DEFINE {
							for _, lhs := range x.Lhs {
								if !slices.Contains([]string{"a.commandUI", "a.error", "report", "body", "scope"}, nodePublicationText(lhs)) {
									issue("assembly writes business state")
								}
							}
						}
					}
					return true
				})
			}
			continue
		}
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("UI retains global authority")
		}
		if fn != nil && fn.Name.IsExported() {
			contracts := map[string][2][]string{"New": {{"Values", "[]Icon", "map[string]string"}, {"Snapshot"}}, "Values": {{}, {"Values"}}, "Icon": {{"string"}, {"Icon"}}, "Text": {{"string"}, {"string"}}, "Detached": {{}, {"SourceOutcome"}}}
			if view {
				contracts = map[string][2][]string{"New": {{}, {"*Runtime"}}, "Panel": {{"*ui.Context", "commandview.Snapshot"}, {"Report"}}, "Library": {{"*ui.Context", "commandview.Snapshot"}, {"Report"}}, "Release": {{"string"}, {}}, "SourceOutcome": {{"commandview.SourceOutcome"}, {"bool"}}, "BodyReading": {{"string"}, {"BodyReading", "bool"}}, "FocusBody": {{"string", "string", "string"}, {"bool"}}, "Readings": {{}, {"PaneReading", "PaneReading"}}}
			}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, aliases, contract) {
				issue("API permits hidden authority")
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.InterfaceType, *ast.ChanType:
				issue("UI hides authority carrier")
			case *ast.GoStmt:
				issue("UI starts unowned async work")
			case *ast.Ident:
				if slices.Contains([]string{"any", "error", "App", "session", "page", "prefs", "Store", "Repo", "UICommandRequest"}, x.Name) {
					issue("UI retains business owner")
				}
			case *ast.Field:
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI stores callback")
				}
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue("UI aliases authority")
				}
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("UI aliases callback")
				}
				if fields, ok := x.Type.(*ast.StructType); ok {
					for _, field := range fields.Fields.List {
						for _, name := range field.Names {
							if (slices.Contains([]string{"Body", "BodyReading", "SourceOutcome"}, x.Name.Name) && name.Name == "Version") || x.Name.Name == "Action" && name.Name == "ReaderVersion" || x.Name.Name == "nativeReader" && name.Name == "version" {
								issue("duplicate content version returned")
							}
						}
						text := settingsType(field.Type, aliases)
						allowed := slices.Contains([]string{"string", "bool", "int", "uint8", "uint64", "float32", "ui.Color"}, text)
						if model {
							allowed = allowed || slices.Contains([]string{"ActionKind", "Panel", "Library", "Definition", "Body", "Style", "Reading", "stdreader.ReadingState", "editor.Theme", "[]Choice", "[]Field", "[]Line", "[]Row", "[]Note", "[]string"}, text)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Icon" && name.Name == "Image" && text == "*ui.SVG" || x.Name.Name == "Snapshot" && !name.IsExported() && map[string]string{"values": "Values", "icons": "[]Icon", "labels": "map[string]string"}[name.Name] == text
							}
						} else {
							allowed = allowed || slices.Contains([]string{"commandview.ActionKind", "commandview.Reading", "ReaderIntent", "BodyReading", "stdreader.ReadingState", "[]Action", "[]Input"}, text)
							for _, name := range field.Names {
								allowed = allowed || x.Name.Name == "Input" && name.Name == "Element" && text == "ui.Element"
								if !name.IsExported() {
									private := map[string]map[string]string{"Runtime": {"panel": "pane", "library": "pane"}, "pane": {"frame": "commandview.Snapshot", "report": "Report", "focus": "viewui.FocusGroup", "scroll": "ui.ScrollState", "list": "ui.ScrollState", "details": "ui.ScrollState", "readers": "map[string]*nativeReader"}, "nativeReader": {"binding": "readerFrame", "editor": "*stdreader.State"}, "readerFrame": {"body": "commandview.Body", "style": "commandview.Style"}}
									allowed = allowed || private[x.Name.Name][name.Name] == text
								}
							}
						}
						if !allowed {
							issue("projection or report leaks authority field")
						}
					}
				}
			case *ast.StarExpr:
				text := settingsType(x.X, aliases)
				allowed := model && slices.Contains([]string{"ui.SVG", "body.Reading.GoToOrigin"}, text) || view && slices.Contains([]string{"Runtime", "pane", "nativeReader", "ui.Context", "ui.Menu", "stdreader.State", "stdreader.FindBar", "stdreader.GoToLineBar", "composing", "f.Query()", "f.CaseSensitive()", "f.WholeWord()", "f.Regexp()", "f.InSelection()", "g.Text()"}, text)
				if !allowed {
					issue("UI exposes writable pointer " + text)
				}
			case *ast.SelectorExpr:
				if pkg, ok := x.X.(*ast.Ident); ok {
					path := aliases[pkg.Name]
					if path == "github.com/egoist/mygo/ui" {
						allowed := []string{"Color", "SVG"}
						if view {
							allowed = []string{"Button", "ButtonBase", "PrimaryButton", "Box", "Start", "Span", "Color", "Center", "Checkbox", "Column", "Context", "Element", "Font", "Icon", "InputEvent", "InputKeyDown", "InputCompose", "InputText", "Local", "Menu", "MenuButton", "Modal", "Modifiers", "RoleButton", "RoleDialog", "RoleStatus", "RoleToolbar", "Row", "Scroll", "ScrollState", "Spacer", "Text", "ToggleBase", "Cmd", "Ctrl", "Shift", "Alt", "Key", "KeyEscape", "KeyEnter", "KeyF", "KeyG", "KeyE", "KeyH", "KeyL", "KeyK", "KeyS"}
						}
						if !slices.Contains(allowed, x.Sel.Name) {
							issue("renderer uses unreviewed SDK entry " + x.Sel.Name)
						}
					}
					if path == "github.com/egoist/mygo/ui/editor" {
						allowed := []string{"ReadingState", "Theme"}
						if view {
							allowed = []string{"ReadingState", "State", "FindBar", "GoToLineBar", "NewBuffer", "LanguageFor", "Binding", "NoCommand", "View", "IndentSpaces", "Diagnostic", "SeverityError"}
						}
						if !slices.Contains(allowed, x.Sel.Name) {
							issue("renderer uses unreviewed editor entry")
						}
					}
				}
				if view && slices.Contains([]string{"Window", "Application", "Services", "WriteClipboard", "OpenURL", "FileDialog", "Exec", "Run", "ReadFile", "WriteFile", "Use", "Provide"}, x.Sel.Name) {
					issue("UI executes outside semantic port")
				}
			}
			return true
		})
		if fn != nil {
			required := map[string][]string{}
			if model {
				required = map[string][]string{
					"cloneBody":   {"slices.Clone(body.Reading.Selections)", "slices.Clone(body.Reading.FindScope)", "slices.Clone(body.Reading.Folds)", "origin := *body.Reading.GoToOrigin", "slices.Clone(body.Notes)"},
					"cloneValues": {"slices.Clone(value.LiveBodies)", "slices.Clone(value.Panel.Fields)", "slices.Clone(value.Panel.Fields[i].Choices)", "slices.Clone(value.Panel.Fields[i].Suggestions)", "slices.Clone(value.Library.Rows)", "slices.Clone(value.Library.Kinds)", "slices.Clone(value.Library.Sources)", "slices.Clone(value.Library.Information)", "cloneBody(value.Source)", "cloneBody(value.Output)"},
					"New":         {"values: cloneValues(values)", "icons: slices.Clone(icons)", "labels: maps.Clone(labels)"}, "Values": {"return cloneValues(s.values)"}, "Detached": {"cloneBody(Body{Reading: s.Reading}).Reading"},
				}
			} else {
				required = map[string][]string{
					"SourceOutcome": {"out = out.Detached()", "r.library.scene != out.Scene", "native.identity != out.BeforeIdentity", "native.editor.Buffer.String() != out.Candidate", "uint64(native.editor.Buffer.Version()) != out.InputVersion", "out.Text != out.Candidate", "native.binding.draftToken, native.binding.token = out.DraftToken, out.LibraryToken"},
					"bodyView":      {"native.identity != body.Identity", "native.mount = body.Identity", "r.readers[body.Lifetime]", "buffer := editor.NewBuffer(body.Text)", "native.readingVersion != body.ReadingVersion", "native.binding = frame", "current := native.binding", "native.composing", "Key: ui.KeyE, Command: editor.NoCommand", "Key: ui.KeyL, Command: editor.NoCommand", "Key: ui.KeyH, Command: editor.NoCommand"},
					"Panel":         {"c.Key(panel.Scene)"}, "Library": {"c.Key(library.Scene)"}, "menu": {"ui.MenuButton(c.Key(key)"},
				}
			}
			for _, text := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), text) {
					issue("projection clone or fixed native identity missing")
				}
			}
		}
	}
}
