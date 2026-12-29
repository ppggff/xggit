package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func fileTreeHostSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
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
					allowed = rel == "internal/app/workspace_frame.go" && fn.Name.Name == "beginWorkspaceFrame"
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
			"fileTreeRowMenu":             {"p.files.RowMenu(target, files.RowContext{", "return copyPathKnown(p, path)", "return a.fileTreeFrameValid(f)", "copyPathValues(p, path)", "p.LocationFor(p.repo, file, side).Target(history)", "pages.ValidFile(p.repo.EmptyTree, rev, path)"},
			"fileTreeFrameValid":          {"a.current() == f.owner", "f.owner.current() == f.page", "f.guard.Matches", "f.token == a.fileTreeFrameToken"},
			"consumeFileTreeReport":       {"files.Admit(f.scene, report.Scene, f.page != nil && f.page.loadingSnapshot", "a.foregroundPage(f.owner, f.page) && f.scene == a.fileTreeScene(f.owner, f.page)", "f.page.files.AcceptsPose(f.page.commandInstance, report.Rows, report.Reading, meta.PendingRestore)", "!a.fileTreeFrameValid(f)", "return a.fileTreeFrameValid(f)", "action.Dispatch(port)", "source: action.Source", "events.Deliver(report.Actions, report.Error)", "f.token = a.fileTreeFrameToken(f.owner, f.page)"},
			"execute":                     {"!m.app.fileTreeFrameValid(m.frame)", "request.Source = m.source", "m.app.ExecuteUICommand(request)"},
			"submit":                      {"input.WithOwner(cmdexec.Address{", "m.frame.guard.Owner.PageID", "m.frame.guard.Owner.RepoIdentity", "m.execute(UICommandRequest{"},
			"Choose":                      {"m.frame.actions.Choice(key, row,", "m.app.fileTreeRowMenu(m.frame, row)", "m.execute(UICommandRequest{Version: UICommandSchema, ID: action.Command, Arguments: action.Arguments})"},
			"filesComponentPose":          {"p.detail.PlacePending()", "p.filesSource.owner != p", "p.filesSource.native.Read()", "report.Scene != p.filesSource.scene", "!p.files.AcceptsPose(p.commandInstance, report.Rows, report.Reading, p.restoreUnfinished() || p.detail.PlacePending())"},
			"directoryDerivedCurrent":     {"read.run == a.commandRun()", "p.directoryRead == read", "p.treeJob.Seq == read.generation", "a.foregroundPage(read.owner, p)", "read.focus == a.navigationFocus()", "read.query.Current(p.files, p.Mode(), p.info.Hidden(),", "return a.directoryConfiguration(p)"},
			"installDirectoryDerivedRead": {"!a.directoryDerivedCurrent(read)", "p.treeJob.Seq == read.generation", "p.directoryRead = nil", "p.files = p.listedFiles().WithDirectory(next, true)", "read.query.Result(p.files.Directory(), entries, err)"},
			"maintainDirectoryReads":      {"!a.directoryDerivedCurrent(read)", "p.treeJob.Stop()", "a.snapshotReadResources", "resources.err = nil", "resources.binding == nil", "a.runTask(nil, nil, &p.treeJob", "a.installDirectoryDerivedRead(read, nil, preparationErr)", "a.installDirectoryDerivedRead(read, entries, err)", "read.generation = p.treeJob.Seq", "p.files.NextFolder(files.FolderDemand{", "plan.Stop", "plan.Query(host, a.directoryConfiguration(p))", "source.Folder(ctx, dir)"},
		}
		if rel == "internal/feature/files/folders.go" {
			required = map[string][]string{
				"load":          {"h.List().Worker(e, slot)", "Binding: v.binding", "v.publishFolder(e, answer, folder, found, err)", "v.settle(slot, true)"},
				"publishFolder": {"v.here()", "!v.guard.Matches(live)", "answer.Commit(", "v.h.List().InstallFileList(s)", "directory.metadata.loaded", "directory.metadata.failed"},
				"TaskGuard":     {"v.here()", "tree-job", "Generation: generation"},
			}
		}
		if rel == "internal/feature/files/derived.go" {
			required = map[string][]string{
				"Current":    {"mode == 1", "s.Directory() != nil", "!s.Options().Whole()", "!s.Reading().Paused", "!s.Hidden()", "!panelHidden", "s.Expanded(q.folder)", "q.browsed.Current()", "q.configuration == configuration()"},
				"Query":      {"browsed: Browse(h)", "folder: p.Folder", "configuration: configuration"},
				"NextFolder": {"d.Loading", "d.Mode != 1", "s.Directory() == nil", "s.Options().Whole()", "d.Detail", "d.Selection", "d.Restoring", "s.Hidden()", "d.PanelHidden", "d.Busy", "!r.All && !r.Retry && !s.Expanded(r.Folder)", "s.Reading().Paused", "!d.Window", "s.Unread()"},
				"Result":     {"next.WithFailure(q.folder, err.Error())", "next.WithFolder(q.folder, entries)"},
			}
		}
		if rel == "internal/feature/files/row_menu.go" {
			required = map[string][]string{
				"RowMenu": {"s.Listed(target)", "!c.Known(target) || c.Loading || !c.Valid()", "menu := Actions{}", "c.Destination(file, side, true)", "c.Destination(file, side, false)", "args.Repository, args.Page = c.Repository, c.Page"},
			}
		}
		if rel == "internal/feature/files/events.go" {
			required = map[string][]string{
				"Admit":       {"reported != scene", "if loading", "!foreground()", "!active"},
				"AcceptsPose": {"rows == s.Rows(instance)", "r.Version == s.Place().Version", "r.Position.Row >= 0", "viewstate.ValidCoordinate(r.Position.Offset)", "pending && s.Tree().RootCount() == 0"},
				"Deliver":     {"action.Scene != m.Scene || action.Token != m.Token || !m.Current()", "action.Source != \"button\" && action.Source != \"menu\"", "m.Dispatch(action)", "m.Advance()"},
				"BoundTarget": {"Repository: owner.RepoIdentity", "Page: owner.PageID"},
				"Choice":      {"a = describe(row)", "a[key]", "if !ok"},
			}
		}
		if rel == "internal/app/filetree_host.go" && (fn.Name.Name == "Filter" || fn.Name.Name == "SearchAll") {
			required[fn.Name.Name] = []string{"files.BoundTarget(m.frame.guard.Owner)"}
		}
		if slices.Contains([]string{"internal/feature/files/events.go", "internal/feature/files/row_menu.go", "internal/feature/files/derived.go", "internal/feature/files/folders.go", "internal/app/filetree_reading.go", "internal/app/filetree_projection.go", "internal/app/filetree_host.go", "internal/app/directory_derived_read.go"}, rel) {
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					issue("original source or result guard missing " + fn.Name.Name + ":" + guard)
				}
			}
		}
		if rel == "internal/app/filetree_reading.go" && fn.Name.Name == "listedFiles" {
			if !strings.Contains(body, "p.filesComponentPose()") || !strings.Contains(body, "p.files.At(report.Reading.Position, report.Reading.Anchor, true)") {
				issue("unverified component pose")
			}
		}
		if rel == "internal/app/filetree_reading.go" && fn.Name.Name == "captureFilesComponentPose" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						target := nodePublicationText(lhs)
						if strings.HasPrefix(target, "p.") && !slices.Contains([]string{"p.files"}, target) {
							issue("primitive capture writes business state")
						}
					}
				case *ast.CallExpr:
					if !slices.Contains([]string{"p.listedFiles", "p.filesComponentPose"}, callName(x.Fun)) {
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
	}
}
