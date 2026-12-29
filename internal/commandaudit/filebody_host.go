package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func fileBodyHostSource(r *Report, rel string, file *ast.File) {
	if rel == "internal/feature/body/pose.go" {
		auditBodyPose(r, rel, file)
		return
	}
	if rel == "internal/feature/body/events.go" {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "SplitValue" {
				continue
			}
			if fn.Body == nil || len(fn.Body.List) != 3 || strings.Join(strings.Fields(nodePublicationText(fn.Body.List[0])), " ") != `if v.SplitPercent == 0 { return "", nil }` || strings.Join(strings.Fields(nodePublicationText(fn.Body.List[1])), " ") != `if values.Disabled || values.Kind != "diff" || layout != 0 { return "", fmt.Errorf("Diff 分隔线来源已变化") }` {
				r.Violations = append(r.Violations, "file body Diff resize requires current split document: "+rel)
			}
		}
		return
	}
	if !application(rel) {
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
				"installBodyComponentPose": {"internal/app/filebody_reading.go:captureBodyComponentPose", "internal/app/filebody_host.go:consumeFileBodyReport", "internal/app/detail_requests.go:archiveDisplayedFilePose"},
				"readCommandFileBody":      {"internal/app/app.go:loadFileLimit", "internal/app/artifact_pages.go:loadArtifact"},
				"readSnapshotFileBody":     {"internal/app/page_restore_read.go:restoreArtifactPage", "internal/app/page_restore_read.go:restoreDetailPage"},
				"beginFileBodyRead":        {"internal/app/filebody_result.go:readCommandFileBody", "internal/app/filebody_result.go:readSnapshotFileBody"},
				"publishFileBody":          {"internal/app/filebody_result.go:beginFileBodyRead"},
				"installFileBodyResult":    {"internal/app/filebody_result.go:publishFileBody"},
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
		if rel == "internal/app/detail_requests.go" && fn.Name.Name == "archiveDisplayedFilePose" {
			for _, guard := range []string{"display != p.detail.shown", "!display.loadingSnapshot", "p.CurrentPath() != display.CurrentPath()", "p.bodyDocumentVersion != display.bodyDocumentVersion", "p.fileBodyComponentPose()", "display.installBodyComponentPose(report)"} {
				if !strings.Contains(body, guard) {
					issue("snapshot reading guard missing " + guard)
				}
			}
		}
		if strings.HasPrefix(rel, "internal/app/filebody_") {
			required := map[string][]string{
				"consumeFileBodyReport": {"report.Token != f.token", "!f.page.bodySource.native.Owns(report.Mount)", "!f.page.acceptsBodyPose(report)", "report.Scene != f.scene", "report.DocumentID != f.document", "!a.fileBodyFrameValid(f)", "action.Token != original", "f.requests[action.Key]", "a.ExecuteUICommand"},
				"bindFileBodySource":    {"f.repoLifetime, f.pageLifetime", "a.fileBodyUI.Source(f.scene)"},
				"fileBodyComponentPose": {"p.bodySource.native.Read()", "p.acceptsBodyPose(report)"},
				"acceptsBodyPose":       {"p.bodySource.owner != p", "p.bodySourceModel != p.fileBody.Model()", "!p.bodyRepoLifetime.Current()", "!p.bodyPageLifetime.Current()", "!p.bodySource.native.Owns(report.Mount)", "report.Scene != p.bodySource.scene", "report.DocumentID != p.bodySource.document", "report.ReadingVersion != p.bodyViewport.Version()", "p.fileBody.AcceptsPose(report.Reading, report.ImageX, report.ImageY)"},
				"publishFileBody":       {"if (plan.execution != nil || result.Failure == nil) && !plan.input.Matches(plan.repo, plan.resources.binding, result) {"},
				"readSnapshotFileBody":  {"origin.execution != nil", "origin.task != nil", "!a.pageRestoreContinuationCurrent(origin)", "plan.snapshot, plan.resources = origin.snapshot, origin.resources"},
			}
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					issue("source or result guard missing " + fn.Name.Name + ":" + guard)
				}
			}
		}
		if rel == "internal/app/filebody_host.go" && fn.Name.Name == "consumeFileBodyReport" {
			guard := strings.Index(body, "!f.page.bodySource.native.Owns(report.Mount)")
			for _, effect := range []string{"a.registerNativeInput(", "a.keyboardUI.RegisterOverlay(", "f.page.installBodyComponentPose(", "f.page.bodyViewport.Acknowledge("} {
				at := strings.Index(body, effect)
				if at >= 0 && (guard < 0 || at < guard) {
					issue("registers input or reading before mount validation")
				}
			}
			resize := strings.Index(body, `a.invokeReadingPresentation(f.page, "layout.resize"`)
			if resize >= 0 && !strings.Contains(strings.Join(strings.Fields(body), " "), `value, err := feedback.SplitValue(&values, f.model.Options().Layout) if err != nil { return err } r := a.invokeReadingPresentation(f.page, "layout.resize", "button", splitInput{Panel: "diff-sides", Value: value})`) {
				issue("Diff resize ignores checked value or error")
			}
			for _, check := range []string{"if !a.fileBodyFrameValid(f)", "value, err := feedback.SplitValue(&values, f.model.Options().Layout)"} {
				if at := strings.LastIndex(body, check); resize >= 0 && (at < guard || guard < 0 || at > resize) {
					issue("Diff resize requires current split document")
				}
			}
		}
		if rel == "internal/app/filebody_reading.go" && slices.Contains([]string{"captureBodyComponentPose", "installBodyComponentPose"}, fn.Name.Name) {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						target := nodePublicationText(lhs)
						if strings.HasPrefix(target, "p.") && target != "p.fileBody" {
							issue("primitive capture writes business state")
						}
					}
				case *ast.CallExpr:
					if !slices.Contains([]string{"p.fileBodyComponentPose", "p.installBodyComponentPose", "p.fileBody.WithPose"}, callName(x.Fun)) {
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

// A native placement may replace coordinates and selections only. Keep
// the old primitive call restrictions on both sides of the package boundary.
func auditBodyPose(r *Report, rel string, file *ast.File) {
	issue := func(reason string) { r.Violations = append(r.Violations, "file body "+reason+": "+rel) }
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		switch fn.Name.Name {
		case "WithPose", "ReadingAt":
		default:
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, lhs := range x.Lhs {
					name := nodePublicationText(lhs)
					if !slices.Contains([]string{"s", "s.pose", "v", "value", "value.Code", "value.Diff.Sides[i]", "value.Diff.Y", "value.Diff.OldActive", "value.Diff.Selected", "value.Diff.HasSelection"}, name) {
						issue("primitive placement writes business state")
					}
				}
			case *ast.CallExpr:
				if !slices.Contains([]string{"s.At", "s.ReadingAt", "s.Reading", "s.model.HasPatch", "s.model.HasSource", "readingcontrol.Placed"}, callName(x.Fun)) {
					issue("primitive placement calls unbounded helper")
				}
			case *ast.FuncLit, *ast.GoStmt:
				issue("primitive placement hides authority")
			}
			return true
		})
	}
}
