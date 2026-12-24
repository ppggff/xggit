package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

const connectionsHostFile = "internal/app/connections_pages.go"

// sshOpeningSource keeps what follows an opened SSH repository in one place:
// saving the server and closing the window that asked for it.
func sshOpeningSource(r *Report, rel string, file *ast.File) {
	if !application(rel) {
		return
	}
	for _, decl := range file.Decls {
		if d, ok := decl.(*ast.GenDecl); ok && d.Tok == token.VAR && rel == connectionsHostFile {
			r.Violations = append(r.Violations, "SSH opening retains global owner: "+rel)
		}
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
			declared := rel == connectionsHostFile && fn.Name.Name == name
			allowed := true
			switch name {
			case "beginSSHOpening":
				allowed = declared || rel == "internal/app/app.go" && fn.Name.Name == "openConfigured"
			case "coordinateSSHOpening":
				allowed = declared || rel == "internal/app/panel_coordination.go" && fn.Name.Name == "coordinateCommittedPanels"
			case "rememberSSHServer", "findSSHPage":
				allowed = declared || rel == connectionsHostFile && fn.Name.Name == "coordinateSSHOpening"
			}
			if !allowed {
				r.Violations = append(r.Violations, "outside owner captures SSH opening: "+key+":"+name)
			}
			if rel == "internal/app/app.go" && fn.Name.Name == "openConfigured" {
				if assign, ok := n.(*ast.AssignStmt); ok {
					for i, lhs := range assign.Lhs {
						value := nodePublicationText(lhs)
						noted := value == "a.connections.State" && len(assign.Rhs) == len(assign.Lhs) && strings.HasPrefix(nodePublicationText(assign.Rhs[i]), "a.connections.State.WithOpening(")
						if strings.HasPrefix(value, "a.connections") && !noted || strings.HasPrefix(value, "a.prefs.SSHProfiles") {
							r.Violations = append(r.Violations, "SSH open bypasses its own publication: "+key)
						}
					}
				}
				if call, ok := n.(*ast.CallExpr); ok && nodePublicationText(call.Fun) == "a.save" {
					r.Violations = append(r.Violations, "SSH open hides preference save failure: "+key)
				}
			}
			return true
		})
		if rel != connectionsHostFile {
			continue
		}
		body := nodePublicationText(fn.Body)
		for _, required := range map[string][]string{
			"coordinateSSHOpening": {"a.openJob.Seq != v.generation", "a.openJob.Location != v.requested", "v.guard.Matches", "a.rememberSSHServer(e, v.config)", "s.Session() == v.session", "a.coordinatePanelClose(e, \"ssh\")"},
			"findSSHPage":          {"fact.Repository != v.repository", "fact.Location != v.location", "repository.worktree.applied"},
			"rememberSSHServer":    {"connections.Remember(", "e.Kernel.CommitGuard("},
		}[fn.Name.Name] {
			if !strings.Contains(body, required) {
				r.Violations = append(r.Violations, "SSH opening loses original target/persistence guard: "+key)
			}
		}
		if fn.Name.Name == "coordinateSSHOpening" && strings.Index(body, "a.rememberSSHServer(") > strings.Index(body, "a.coordinatePanelClose(") {
			r.Violations = append(r.Violations, "SSH opening closes before durable save: "+key)
		}
		// No UI or snapshot caller can make an opening act through a callback.
		if slices.ContainsFunc(fn.Type.Params.List, func(field *ast.Field) bool { _, ok := field.Type.(*ast.FuncType); return ok }) {
			r.Violations = append(r.Violations, "SSH opening accepts unbounded callback: "+key)
		}
	}
}
