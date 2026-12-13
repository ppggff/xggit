package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// Git patch values may cross the document boundary; Core owners, native reader
// states and callbacks may not. The UI runtime will own its own native readers.
func fileBodyDocumentSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/filebodyview/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "file body document "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		if imp.Name == nil && permittedAdapterPackage(rel, literal(imp.Path)) {
			continue
		}
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		aliases[name] = path
		digestImport := rel == "internal/filebodyview/document.go" && slices.Contains([]string{"crypto/sha256", "encoding/hex", "encoding/binary"}, path)
		if imp.Name != nil || !digestImport && !slices.Contains([]string{"slices", "xggit/internal/collaborationview", "github.com/egoist/mygo/ui/editor", "github.com/egoist/mygo/ui"}, path) {
			issue("imports authority")
		}
	}
	for _, decl := range file.Decls {
		if gen, ok := decl.(*ast.GenDecl); ok && gen.Tok == token.VAR {
			issue("retains global authority")
		}
		if fn, ok := decl.(*ast.FuncDecl); ok {
			if fn.Name.IsExported() {
				contracts := map[string][2][]string{"NewDocument": {{"DocumentValues", "editor.FilePatch", "[]editor.PatchHunk"}, {"Document"}}, "Values": {{}, {"DocumentValues"}}, "Patch": {{}, {"editor.FilePatch", "bool"}}, "Headers": {{}, {"[]editor.PatchHunk"}}, "New": {{"Values", "Options", "Reading", "Document"}, {"Snapshot"}}, "Options": {{}, {"Options"}}, "Reading": {{}, {"Reading"}}, "Document": {{}, {"Document"}}, "WithSurface": {{"Surface"}, {"Snapshot"}}, "Surface": {{}, {"Surface"}}, "Markers": {{"editor.FilePatch"}, {"[]EOFMarker"}}, "CommentLines": {{"Document", "bool"}, {"[]int"}}, "WithReviews": {{"[]Review"}, {"Snapshot"}}, "Reviews": {{}, {"[]Review"}}, "WithMarks": {{"[]Mark"}, {"Snapshot"}}, "Marks": {{}, {"[]Mark"}}}
				if rel == "internal/filebodyview/document.go" && fn.Recv != nil && nodePublicationText(fn.Recv.List[0].Type) == "Document" {
					contracts["WithMutableReading"] = [2][]string{{"bool", "[]byte", "[]byte"}, {"Document"}}
					contracts["ReadingDigests"] = [2][]string{{}, {"string", "string"}}
					contracts["EOFMarkers"] = [2][]string{{}, {"[]EOFMarker"}}
				}
				if fn.Recv != nil && nodePublicationText(fn.Recv.List[0].Type) == "Snapshot" && fn.Name.Name == "Values" {
					contracts["Values"] = [2][]string{{}, {"Values"}}
				}
				if rel == "internal/filebodyview/snapshot.go" && fn.Recv == nil {
					contracts["CloneReading"] = [2][]string{{"Reading"}, {"Reading"}}
				}
				if rel == "internal/filebodyview/snapshot.go" && fn.Recv != nil && nodePublicationText(fn.Recv.List[0].Type) == "Snapshot" {
					contracts["RetainReaderPresentation"] = [2][]string{{"Snapshot"}, {"Snapshot"}}
				}
				contract, ok := contracts[fn.Name.Name]
				if !ok || !closedRendererAPI(fn, aliases, contract) {
					issue("API hides authority")
				}
			}
			required := map[string][]string{
				"NewDocument":      {"clonePatch(patch)", "cloneHunks(headers)"},
				"Patch":            {"clonePatch(d.patch)"},
				"EOFMarkers":       {"slices.Clone(d.eof)"},
				"Headers":          {"cloneHunks(d.headers)"},
				"clonePatch":       {"cloneHunks(patch.Hunks)"},
				"cloneHunks":       {"slices.Clone(hunks)", "slices.Clone(hunks[i].Lines)"},
				"New":              {"CloneReading(reading)"},
				"Reading":          {"CloneReading(s.reading)"},
				"cloneCodeReading": {"reading.Selections...", "reading.FindScope...", "reading.Folds...", "origin := *reading.GoToOrigin", "reading.GoToOrigin = &origin"},
				"WithMarks":        {"slices.Clone(marks)"},
				"Marks":            {"slices.Clone(s.marks)"},
				"WithSurface":      {"cloneSurface(surface)"},
				"Surface":          {"cloneSurface(s.surface)"},
				"cloneMenu":        {"slices.Clone(items)", "cloneMenu(items[i].Children)"},
				"cloneSurface":     {"slices.Clone(s.Views)", "slices.Clone(s.Sides)", "cloneMenu(s.FileMenu)", "cloneMenu(s.PathMenu)", "cloneMenu(s.Options)", "slices.Clone(s.Icons)"},
				"CloneReading":     {"cloneCodeReading(reading.Code)", "cloneCodeReading(reading.Diff.Sides[i])", "reading.Diff.Revealed..."},
			}
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(nodePublicationText(fn.Body), guard) {
					issue("clone missing")
				}
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.GoStmt, *ast.InterfaceType, *ast.ChanType:
				issue("retains hidden authority")
			case *ast.Ident:
				if slices.Contains([]string{"any", "App", "page", "session", "prefs", "Repo", "Store", "Binding"}, x.Name) {
					issue("retains business owner")
				}
			case *ast.TypeSpec:
				if x.Assign.IsValid() {
					issue("aliases authority")
				}
				if _, ok := x.Type.(*ast.FuncType); ok {
					issue("stores callback")
				}
				if st, ok := x.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						typ := settingsType(field.Type, aliases)
						for _, name := range field.Names {
							allowed := x.Name.Name == "Review" && name.Name == "Model" && typ == "collaborationview.Model" || x.Name.Name == "Snapshot" && name.Name == "reviews" && typ == "[]Review" || slices.Contains([]string{"string", "bool", "uint64", "float32", "int"}, typ) || x.Name.Name == "Reading" && (name.Name == "Code" && typ == "stdreader.ReadingState" || name.Name == "Diff" && typ == "stdreader.DiffReadingState") || x.Name.Name == "Options" && (name.Name == "Theme" && typ == "editor.Theme" || name.Name == "ReaderLabels" && typ == "ReaderLabels" || name.Name == "DiffLabels" && typ == "DiffLabels" || slices.Contains([]string{"UpIcon", "DownIcon", "CloseIcon"}, name.Name) && typ == "*ui.SVG") || x.Name.Name == "Snapshot" && !name.IsExported() && map[string]string{"values": "Values", "options": "Options", "reading": "Reading", "document": "Document", "surface": "Surface"}[name.Name] == typ || x.Name.Name == "Document" && !name.IsExported() && (name.Name == "patch" && typ == "editor.FilePatch" || name.Name == "headers" && typ == "[]editor.PatchHunk" || name.Name == "eof" && typ == "[]EOFMarker")
							allowed = allowed || x.Name.Name == "Snapshot" && name.Name == "marks" && typ == "[]Mark"
							allowed = allowed || x.Name.Name == "Values" && name.Name == "Delivery" && typ == "Delivery"
							allowed = allowed || x.Name.Name == "Options" && name.Name == "DiffSources" && typ == "[2]DiffSource"
							allowed = allowed || x.Name.Name == "Surface" && (slices.Contains([]string{"Fit", "EmptyAction", "Columns", "Panel", "Ignore", "Full", "Collapse", "Previous", "Next", "Load", "ZoomIn", "ZoomOut", "ZoomReset", "CopyRecorded", "CopyHead", "OpenModule"}, name.Name) && typ == "Control" || slices.Contains([]string{"Views", "Sides"}, name.Name) && typ == "[]Choice" || slices.Contains([]string{"FileMenu", "Options", "PathMenu"}, name.Name) && typ == "[]MenuItem" || name.Name == "Icons" && typ == "[]Icon") || x.Name.Name == "Icon" && (name.Name == "Image" && typ == "*ui.SVG" || name.Name == "Color" && typ == "ui.Color") || x.Name.Name == "MenuItem" && name.Name == "Children" && typ == "[]MenuItem"
							if !allowed {
								issue("projection leaks mutable state")
							}
						}
					}
				}
			case *ast.StarExpr:
				if nodePublicationText(x) != "*reading.GoToOrigin" && nodePublicationText(x) != "*ui.SVG" {
					issue("retains hidden authority")
				}
			case *ast.Field:
				ast.Inspect(x.Type, func(n ast.Node) bool {
					if _, ok := n.(*ast.FuncType); ok {
						issue("stores callback")
					}
					return true
				})
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok {
					switch aliases[id.Name] {
					case "crypto/sha256":
						if x.Sel.Name != "Sum256" && x.Sel.Name != "New" {
							issue("unexpected digest capability")
						}
					case "encoding/hex":
						if x.Sel.Name != "EncodeToString" {
							issue("unexpected digest capability")
						}
					case "encoding/binary":
						if x.Sel.Name != "BigEndian" {
							issue("unexpected digest capability")
						}
					}
				}
				if id, ok := x.X.(*ast.Ident); ok && aliases[id.Name] == "github.com/egoist/mygo/ui/editor" && !slices.Contains([]string{"FilePatch", "PatchHunk", "Theme", "ReadingState", "DiffReadingState", "Selection"}, x.Sel.Name) {
					issue("uses native state authority")
				}
			}
			return true
		})
	}
}
