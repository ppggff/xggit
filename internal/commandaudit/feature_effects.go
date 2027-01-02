package commandaudit

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"xggit/internal/appsource"
)

// featureEffects lists the methods with which a feature asks its host to act,
// or whether it may, without handing over an execution, and the functions that
// call each. No receipt would show such a call. A method that answers nothing
// but an error is refused until it is listed. One that acts and also answers
// something looks like a query: list it when it is declared.
var featureEffects = map[string][]string{
	"blame.Host.SetState":                 {"feature/blame/commands.go:*selecting.Apply", "feature/blame/commands.go:openOrigin"},
	"blame.Host.StopOpening":              {"feature/blame/commands.go:*selecting.Apply"},
	"body.DocumentHost.InstallReader":     {"feature/body/reader.go:*readerEdit.Apply"},
	"body.DocumentHost.LoadMore":          {"feature/body/read.go:*loading.Apply"},
	"body.Host.CaptureBody":               {"feature/body/commands.go:prepare", "feature/body/read.go:prepareLoad"},
	"body.SelectionHost.HandoffFileInput": {"feature/body/selection.go:prepareSelect"},
	"browse.Settings.SaveVisits":          {"feature/browse/engine.go:*Engine.remember"},
	"catalog.Host.Rename": {
		"feature/catalog/edit.go:*Edit.Install",
		"feature/catalog/engine.go:*Engine.Restore",
		"feature/catalog/submission.go:Settled.Install",
		"feature/catalog/window.go:*Change.Install",
	},
	"catalog.Host.ShowFront":         {"feature/catalog/window.go:*Change.Apply"},
	"catalog.Sessions.CanRebind":     {"feature/catalog/sessions.go:changeSourceSettings", "feature/catalog/sessions.go:selectSource"},
	"cli.Clients.RegisterCLIAuthor":  {"feature/cli/connection.go:Serve"},
	"cli.Clients.RenameCLIAuthor":    {"feature/cli/connection.go:Serve"},
	"compare.Display.ShowCommit":     {"feature/compare/commands.go:*inspecting.Apply"},
	"compare.Display.ShowCompared":   {"feature/compare/commands.go:*inspecting.Apply"},
	"compare.Display.ShowConfigured": {"feature/compare/commands.go:*configuring.Apply"},
	"compare.Host.Front":             {"feature/compare/commands.go:*inspecting.Apply", "feature/compare/commands.go:inspect"},
	"compare.Host.Settle": {
		"feature/compare/commands.go:configure",
		"feature/compare/commands.go:inspect",
		"feature/compare/commands.go:swap",
	},
	"connections.Catalog.SyncGit":      {"feature/connections/git.go:*verification.publish"},
	"connections.Catalog.Verifying":    {"feature/connections/profile.go:*profiling.Apply"},
	"connections.Host.Background":      {"feature/connections/engine.go:*Engine.VerifyStartup"},
	"connections.Settings.SaveGit":     {"feature/connections/git.go:prepareConfigure"},
	"connections.Settings.SaveServers": {"feature/connections/ssh.go:prepareServer"},
	"detail.Host.CaptureDetail":        {"feature/detail/commands.go:layout", "feature/detail/commands.go:prepare"},
	"discussion.Host.Handoff":          {"feature/discussion/prepare.go:Resolve", "feature/discussion/view.go:*Change.prepareView"},
	"export.Host.Retry":                {"feature/export/saving.go:*Saving.Apply"},
	"export.Host.Tell":                 {"feature/export/saving.go:*Saving.install"},
	"favorites.Host.Ready":             {"feature/favorites/change.go:admit"},
	"favorites.Host.Settle":            {"feature/favorites/change.go:*change.Apply"},
	"files.ListHost.InstallFileList": {
		"feature/files/commands.go:*listing.show",
		"feature/files/folders.go:*folding.Apply",
		"feature/files/folders.go:*folding.publishFolder",
	},
	"files.ListHost.ReleaseFileFocus": {"feature/files/commands.go:*listing.Apply"},
	"files.ListHost.SetFolderRead": {
		"feature/files/commands.go:*listing.list",
		"feature/files/commands.go:*listing.stop",
		"feature/files/commands.go:*subject.settle",
		"feature/files/folders.go:*folding.Apply",
		"feature/files/folders.go:*folding.leave",
		"feature/files/folders.go:*folding.load",
		"feature/files/folders.go:*folding.stopAll",
	},
	"interface.SetColumns":                  {"feature/columns.go:*arrangement[H].Apply"},
	"logs.Host.Background":                  {"feature/logs/watch.go:*Engine.Resume", "feature/logs/watch.go:*Engine.pulse"},
	"logs.Host.Post":                        {"feature/logs/watch.go:*Engine.schedule"},
	"pages.Destination.Artifact":            {"feature/pages/results.go:artifactRequest.prepare"},
	"pages.Destination.Code":                {"feature/pages/results.go:Code"},
	"pages.Destination.File":                {"feature/pages/files.go:File"},
	"pages.Destination.Match":               {"feature/pages/results.go:openMatch"},
	"pages.Destination.Module":              {"feature/pages/files.go:Submodule"},
	"pages.Destination.Pin":                 {"feature/pages/results.go:pin"},
	"pages.Destination.Reload":              {"feature/pages/read.go:refresh", "feature/pages/read.go:retry"},
	"pages.Destination.Replay":              {"feature/pages/results.go:replay"},
	"pages.Destination.Results":             {"feature/pages/results.go:selection"},
	"pages.Destination.Stash":               {"feature/pages/files.go:Stash"},
	"pages.Destination.Working":             {"feature/pages/read.go:Working"},
	"pages.Destination.Worktree":            {"feature/pages/read.go:Worktree"},
	"pages.Locations.Match":                 {"feature/pages/results.go:openMatch"},
	"pages.Source.CaptureArtifact":          {"feature/pages/results.go:artifactRequest.prepare"},
	"pages.Source.CaptureMessage":           {"feature/pages/results.go:openMatch"},
	"pages.Source.CaptureRecord":            {"feature/pages/results.go:replay"},
	"pages.Source.RetryGuard":               {"feature/pages/read.go:retry"},
	"palette.Host.Capture":                  {"feature/palette/editor.go:Window.editSource", "feature/palette/output.go:output"},
	"restart.Host.Checkpoint":               {"feature/restart/restart.go:*restart.request"},
	"restart.Host.EndUndos":                 {"feature/restart/restart.go:*restart.request"},
	"restart.Host.Post":                     {"feature/restart/restart.go:*restart.request"},
	"restart.Host.SaveSettings":             {"feature/restart/restart.go:*restart.request"},
	"restart.Runtime.OnQuit":                {"feature/restart/restart.go:*restart.request"},
	"restart.Runtime.RequestQuit":           {"feature/restart/restart.go:*restart.request"},
	"restart.Runtime.RequestUpdateRelaunch": {"feature/restart/restart.go:*restart.request"},
	"restart.Task.Begin":                    {"feature/restart/restart.go:*restart.Apply"},
	"restart.Task.Close":                    {"feature/restart/restart.go:*restart.release"},
	"restart.Task.Commit":                   {"feature/restart/restart.go:*restart.record"},
	"restart.Task.Finish":                   {"feature/restart/restart.go:*restart.finish"},
	"restart.Task.Report":                   {"feature/restart/restart.go:*restart.record"},
	"search.PageActions.SetState":           {"feature/search/select.go:*selecting.Apply"},
	"search.PageActions.StopOpening":        {"feature/search/select.go:*selecting.Apply"},
	"search.RecordStore.Ready":              {"feature/search/manage.go:prepareManage"},
	"search.RecordStore.Save":               {"feature/search/manage.go:*manage.Apply"},
	"sequence.Coordinator.CancelChild":      {"feature/sequence/finish.go:*Driver.Stop"},
	"sequence.Coordinator.CloseFrame":       {"feature/sequence/finish.go:*Driver.finishFrame"},
	"sequence.Coordinator.Committed":        {"feature/sequence/advance.go:*Driver.resume", "feature/sequence/driver.go:*Driver.Capture"},
	"sequence.Coordinator.Complete":         {"feature/sequence/finish.go:*Driver.finish"},
	"sequence.Coordinator.Invoke":           {"feature/sequence/advance.go:*Driver.advance"},
	"sequence.Coordinator.OpenFrame":        {"feature/sequence/driver.go:*Driver.newFrame"},
	"sequence.Coordinator.Post":             {"feature/sequence/advance.go:*Driver.Schedule"},
	"settings.Git.Forget":                   {"feature/settings/edit.go:*change.Apply"},
	"settings.Store.Save":                   {"feature/settings/titlebar.go:*bar.Apply", "feature/settings/titlebar.go:*zoom.Apply"},
	"sidebar.Host.Install":                  {"feature/sidebar/configure.go:*configure.Apply"},
	"sidebar.Host.Ready":                    {"feature/sidebar/configure.go:prepareConfigure"},
	"sidebar.Host.Settle":                   {"feature/sidebar/configure.go:*configure.Apply"},
	"tag.Host.Leave":                        {"feature/tag/open.go:Prepare"},
	"tag.Host.Remember":                     {"feature/tag/open.go:*Open.Apply"},
	"theme.Host.Repaint": {
		"feature/theme/edit.go:*change.Apply",
		"feature/theme/edit.go:*typing.Apply",
		"feature/theme/transfer.go:*importer.publish",
	},
	"theme.Settings.Save":                           {"feature/theme/edit.go:*change.Apply"},
	"theme.Settings.Show":                           {"feature/theme/engine.go:*Engine.install"},
	"updates.Host.Announce":                         {"feature/updates/schedule.go:*Engine.record"},
	"updates.Host.Check":                            {"feature/updates/schedule.go:*Engine.checkItself"},
	"updates.Host.Checkpoint":                       {"feature/updates/install.go:installHost.Checkpoint"},
	"updates.Host.Post":                             {"feature/updates/schedule.go:*Engine.Reschedule"},
	"workspace.RecoveryStore.ClearPairedSnapshot":   {"feature/workspace/persistence.go:Recover", "feature/workspace/persistence.go:SaveNow"},
	"workspace.RecoveryStore.RecoverPairedSnapshot": {"feature/workspace/persistence.go:Recover"},
	"workspace.RecoveryStore.Save":                  {"feature/workspace/persistence.go:Recover", "feature/workspace/persistence.go:SaveNow"},
}

// featureAnswers speak for the running execution that the host bound them to.
var featureAnswers = []string{featurePackage + ".Answer", featurePackage + ".Publication"}

// actsAlone reports a method that answers nothing but an error and receives no
// execution: what it is called for is its effect.
func actsAlone(sig *types.Signature) bool {
	for param := range sig.Params().Variables() {
		if typeName(param.Type()) == executionPackage+".Execution" {
			return false
		}
	}
	answers := sig.Results()
	return answers.Len() == 0 || answers.Len() == 1 && types.Identical(answers.At(0).Type(), types.Universe.Lookup("error").Type())
}

func checkFeatureEffects(r *Report, packages []*appsource.Package) {
	eachFeatureEffect(packages, func(caller, method string) {
		if !slices.Contains(featureEffects[method], caller) {
			r.Violations = append(r.Violations, "feature has its host act outside a listed step: internal/"+caller+":"+method)
		}
	})
}

func eachFeatureEffect(packages []*appsource.Package, visit func(caller, method string)) {
	for _, pkg := range packages {
		for _, file := range pkg.Files {
			rel := pkg.File(pkg.FileSet.PositionFor(file.Pos(), false).Filename)
			if !featureExecution(rel) {
				continue
			}
			for _, decl := range file.Decls {
				caller := strings.TrimPrefix(rel, "internal/") + ":"
				if fn, ok := decl.(*ast.FuncDecl); ok {
					caller += FunctionName(pkg.FileSet, fn)
				}
				ast.Inspect(decl, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.SelectorExpr:
						if method := hostEffect(pkg.Info.Selections[n]); method != "" {
							visit(caller, method)
						}
					case *ast.CallExpr:
						if callee := handedOut(pkg.Info, n); callee != "" {
							visit(caller, "passed to "+callee)
						}
					}
					return true
				})
			}
		}
	}
}

// hostEffect names the interface method that s selects if the method acts
// alone or is listed. An interface is judged by where it is declared, so that
// another name for a host, or none, changes nothing. A method that a struct
// gets from an interface it embeds is that interface's.
func hostEffect(s *types.Selection) string {
	if s == nil || s.Kind() == types.FieldVal {
		return ""
	}
	sig, holder := s.Obj().Type().(*types.Signature), s.Recv()
	if !types.IsInterface(holder) {
		if holder = sig.Recv().Type(); !types.IsInterface(holder) {
			return ""
		}
	}
	method := "interface"
	if named, ok := types.Unalias(holder).(*types.Named); ok {
		name := typeName(named)
		if named.Obj().Pkg() == nil || !strings.HasPrefix(named.Obj().Pkg().Path(), "xggit/") || slices.Contains(featureAnswers, name) {
			return ""
		}
		if method, ok = strings.CutPrefix(name, featurePackage+"/"); !ok {
			method = strings.TrimPrefix(name, "xggit/")
		}
	}
	if method += "." + s.Obj().Name(); featureEffects[method] == nil && !actsAlone(sig) {
		return ""
	}
	return method
}

// handedOut names a function outside the features that call passes one of their
// interfaces to. What it does with it would not be seen here.
func handedOut(info *types.Info, call *ast.CallExpr) string {
	var callee types.Object
	switch fun := ast.Unparen(call.Fun).(type) {
	case *ast.SelectorExpr:
		callee = info.Uses[fun.Sel]
	case *ast.Ident:
		callee = info.Uses[fun]
	}
	if callee == nil || callee.Pkg() == nil || callee.Pkg().Path() == featurePackage || strings.HasPrefix(callee.Pkg().Path(), featurePackage+"/") {
		return ""
	}
	for _, arg := range call.Args {
		if named, ok := types.Unalias(info.TypeOf(arg)).(*types.Named); ok && types.IsInterface(named) && strings.HasPrefix(typeName(named), featurePackage+"/") {
			return callee.Pkg().Path() + "." + callee.Name()
		}
	}
	return ""
}
