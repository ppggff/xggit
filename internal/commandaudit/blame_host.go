package commandaudit

import (
	"go/ast"
	"strings"
)

func blameHostSource(r *Report, rel string, file *ast.File) {
	issue := func(reason string) { r.Violations = append(r.Violations, "Blame boundary "+reason+": "+rel) }
	if strings.HasPrefix(rel, "internal/blameread/") {
		for _, imp := range file.Imports {
			path := literal(imp.Path)
			if imp.Name != nil || path != "github.com/egoist/mygo/ui/editor" && path != "xggit/internal/gitread" {
				issue("domain imports UI or execution owner")
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if x.X != nil && nodePublicationText(x.X) == "editor" && x.Sel.Name != "Token" && x.Sel.Name != "LanguageFor" {
					issue("domain acquires native state")
				}
			case *ast.FuncDecl:
				if x.Name.IsExported() && (x.Name.Name != "Tokens" || !closedRendererAPI(x, map[string]string{"editor": "github.com/egoist/mygo/ui/editor", "gitread": "xggit/internal/gitread"}, [2][]string{{"string", "[]gitread.BlameLine"}, {"[][]editor.Token"}})) {
					issue("domain API changed")
				}
			}
			return true
		})
		return
	}
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	for _, decl := range file.Decls {
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "blameList" {
				issue("Core retains native Blame list")
			}
			if ts, ok := n.(*ast.TypeSpec); ok && ts.Name.Name == "resultProjectionIdentity" {
				if st, ok := ts.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						t := nodePublicationText(field.Type)
						if strings.Contains(t, "ui.") || strings.Contains(t, "func(") {
							issue("result identity retains native candidate")
						}
					}
				}
			}
			return true
		})
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		required := map[string][]string{
			"blameFrameValid":    {"!a.closing", "a.current() == f.owner", "f.owner.current() == f.page", "f.guard.matches(a.liveOpenPageGuard(f.owner, f.page))", "f.document == resultProjectionToken(f.page)", "f.token == a.blameFrameToken(f.owner, f.page)"},
			"consumeBlameReport": {"report.Scene != f.scene", "report.DocumentID != f.document", "!a.blameFrameValid(f)", "action.Token != original", "f.requests[action.Key]", "a.ExecuteUICommand"},
			"blameReadCurrent":   {"plan.resources.binding == nil", "plan.guard.matches(a.liveOpenPageGuard(plan.owner, p))", "sameReadRepository(p.repo, plan.repo)", "p.sourceRev == plan.revision", "p.currentPath == plan.path", "p.historyJob.seq == plan.generation", "a.commands.active == plan.execution", "a.commands.activeTask == plan.task", "a.taskBinding == plan.resources.binding"},
			"publishBlameResult": {"!a.blameReadCurrent(plan)", "plan.task.kernel.commit", "selected.Reading = &pageReading{Blame: p.blameViewport()}", "installBlameData"},
			"loadBlame":          {"e.lifecycle == nil", "p.captureBlameComponentPose()", "a.repositoryTaskResources", "a.runTask", "plan.repo.Blame", "a.publishBlameResult", "plan.generation, plan.task = p.historyJob.seq, p.historyJob.command"},
			"blameComponentPose": {"p.blameSource.owner != p", "p.blameSource.native.Read()", "report.Scene != p.blameSource.scene", "report.DocumentID != resultProjectionToken(p)", "report.ReadingVersion != p.blameReadingVersion", "validHistoryCoordinate", "report.DeliveryConsumed != p.blameDelivery.Version"},
		}
		for _, guard := range required[fn.Name.Name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("source or lifecycle guard missing " + fn.Name.Name)
			}
		}
		if fn.Name.Name == "consumeBlameReport" || fn.Name.Name == "blameView" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					name := callName(call.Fun)
					for _, blocked := range []string{"ui.Table", "ui.Button", "ui.ButtonBase", "ui.NewList", "installBlameData", "a.loadBlame", "a.publishReadModel"} {
						if name == blocked {
							issue("host renders or writes business state")
						}
					}
				}
				return true
			})
		}
	}
}
