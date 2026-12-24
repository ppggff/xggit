package commandaudit

import (
	"go/ast"
	"go/token"
	"path"
	"slices"
	"strings"
)

const (
	updatesFeature         = "xggit/internal/feature/updates"
	restartFeature         = "xggit/internal/feature/restart"
	updateExecutionPackage = "xggit/internal/updateexec"
)

// updateSteps keeps each step of an update or a restart with the functions
// that perform it. The features own the steps; the application only gives them
// what they run with. An empty list is for steps that belong to the packages
// below, which have rules of their own.
var updateSteps = map[string]map[string][]string{
	"internal/feature/updates/": {
		"PrepareCheck":         {"check.go:prepareCheck"},
		"ValidCheck":           {"check.go:*check.TaskGuard", "cancel.go:*cancel.valid"},
		"ApplyCheck":           {"check.go:*check.Apply"},
		"RequestCheckCancel":   {"cancel.go:*cancel.Apply"},
		"ReleaseCheck":         {"check.go:*check.Start"},
		"PrepareInstall":       {"install.go:prepareInstall"},
		"ValidInstall":         {"install.go:*install.valid", "cancel.go:*cancel.valid"},
		"ApplyInstall":         {"install.go:*install.Apply"},
		"LockProgress":         {"cancel.go:*cancel.Apply"},
		"RequestInstallCancel": {"cancel.go:*cancel.Apply"},
		"ReleaseInstall":       {"install.go:*install.Start"},
		"PrepareReveal":        {"reveal.go:prepareReveal"},
		"ValidReveal":          {"reveal.go:*reveal.TaskGuard"},
		"ApplyReveal":          {"reveal.go:*reveal.Apply"},
		"ReleaseReveal":        {"reveal.go:*reveal.Start"},
		"Running":              {"cancel.go:*Engine.cancelable", "cancel.go:*cancel.valid"},
		"Capture":              {"confirm.go:*Engine.Confirm"},
		"Bind":                 {"confirm.go:*Confirmation.Run"},
		"Healthy":              {"confirm.go:*Confirmation.Run"},
		"checker":              {"engine.go:*Backend.UpdateChecker"},
		"revealer":             {"engine.go:*Backend.RecoveryRevealer"},
		"backend":              {"engine.go:*Engine.Start", "engine.go:*Engine.Token", "host.go:facts.Backend"},
		"Checkpoint":           {"install.go:installHost.Checkpoint"},
		"Snapshot":             {"install.go:installHost.Snapshot"},
		"Worker":               {"check.go:*check.Apply", "install.go:*install.Apply", "reveal.go:*reveal.Apply"},
		"UpdateChecker":        {}, "RecoveryRevealer": {}, "Install": {}, "Prepare": {}, "PrepareLocal": {}, "StageOnExit": {},
		"CaptureRecovery": {}, "RevealRecovery": {}, "Recover": {}, "Backup": {}, "NewNative": {},
	},
	"internal/feature/restart/": {
		"Prepare":               {"restart.go:prepare"},
		"Launch":                {"restart.go:*restart.quit"},
		"OnQuit":                {"restart.go:*restart.request"},
		"RequestQuit":           {"restart.go:*restart.request"},
		"RequestUpdateRelaunch": {"restart.go:*restart.request"},
		"Checkpoint":            {"restart.go:*restart.request"},
		"SaveSettings":          {"restart.go:*restart.request"},
		"EndUndos":              {"restart.go:*restart.request"},
		"authority":             {"controller.go:*Controller.Allow", "controller.go:*Controller.Token", "controller.go:*Controller.Unavailable", "restart.go:prepare", "restart.go:*restart.current", "restart.go:*restart.request", "restart.go:*restart.quit"},
	},
	"internal/app/": {
		"NewAuthority":            {"native_process_host.go:*App.initRestart"},
		"Allow":                   {"native_process_host.go:*App.initRestart"},
		"Refuse":                  {"native_process_host.go:*App.initRestart"},
		"nativeRestartRuntime":    {"native_process_host.go:*App.initRestart", "native_process_host.go:nativeRestartRuntime.OnQuit", "native_process_host.go:nativeRestartRuntime.RequestQuit", "native_process_host.go:nativeRestartRuntime.RequestUpdateRelaunch"},
		"Relaunch":                {"native_process_host.go:nativeRestartRuntime.RequestUpdateRelaunch"},
		"OnQuit":                  {"native_process_host.go:nativeRestartRuntime.OnQuit"},
		"RequestQuit":             {},
		"RequestUpdateRelaunch":   {},
		"WaitForRestartParent":    {"native_process_host.go:awaitRestartStartup"},
		"awaitRestartStartup":     {"app.go:Run"},
		"initRestart":             {"app.go:Run"},
		"initUpdates":             {"app.go:Run"},
		"prepareApplicationClose": {"app.go:Run"},
		"NewBackend":              {"updates_pages.go:*App.initUpdates"},
		"finishWorkspaceStartup":  {"session.go:*App.nextOpen"},
		"confirmUpdate":           {"updates_pages.go:*App.finishWorkspaceStartup"},
		"captureUpdateStateFiles": {"updates_pages.go:updatesHost.Snapshot"},
		"restartTask":             {"restart_pages.go:restartHost.Task"},
		"PrepareLocal":            {}, "StageOnExit": {}, "CaptureRecovery": {}, "RevealRecovery": {}, "Healthy": {},
	},
}

// controllerCalls says who in the application may do more with updates and
// restarts than ask about them. Everything else on the two is a question.
var controllerCalls = map[string]map[string][]string{
	"updates": {
		"Start":          {"updates_pages.go:*App.initUpdates"},
		"Load":           {"updates_pages.go:*App.initUpdates"},
		"StartChecking":  {"app.go:Run"},
		"Reschedule":     {"reading.go:*App.syncReadingSettings"},
		"WatchInbox":     {"external_host.go:*App.startExternalMonitor"},
		"Confirm":        {"updates_pages.go:*App.confirmUpdate"},
		"Confirmed":      {"updates_pages.go:*App.confirmUpdate"},
		"StopConfirming": {},
		"CheckDue":       {},
		"Stop":           {"app.go:Run"},
	},
	"restarts": {
		"Allow":      {"native_process_host.go:*App.initRestart"},
		"Refuse":     {"native_process_host.go:*App.initRestart"},
		"Closable":   {"restart_pages.go:*App.prepareApplicationClose"},
		"Saved":      {"restart_pages.go:*App.prepareApplicationClose"},
		"Shutdown":   {"app.go:Run"},
		"HandedOver": {"app.go:Run"},
		"Survives":   {"ui_command_execution.go:*App.cancelUICommands"},
	},
}

// updateQueries only answer. They neither change what they describe nor start
// anything.
var updateQueries = map[string][]string{
	"internal/feature/updates/": {"*Engine.Summary", "*Engine.Token", "*Engine.TaskToken", "*Engine.Unavailable", "*Engine.Offers", "*Engine.AvailableVersion", "*Engine.LatestCheck", "*Engine.InstallRunning", "*Engine.Confirming", "*Engine.Panel", "Panel.Resolve"},
	"internal/feature/restart/": {"*Controller.Token", "*Controller.Status", "*Controller.Unavailable", "*Controller.Pending", "*Controller.Survives"},
}

// managerQueries is what the application may do with the update manager it
// holds.
var managerQueries = []string{"Close", "Load", "Metadata"}

func updateAuthority(r *Report, fset *token.FileSet, rel string, file *ast.File) {
	domain := path.Dir(rel) + "/"
	steps := updateSteps[domain]
	if steps == nil {
		return
	}
	issue := func(what string) { r.Violations = append(r.Violations, "update or restart "+what) }
	app := domain == "internal/app/"
	for _, imp := range file.Imports {
		if imp.Name != nil && slices.Contains([]string{updatesFeature, restartFeature, updateExecutionPackage, updateControlPackage, "xggit/internal/selfupdate", "xggit/internal/appexec"}, literal(imp.Path)) {
			issue("package renamed: " + rel)
		}
	}
	for _, decl := range file.Decls {
		owner := ""
		fn, _ := decl.(*ast.FuncDecl)
		if fn != nil {
			owner = strings.TrimPrefix(rel, domain) + ":" + FunctionName(fset, fn)
		} else if gen := decl.(*ast.GenDecl); gen.Tok == token.VAR && !app {
			for _, spec := range gen.Specs {
				for _, value := range spec.(*ast.ValueSpec).Values {
					if !factDefinition(value) {
						issue("kept for the whole package: " + rel)
					}
				}
				if len(spec.(*ast.ValueSpec).Values) == 0 {
					issue("kept for the whole package: " + rel)
				}
			}
		} else if app && gen.Tok != token.IMPORT {
			ast.Inspect(gen, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					switch name := nodePublicationText(sel); name {
					case "selfupdate.Open", "selfupdate.Scope", "selfupdate.RecoveryLocation", "restart.Authority", "updates.Backend", "updates.Confirmation", "updateexec.Native", "updateexec.Checker", "updateexec.Candidate", "updateexec.Revealer", "appexec.Native", "appexec.Service", "appexec.Plan":
						issue("authority held by the application: " + rel + ":" + name)
					}
				}
				return true
			})
		}
		called := map[ast.Expr]bool{}
		ast.Inspect(decl, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				called[call.Fun] = true
			}
			return true
		})
		step := func(name string) {
			if owners, limited := steps[name]; limited && !slices.Contains(owners, owner) {
				issue("step taken outside its owner: " + rel + ":" + owner + ":" + name)
			}
		}
		var parents []ast.Node
		ast.Inspect(decl, func(n ast.Node) bool {
			if fn != nil && n == ast.Node(fn.Recv) {
				return false
			}
			if n == nil {
				parents = parents[:len(parents)-1]
				return true
			}
			var parent ast.Node
			if len(parents) > 0 {
				parent = parents[len(parents)-1]
			}
			parents = append(parents, n)
			switch v := n.(type) {
			case *ast.Ident:
				// The names of the application's own functions and types.
				if _, field := parent.(*ast.SelectorExpr); app && !field && !declares(parent, v) {
					step(v.Name)
				}
			case *ast.SelectorExpr:
				// The types of the packages below are named like their steps.
				if id, ok := v.X.(*ast.Ident); !ok || !slices.Contains([]string{"feature", "updatecontrol", "updatesview"}, id.Name) {
					step(v.Sel.Name)
				}
				// Only the scope of an update runs work for as long as it lasts.
				if app && v.Sel.Name == "Bind" && nodePublicationText(v.X) != "a.bindingFactory" && (fn == nil || !navigationNativeFocusBind(rel, fn, v) && !historyCommandBind(rel, fn, v) && !searchCommandBind(rel, fn, v)) {
					issue("scope bound by the application: " + rel + ":" + owner)
				}
				if app {
					controllerUse(issue, rel, owner, v, parent, called)
				}
				if !app && (v.Sel.Name == "control" || v.Sel.Name == "reveals") {
					if method, ok := parent.(*ast.SelectorExpr); !(ok && called[method]) && !(owner == "check.go:*check.Start" && nodePublicationText(parent) == "&h.Updates().control") {
						issue("controller copied or replaced: " + rel + ":" + owner)
					}
				}
			case *ast.CallExpr:
				// What a canceled check has read is dropped. The others may
				// have changed something, and their outcome settles them.
				if name, ok := v.Fun.(*ast.Ident); ok && domain == "internal/feature/updates/" && name.Name == "work" {
					want := "true"
					if owner == "check.go:checkHost.Start" {
						want = "false"
					}
					if len(v.Args) != 4 || nodePublicationText(v.Args[1]) != want {
						issue("work changes how a cancellation settles: " + owner)
					}
				}
			}
			return true
		})
		for _, text := range map[string][]string{
			"view.go:*Engine.scene": {`return fmt.Sprintf("%s:update-panel:%d", run, u.State.session)`},
			"view.go:Panel.Resolve": {"h.Closing()", "!u.State.open", "u.scene(h.Run()) != v.Scene", "scene != v.Scene", "key != p.keys[kind]", "token != v.Token", "u.Token(h.Run()) != v.Token"},
		}[owner] {
			if !strings.Contains(nodePublicationText(fn.Body), text) {
				issue("control outlives the window it was drawn for: " + text)
			}
		}
		if owner == "feature_work.go:*App.runWork" {
			body := strings.Join(strings.Fields(nodePublicationText(fn.Body)), " ")
			if !strings.Contains(body, "policy := cmdkernel.DiscardCanceledRead if w.Settles { policy = cmdkernel.SettleCanceledTransaction }") || strings.Count(body, "policy") != 3 {
				issue("work settles differently from what its command declares: " + rel)
			}
		}
		if fn != nil && slices.Contains(updateQueries[domain], FunctionName(fset, fn)) {
			updateQuery(issue, owner, fn)
		}
		if !app {
			updateSummaries(issue, rel, decl)
		}
	}
}

// declares reports that name is what the node declares.
func declares(n ast.Node, name *ast.Ident) bool {
	switch v := n.(type) {
	case *ast.FuncDecl:
		return v.Name == name
	case *ast.TypeSpec:
		return v.Name == name
	case *ast.KeyValueExpr:
		return v.Key == name
	}
	return false
}

func controllerUse(issue func(string), rel, owner string, v *ast.SelectorExpr, parent ast.Node, called map[ast.Expr]bool) {
	text := nodePublicationText(v.X)
	for name, calls := range controllerCalls {
		if v.Sel.Name == name && (text == "a" || strings.HasSuffix(text, ".a")) {
			method, ok := parent.(*ast.SelectorExpr)
			host := owner == "updates_pages.go:updatesHost.Updates" || owner == "restart_pages.go:restartHost.Restarts"
			if !(ok && (called[method] || name == "updates" && method.Sel.Name == "State")) && !(host && nodePublicationText(parent) == "&h.a."+name) {
				issue("controller copied or replaced: " + rel + ":" + owner)
			}
		}
		if text == "a."+name || strings.HasSuffix(text, ".a."+name) {
			if owners, limited := calls[v.Sel.Name]; limited && !slices.Contains(owners, owner) {
				issue("controller driven outside its lifecycle: " + rel + ":" + owner + ":" + v.Sel.Name)
			}
		}
	}
	if (strings.HasSuffix(text, ".Manager()") || strings.HasSuffix(text, ".manager") || text == "manager") && !slices.Contains(managerQueries, v.Sel.Name) {
		issue("manager used by the application: " + rel + ":" + owner + ":" + v.Sel.Name)
	}
}

func updateQuery(issue func(string), owner string, fn *ast.FuncDecl) {
	local := map[string]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range v.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && v.Tok == token.DEFINE {
					local[id.Name] = true
				}
				// A query fills in the value it returns, never its receiver.
				base := lhs
				for sel, ok := base.(*ast.SelectorExpr); ok; sel, ok = base.(*ast.SelectorExpr) {
					base = sel.X
				}
				if id, ok := base.(*ast.Ident); !ok || !local[id.Name] || base != lhs && slices.Contains([]string{"u", "c", "h"}, id.Name) {
					if _, index := base.(*ast.IndexExpr); !index {
						issue("query changes what it describes: " + owner)
					}
				}
			}
		case *ast.IncDecStmt:
			issue("query changes what it describes: " + owner)
		case *ast.SelectorExpr:
			root, _, _ := strings.Cut(nodePublicationText(v.X), ".")
			if slices.Contains([]string{"c", "h", "u"}, root) && slices.Contains([]string{"Answer", "Worker", "Task", "Check", "Checkpoint", "Snapshot", "SaveSettings", "EndUndos", "Post", "Announce", "Commit", "CommitGuard", "Stop", "Start"}, v.Sel.Name) {
				issue("query starts something: " + owner + ":" + v.Sel.Name)
			}
		}
		return true
	})
}

// updateSummaries are the answers of ui.state and the receipts. They hold plain
// values, so that nobody can reach a running update through them.
func updateSummaries(issue func(string), rel string, decl ast.Decl) {
	gen, ok := decl.(*ast.GenDecl)
	if !ok || gen.Tok != token.TYPE {
		return
	}
	for _, spec := range gen.Specs {
		t := spec.(*ast.TypeSpec)
		st, isStruct := t.Type.(*ast.StructType)
		if slices.Contains([]string{"Summary", "Status"}, t.Name.Name) {
			if !isStruct {
				issue("summary hides authority: " + rel + ":" + t.Name.Name)
				continue
			}
			for _, field := range st.Fields.List {
				if id, ok := field.Type.(*ast.Ident); !ok || !slices.Contains([]string{"string", "bool", "int", "int64", "uint64"}, id.Name) {
					issue("summary leaks authority: " + rel + ":" + t.Name.Name)
				}
			}
		}
		if isStruct && slices.Contains([]string{"Authority", "Backend", "Confirmation", "Controller"}, t.Name.Name) {
			for _, field := range st.Fields.List {
				for _, name := range field.Names {
					if name.IsExported() {
						issue("authority exposes a field: " + rel + ":" + t.Name.Name)
					}
				}
			}
		}
	}
}
