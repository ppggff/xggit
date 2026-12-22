package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func fileBodyHostSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "file body "+reason+": "+rel) }
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		key := rel + ":"
		if fn != nil {
			key += fn.Name.Name
		}
		calls := map[ast.Expr]bool{}
		selectors := map[*ast.Ident]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				calls[call.Fun] = true
			}
			if sel, ok := n.(*ast.SelectorExpr); ok {
				selectors[sel.Sel] = true
			}
			return true
		})
		ast.Inspect(decl, func(n ast.Node) bool {
			protected := map[string][]string{
				"installBodyComponentPose": {"internal/app/filebody_reading.go:captureBodyComponentPose", "internal/app/filebody_host.go:consumeFileBodyReport", "internal/app/detail_component_reading.go:archiveDisplayedFilePose"},
				"readCommandFileBody":      {"internal/app/app.go:loadFileLimit", "internal/app/export.go:loadArtifact"},
				"readSnapshotFileBody":     {"internal/app/page_restore_read.go:continueRestoredPageRead"},
				"beginFileBodyRead":        {"internal/app/filebody_result.go:readCommandFileBody", "internal/app/filebody_result.go:readSnapshotFileBody"},
				"publishCommandFileBody":   {"internal/app/filebody_result.go:beginFileBodyRead"},
				"installSnapshotFileBody":  {"internal/app/filebody_result.go:beginFileBodyRead"},
				"installFileBodyResult":    {"internal/app/filebody_result.go:publishCommandFileBody", "internal/app/filebody_result.go:installSnapshotFileBody"},
			}
			var name string
			var expression ast.Expr
			switch x := n.(type) {
			case *ast.SelectorExpr:
				name, expression = x.Sel.Name, x
			case *ast.Ident:
				if !selectors[x] && !(fn != nil && fn.Name == x) {
					name, expression = x.Name, x
				}
			}
			if owners, ok := protected[name]; ok && (!slices.Contains(owners, key) || !calls[expression]) {
				issue("result capability escapes concrete owner " + key + ":" + name)
			}
			if st, ok := n.(*ast.TypeSpec); ok && st.Name.Name == "page" {
				if fields, ok := st.Type.(*ast.StructType); ok {
					for _, field := range fields.Fields.List {
						typ := nodePublicationText(field.Type)
						if slices.Contains([]string{"*editor.State", "*editor.DiffState", "*ui.Bitmap"}, typ) {
							issue("page retains native reader")
						}
					}
				}
			}
			if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"readingViewControl", "fileActions", "configureDiff", "configureDiffEOF", "setDiffEOFMarkers", "dynamicDiffSeparator", "diffContextMenu", "diffContextToolbar", "diffSeparator", "readingBarButton", "readingCodeView", "readingDiffView", "readingDockFind", "readingDockGoTo", "readingField", "readingFindPanel", "readingGoToLinePanel", "applyPreparedReaderAction", "applyReaderAction", "contentControl", "readerShortcutBindings"}, id.Name) {
				issue("retired reader authority returned")
			}
			return true
		})
		if fn == nil {
			continue
		}
		body := nodePublicationText(fn.Body)
		if rel == "internal/app/detail_component_reading.go" && fn.Name.Name == "archiveDisplayedFilePose" {
			for _, guard := range []string{"display != p.detailSnapshot", "!display.loadingSnapshot", "p.currentPath != display.currentPath", "p.bodyDocumentVersion != display.bodyDocumentVersion", "p.fileBodyComponentPose()", "display.installBodyComponentPose(report)"} {
				if !strings.Contains(body, guard) {
					issue("snapshot reading guard missing " + guard)
				}
			}
		}
		if strings.HasPrefix(rel, "internal/app/filebody_") {
			required := map[string][]string{
				"consumeFileBodyReport":   {"report.Token != f.token", "!f.page.bodySource.native.Owns(report.Mount)", "!f.page.acceptsBodyPose(report)", "report.Scene != f.scene", "report.DocumentID != f.document", "!a.fileBodyFrameValid(f)", "action.Token != original", "f.requests[action.Key]", "a.ExecuteUICommand"},
				"bindFileBodySource":      {"f.repoLifetime, f.pageLifetime", "a.fileBodyUI.Source(f.scene)"},
				"fileBodyComponentPose":   {"p.bodySource.native.Read()", "p.acceptsBodyPose(report)"},
				"acceptsBodyPose":         {"p.bodySource.owner != p", "p.bodySourceModel != p.body", "!p.bodyRepoLifetime.Current()", "!p.bodyPageLifetime.Current()", "!p.bodySource.native.Owns(report.Mount)", "report.Scene != p.bodySource.scene", "report.DocumentID != p.bodySource.document", "report.ReadingVersion != p.bodyReadingVersion", "validFileBodyPose"},
				"fileBodyReadCurrent":     {"plan.resources.binding == nil", "plan.guard.matches(a.liveOpenPageGuard(plan.owner, p))", "sameReadComparison(p.repo, plan.repo, plan.comparison, plan.scope)", "fileBodyPoseKey(p) == plan.sourceKey", "p.fileJob.seq == plan.generation", "a.commands.active == plan.execution", "a.commands.activeTask == plan.task", "a.taskBinding == plan.resources.binding"},
				"publishCommandFileBody":  {"!a.fileBodyReadCurrent(plan)", "plan.execution == nil", "plan.task == nil", "!fileBodyResultMatches(plan, result)", "plan.task.kernel.commit"},
				"readSnapshotFileBody":    {"origin.execution != nil", "origin.task != nil", "!a.pageRestoreContinuationCurrent(origin)", "plan.snapshot, plan.resources = origin.snapshot, origin.resources"},
				"installSnapshotFileBody": {"!a.fileBodyReadCurrent(plan)", "plan.execution != nil", "plan.task != nil", "plan.snapshot == nil", "!fileBodyResultMatches(plan, result)", "a.installFileBodyResult(plan, result)"},
			}
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					issue("source or result guard missing " + fn.Name.Name + ":" + guard)
				}
			}
		}
		if rel == "internal/app/filebody_host.go" && fn.Name.Name == "consumeFileBodyReport" {
			guard := strings.Index(body, "!f.page.bodySource.native.Owns(report.Mount)")
			for _, effect := range []string{"a.registerNativeInput(", "a.keyboardUI.RegisterOverlay(", "f.page.installBodyComponentPose("} {
				at := strings.Index(body, effect)
				if at >= 0 && (guard < 0 || at < guard) {
					issue("registers input or reading before mount validation")
				}
			}
			resize := strings.Index(body, `a.invokeReadingPresentation(f.page, "layout.resize"`)
			for _, check := range []string{"if !a.fileBodyFrameValid(f)", `values.Disabled || values.Kind != "diff" || f.model.Options().Layout != 0`} {
				if at := strings.LastIndex(body, check); resize >= 0 && (at < guard || guard < 0 || at > resize) {
					issue("Diff resize requires current split document")
				}
			}
		}
		if rel == "internal/app/filebody_reading.go" && slices.Contains([]string{"captureBodyComponentPose", "installBodyComponentPose", "mergeBodyPose"}, fn.Name.Name) {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						target := nodePublicationText(lhs)
						if strings.HasPrefix(target, "p.") && target != "p.imageX" && target != "p.imageY" {
							issue("primitive capture writes business state")
						}
					}
				case *ast.CallExpr:
					if !slices.Contains([]string{"p.fileBodyComponentPose", "p.installBodyComponentPose", "p.mergeBodyPose", "p.body.Reading", "p.hasSource", "p.hasDiff", "mergeDiagnosticComponentReading", "p.body.Install"}, callName(x.Fun)) {
						issue("primitive capture calls unbounded helper")
					}
				case *ast.FuncLit, *ast.GoStmt:
					issue("primitive capture hides authority")
				}
				return true
			})
		}
	}
}
