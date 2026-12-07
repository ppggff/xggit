package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func fileTreeHostSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "file tree "+reason+": "+rel) }
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && slices.Contains([]string{"selectUserFile", "syncDirectories", "bindFileTree", "fileTreeCandidate", "fileTreeCandidateArguments", "applyFileTreeCandidate", "resetFileTreeComponent", "filesUICommand", "submitFileFilter", "directoryStatus", "fileStatsView", "fileStatsColumnWidth"}, id.Name) {
				issue("retired tree authority returned")
			}
			if st, ok := n.(*ast.TypeSpec); ok && st.Name.Name == "page" {
				if fields, ok := st.Type.(*ast.StructType); ok {
					for _, field := range fields.Fields.List {
						if strings.Contains(nodePublicationText(field.Type), "OutlineState") {
							issue("page holds native writable tree")
						}
					}
				}
			}
			return true
		})
		if fn == nil {
			continue
		}
		body := nodePublicationText(fn.Body)
		calls := map[ast.Expr]bool{}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				calls[call.Fun] = true
			}
			return true
		})
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if selector, ok := n.(*ast.SelectorExpr); ok {
				allowed := true
				switch selector.Sel.Name {
				case "NewMenuReader":
					if nodePublicationText(selector.X) != "filetreecommand" {
						return true
					}
					allowed = rel == "internal/app/filetree_reading.go" && fn.Name.Name == "filesView"
				case "maintainDirectoryReads":
					allowed = rel == "internal/app/workspace_state.go" && fn.Name.Name == "beginWorkspaceFrame"
				case "installDirectoryDerivedRead":
					allowed = rel == "internal/app/directory_derived_read.go" && fn.Name.Name == "maintainDirectoryReads"
				default:
					return true
				}
				if !allowed || !calls[selector] {
					issue("derived read escapes concrete lifecycle")
				}
			}
			return true
		})
		required := map[string][]string{
			"fileTreeRowMenu":             {"p.fileMap[target]", "!copyPathKnown(p, target)", "!a.fileTreeFrameValid(f)", "f.requests = map[string]UICommandRequest{}"},
			"fileTreeFrameValid":          {"a.current() == f.owner", "f.owner.current() == f.page", "f.guard.matches", "f.token == a.fileTreeFrameToken"},
			"consumeFileTreeReport":       {"report.Scene != f.scene", "!a.fileTreeFrameValid(f)", "action.Token != original", "action.Dispatch(port)", "source: action.Source"},
			"execute":                     {"!m.app.fileTreeFrameValid(m.frame)", "request.Source = m.source", "m.app.ExecuteUICommand(request)"},
			"submit":                      {"m.frame.guard.Owner.PageID", "m.frame.guard.Owner.RepoIdentity", "m.execute(UICommandRequest{"},
			"Choose":                      {"requests[key]", "m.app.fileTreeRowMenu(m.frame, row)", "m.execute(request)"},
			"filesComponentPose":          {"p.restoreReading != nil", "p.filesSourceOwner != p", "p.filesSource.Read()", "report.Scene != p.filesSourceScene", "report.Rows != fileTreeRowsToken(p)", "report.Reading.Version != p.filesReadingVersion", "validHistoryCoordinate"},
			"directoryDerivedCurrent":     {"read.run == a.commandRun()", "p.directoryRead == read", "p.treeJob.seq == read.generation", "a.foregroundPage(v.owner, p)", "read.focus == a.navigationFocus()", "directoryExpanded(p, read.dir)", "v.guard.matches(a.directoryGuard(v, nil))", "read.configuration == a.directoryConfiguration(p)"},
			"installDirectoryDerivedRead": {"!a.directoryDerivedCurrent(read)", "p.treeJob.seq == read.generation", "p.directoryRead = nil", "p.publishDirectory(next)"},
			"maintainDirectoryReads":      {"!a.directoryDerivedCurrent(read)", "p.treeJob.stop()", "a.snapshotReadResources", "resources.err = nil", "resources.binding == nil", "a.runTask(nil, nil, &p.treeJob", "a.installDirectoryDerivedRead(read, nil, preparationErr)", "a.installDirectoryDerivedRead(read, entries, err)", "read.generation = p.treeJob.seq"},
			"startDirectoryRead":          {"e == nil || e.directory != v || e.kernel == nil", "a.withLocationBinding(e,", `a.commitDirectory(e, "directory.metadata.loaded"`, `a.commitDirectory(e, "directory.metadata.failed"`},
		}
		if slices.Contains([]string{"internal/app/filetree_reading.go", "internal/app/filetree_projection.go", "internal/app/filetree_host.go", "internal/app/directory_derived_read.go", "internal/app/directory_read_execution.go"}, rel) {
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					issue("original source or result guard missing " + fn.Name.Name + ":" + guard)
				}
			}
		}
		if rel == "internal/app/filetree_reading.go" && fn.Name.Name == "captureFilesComponentPose" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						target := nodePublicationText(lhs)
						if strings.HasPrefix(target, "p.") && !slices.Contains([]string{"p.filesPosition", "p.filesAnchor", "p.filesPositionKnown"}, target) {
							issue("primitive capture writes business state")
						}
					}
				case *ast.CallExpr:
					if !slices.Contains([]string{"p.fileTreeViewport", "p.filesComponentPose"}, callName(x.Fun)) {
						issue("primitive capture calls unbounded helper")
					}
				case *ast.FuncLit, *ast.GoStmt:
					issue("primitive capture hides authority")
				}
				return true
			})
		}
		if rel == "internal/app/restore.go" && fn.Name.Name == "capturePage" && (strings.Contains(body, "reading.Files = stdwidgets.ListPosition{}") || strings.Contains(body, "reading.Files = ui.ListPosition{}")) && !strings.Contains(body, `reading.FilesAnchor = ""`) {
			issue("pending snapshot retains former anchor")
		}
		if fn.Name.Name == "filesView" && rel == "internal/app/filetree_reading.go" || fn.Name.Name == "endWorkspaceFrame" && rel == "internal/app/workspace_state.go" {
			release, capture := strings.Index(body, "a.fileTreeUI.ReleaseScenes("), strings.Index(body, "a.fileTreeMounted.captureFilesComponentPose()")
			if release >= 0 && (capture < 0 || capture > release) {
				issue("native release precedes primitive capture")
			}
		}
	}
}
