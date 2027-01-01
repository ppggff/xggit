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
	if rel == "internal/feature/connections/ssh.go" {
		methods := map[string][]string{
			"OpenedPage":    {"feature.LifecycleFact.In(effect.After)", "fact.Repository != repository", "fact.Location != location", "repository.installed", "repository.activated", "repository.worktree.applied", "fact.PageID"},
			"OpenedTargets": {"for _, owner := range sessions", "if !target.Matches(repo(owner))", "for _, page := range pages(owner)", "if target.Page(id(page))", "if !yield(owner, page)", "break"},
			"Matches":       {"repo.Identity() == v.repository", "repo.Location() == v.location"},
			"Page":          {"id == v.page"},
			"Remember":      {"prepareServer(h, cfg)", "settings_save_failed", "commit(effects, install)", "publication_failed"},
			"prepareServer": {"settings.SaveServers(servers)", "Kind: feature.SSHServerSaved"},
		}
		for _, d := range file.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok {
				for _, required := range methods[fn.Name.Name] {
					if !strings.Contains(nodePublicationText(fn.Body), required) {
						r.Violations = append(r.Violations, "SSH opening loses original target/persistence guard: "+rel+":"+fn.Name.Name)
					}
				}
				delete(methods, fn.Name.Name)
			}
		}
		if len(methods) > 0 {
			r.Violations = append(r.Violations, "SSH opening loses original target/persistence guard: "+rel)
		}
		return
	}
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
					for _, lhs := range assign.Lhs {
						value := nodePublicationText(lhs)
						if strings.HasPrefix(value, "a.connections") || strings.HasPrefix(value, "a.prefs.SSHProfiles") {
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
			"noteSSHOpening":       {"a.connections.State = a.connections.State.WithOpening(a.openJob.Seq)"},
			"coordinateSSHOpening": {"a.openJob.Seq != v.generation", "a.openJob.Location != v.requested", "v.guard.Matches", "a.rememberSSHServer(e, v.config)", "s.Session() == v.session", "a.coordinatePanelClose(e, \"ssh\")"},
			"findSSHPage":          {"connections.OpenedPage(effect, v.repository, v.location)", "connections.OpenedTargets(target, a.sessions.All(),", "return s.repo", "return s.pages.All()", "(*page).ID", "v.owner, v.page = s, p", "v.guard = a.historyOwnerGuard(s, p)"},
			"rememberSSHServer":    {"e.Kernel.RequireEffects(feature.SSHServerSaved)", "connections.Remember(", "e.Kernel.CommitGuard("},
		}[fn.Name.Name] {
			if !strings.Contains(body, required) {
				r.Violations = append(r.Violations, "SSH opening loses original target/persistence guard: "+key)
			}
		}
		if fn.Name.Name == "rememberSSHServer" && strings.Index(body, "e.Kernel.RequireEffects(") > strings.Index(body, "connections.Remember(") {
			r.Violations = append(r.Violations, "SSH server saved before preflight: "+key)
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
