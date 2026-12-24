package commandaudit

import (
	"go/ast"
	"go/token"
	"strings"
)

func sshOpenCompletionSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		if fn == nil {
			continue
		}
		key := rel + ":" + fn.Name.Name
		ast.Inspect(fn, func(n ast.Node) bool {
			name := ""
			switch x := n.(type) {
			case *ast.SelectorExpr:
				name = x.Sel.Name
			case *ast.Ident:
				name = x.Name
			}
			allowed := true
			switch name {
			case "prepareSSHOpenCompletion":
				allowed = rel == "internal/app/app.go" && fn.Name.Name == "openConfigured" || rel == "internal/app/ssh_open_completion.go" && fn.Name.Name == name
			case "coordinateSSHOpenCompletion":
				allowed = rel == "internal/app/panel_coordination.go" && fn.Name.Name == "coordinateCommittedPanels" || rel == "internal/app/ssh_open_completion.go" && fn.Name.Name == name
			}
			if !allowed {
				r.Violations = append(r.Violations, "outside owner captures SSH completion: "+key+":"+name)
			}
			if rel == "internal/app/app.go" && fn.Name.Name == "openConfigured" {
				if assign, ok := n.(*ast.AssignStmt); ok {
					for _, lhs := range assign.Lhs {
						value := nodePublicationText(lhs)
						if value == "a.ssh.Open" || strings.HasPrefix(value, "a.prefs.SSHProfiles") {
							r.Violations = append(r.Violations, "SSH open bypasses original completion publication: "+key)
						}
					}
				}
				if call, ok := n.(*ast.CallExpr); ok && nodePublicationText(call.Fun) == "a.save" {
					r.Violations = append(r.Violations, "SSH open hides preference save failure: "+key)
				}
			}
			return true
		})
		if rel == "internal/app/ssh_open_completion.go" && fn.Name.Name == "coordinateSSHOpenCompletion" {
			body := nodePublicationText(fn.Body)
			for _, required := range []string{"a.openJob.seq != v.generation", "a.openJob.location != v.requestedLocation", "v.guard.Matches", "lifecycleFact.In(effect.After).Location != v.location", "repository.worktree.applied", "a.persistPrefs(candidate)", "ssh.connection.saved", "a.sshDialogSession == v.dialogSession", "a.coordinatePanelClose(e, \"ssh\")"} {
				if !strings.Contains(body, required) {
					r.Violations = append(r.Violations, "SSH completion loses original target/persistence guard: "+key)
				}
			}
			persist, install := strings.Index(body, "a.persistPrefs(candidate)"), strings.Index(body, "a.prefs = candidate")
			if persist < 0 || install <= persist {
				r.Violations = append(r.Violations, "SSH completion installs before durable save: "+key)
			}
		}
		// No UI/snapshot caller can manufacture a completion plan via a callback.
		if rel == "internal/app/ssh_open_completion.go" && fn.Type.Params != nil {
			for _, field := range fn.Type.Params.List {
				if _, ok := field.Type.(*ast.FuncType); ok {
					r.Violations = append(r.Violations, "SSH completion accepts unbounded callback: "+key)
				}
			}
		}
	}
	if rel == "internal/app/ssh_open_completion.go" {
		for _, decl := range file.Decls {
			if d, ok := decl.(*ast.GenDecl); ok && d.Tok == token.VAR && nodePublicationText(d) != sshConnectionFactDefinition {
				r.Violations = append(r.Violations, "SSH completion retains global owner: "+rel)
			}
		}
	}
}

// The one global the completion file holds is an immutable receipt definition.
const sshConnectionFactDefinition = `var sshConnectionFact = cmdkernel.NewFact[sshConnectionSummary](10, "sshConnection")`
