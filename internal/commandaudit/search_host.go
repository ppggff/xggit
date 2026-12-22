package commandaudit

import (
	"go/ast"
	"strings"
)

func searchCommandBind(rel string, fn *ast.FuncDecl, selector *ast.SelectorExpr) bool {
	return fn != nil && rel == "internal/app/search_command_port.go" && fn.Name.Name == "bindSearchCommands" && nodePublicationText(selector) == "searchcommand.Bind"
}
func searchHostSource(r *Report, rel string, file *ast.File) {
	if !strings.HasPrefix(rel, "internal/app/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "Search boundary "+reason+": "+rel) }
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && (id.Name == "matchList" || id.Name == "searchCandidate") {
				issue("Core retains native search state")
			}
			if selector, ok := n.(*ast.SelectorExpr); ok && nodePublicationText(selector) == "searchcommand.Bind" && !searchCommandBind(rel, fn, selector) {
				issue("command callbacks escape Core assembly")
			}
			if ts, ok := n.(*ast.TypeSpec); ok && (ts.Name.Name == "searchReading" || ts.Name.Name == "resultSelected") {
				if strings.Contains(nodePublicationText(ts.Type), "ui.") {
					issue("business state retains native SDK object")
				}
			}
			return true
		})
		if fn == nil {
			continue
		}
		guards := map[string][]string{
			"bindSearchCommands":           {"searchcommand.Bind(p.selectIntent, p.describeMenu, p.chooseMenu)"},
			"searchFrameValid":             {"!a.closing", "a.current() == f.owner", "f.owner.current() == f.page", "f.guard.matches(a.liveOpenPageGuard(f.owner, f.page))", "f.document == resultProjectionToken(f.page)"},
			"consumeSearchReport":          {"report.Scene != f.scene", "report.DocumentID != f.document", "port.check()", "action.Token != original", "!port.valid()", "f.requests[action.Key]", "a.ExecuteUICommand"},
			"searchComponentPose":          {"p.searchSource.owner != p", "p.searchSource.native.Read()", "report.DocumentID != resultProjectionToken(p)", "report.Version != p.searchReadingVersion", "validHistoryCoordinate"},
			"searchReadCurrent":            {"a.closing", "plan.resources.binding == nil", "plan.guard.matches(a.liveOpenPageGuard(plan.owner, p))", "sameReadRepository(p.repo, plan.repo)", "p.sourceRev == plan.query.Revision", "p.historyJob.seq == plan.generation", "a.commands.active == plan.execution", "a.commands.activeTask == plan.task", "a.taskBinding == plan.resources.binding"},
			"publishCommandSearchResult":   {"!a.searchReadCurrent(plan)", "plan.execution == nil", "plan.task == nil", "plan.task.kernel.commit", "Owner: plan.task.kernel.guard.Owner"},
			"installSnapshotSearchResult":  {"!a.searchReadCurrent(plan)", "plan.execution != nil", "plan.task != nil", "!plan.restoring", "plan.saved == nil", "installSearchResult"},
			"readRestoredSearch":           {"!a.pageRestoreContinuationCurrent(origin)", "origin.resources", "origin.snapshot", "a.beginSearchRead"},
			"readSnapshotSearchContext":    {"!origin.installed", "origin.execution != nil", "!origin.restoring", "origin.resources.binding == nil", "a.commands.active != nil", "a.commands.activeTask != nil", "a.taskBinding != origin.resources.binding", "origin.guard.matches"},
			"searchContextReadCurrent":     {"plan.resources.binding == nil", "a.closing", "plan.guard.matches", "!sameReadRepository(p.repo, plan.repo)", "p.sourceRev != plan.revision", "resultProjectionToken(p) != plan.projection", "p.searchReading.job.seq != plan.generation", "p.matchRow != plan.row", "p.searchReading.row != plan.row", "a.commands.active != plan.execution", "a.commands.activeTask != plan.task", "a.taskBinding != plan.resources.binding", "hit.Path == plan.hit.Path", "hit.Line == plan.hit.Line", "hit.Text == plan.hit.Text"},
			"publishCommandSearchContext":  {"!a.searchContextReadCurrent(plan)", "plan.execution == nil", "plan.task == nil", "plan.task.kernel.commit", "Owner: plan.task.kernel.guard.Owner"},
			"installSnapshotSearchContext": {"!a.searchContextReadCurrent(plan)", "plan.execution != nil", "plan.task != nil", "plan.snapshot == nil", "installSearchContextResult"},
		}
		if rel == "internal/app/search_command_port.go" {
			if fn.Name.Name == "valid" {
				guards["valid"] = []string{"p.app.searchFrameValid(p.frame)", "p.expected == p.app.searchFrameToken(p.frame.owner, p.frame.page)"}
			}
			if fn.Name.Name == "selectIntent" {
				guards["selectIntent"] = []string{"!p.valid()", "intent.Projection != p.frame.document", "intent.Base != resultSelectionToken(p.frame.page)", "prepareResultSelection", "resultProjection(p.frame.page).value == plan.after"}
			}
			if fn.Name.Name == "chooseMenu" {
				guards["chooseMenu"] = []string{"p.consumed", "choice.Scope != p.scope", "choice.Scope != p.expected", "!p.valid()", "p.menu.requests[choice.Key]", "p.consumed = true", "p.app.ExecuteUICommand"}
			}
		}
		if rel == "internal/app/blame_result.go" && fn.Name.Name == "publishBlameResult" || rel == "internal/app/filebody_result.go" && fn.Name.Name == "publishCommandFileBody" {
			guards[fn.Name.Name] = []string{"Owner: plan.task.kernel.guard.Owner"}
		}
		for _, guard := range guards[fn.Name.Name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("source or lifecycle guard missing " + fn.Name.Name)
			}
		}
		if rel == "internal/app/search_host.go" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					switch callName(call.Fun) {
					case "ui.Table", "ui.Button", "ui.TextInput", "ui.Popover", "a.search", "a.searchContext", "a.publishReadModel":
						issue("host renders or owns business publication")
					}
				}
				return true
			})
		}
	}
}
