package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func logReadingSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "log reading "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		path := literal(imp.Path)
		name := path[strings.LastIndex(path, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = path
	}
	logCore := slices.Contains([]string{"internal/app/diagnostic_detail.go", "internal/app/log_component_reading.go", "internal/app/log_projection.go", "internal/app/text_reader_commands.go", "internal/app/diagnostic_ui_state.go", "internal/app/log_presentation.go"}, rel)
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			if x.Name == "diagnosticEditor" || x.Name == "detailEditors" {
				issue("retired native reader returned")
			}
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && logCore && aliases[id.Name] == "github.com/egoist/mygo/ui/editor" && slices.Contains([]string{"State", "ReadingControl", "Buffer", "NewBuffer"}, x.Sel.Name) {
				issue("Core constructs or retains native reader")
			}
		case *ast.TypeSpec:
			if x.Name.Name != "diagnosticState" {
				break
			}
			st, ok := x.Type.(*ast.StructType)
			if !ok {
				issue("state aliases native authority")
				break
			}
			for _, field := range st.Fields.List {
				typ := settingsType(field.Type, aliases)
				allowed := slices.Contains([]string{"bool", "string", "uint64", "stdwidgets.ListPosition", "*diagnosticReadLifetime", "ui.Services", "job", "[]diagnostic.Entry", "time.Time", "diagnostic.Config", "map[string]*readingcontrol.Text", "map[string]string", "diagnosticViewCache", "diagnosticArchiveFilter", "diagnosticLiveCache", "map[string]stdreader.ReadingState", "diagnostic.Entry", "[]gitread.Diagnostic"}, typ)
				allowed = allowed || strings.Join(strings.Fields(nodePublicationText(field.Type)), "") == "struct{X,Yfloat32}"
				if strings.HasPrefix(typ, "map[") {
					for _, name := range field.Names {
						if !slices.Contains([]string{"detailTexts", "detailReading", "detailNotes"}, name.Name) {
							allowed = false
						}
					}
				}
				if !allowed {
					issue("state retains native reader or hidden alias")
				}
			}
		case *ast.FuncDecl:
			if x.Name.Name == "restoreLogView" {
				ast.Inspect(x.Body, func(n ast.Node) bool {
					if c, ok := n.(*ast.CallExpr); ok && !slices.Contains([]string{"cloneCommandReading"}, nodePublicationText(c.Fun)) {
						issue("snapshot replays business actions")
					}
					return true
				})
			}
		}
		return true
	})
}
