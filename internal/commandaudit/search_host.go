package commandaudit

import (
	"go/ast"
	"strings"
)

const searchHostFile = "internal/app/search_host.go"

func searchCommandBind(rel string, fn *ast.FuncDecl, selector *ast.SelectorExpr) bool {
	return fn != nil && rel == searchHostFile && fn.Name.Name == "bindSearchCommands" && nodePublicationText(selector) == "searchcommand.Bind"
}

func searchHostSource(r *Report, rel string, file *ast.File) {
	if !application(rel) && rel != "internal/feature/search/interactions.go" && rel != "internal/feature/admission.go" {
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
			if ts, ok := n.(*ast.TypeSpec); ok && (ts.Name.Name == "searchFrame" || ts.Name.Name == "searchCommandPort" || ts.Name.Name == "searchRead" || ts.Name.Name == "nearbyRead") {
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
			"bindSearchCommands":  {"searchcommand.Bind(p.selectIntent, p.describeMenu, p.chooseMenu)"},
			"searchFrameValid":    {"!a.closing", "a.current() == f.owner", "f.owner.current() == f.page", "f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page))", "f.drawn.Document == resultProjectionToken(f.page)"},
			"runSearchAction":     {"addressed(v.Command, v.Arguments, f.owner, f.page)", "a.ExecuteUICommand"},
			"addressed":           {"commandTargetPolicy(id).AddressFields()", "args.Repository = s.repo.Identity()", "args.Page = p.ID()"},
			"consumeSearchReport": {"scene, document := f.drawn.Values.Scene, f.drawn.Document", "report.Scene != scene", "report.DocumentID != document", "reported.Scene != scene", "reported.DocumentID != document", "reported.Token != f.token", "!port.valid()", "search.Order(f.model, f.actions, reported)", "port.run(action, reported.Source)"},
			"searchComponentPose": {"p.searchSource.owner != p", "p.searchSource.native.Read()", "report.Scene != p.searchSource.scene", "report.DocumentID != resultProjectionToken(p)", "report.Version != p.search.Version()", "viewstate.ValidCoordinate", "delivery := p.search.Delivery().Version; delivery != 0 && report.DeliveryConsumed != delivery"},
			"readRestoredSearch":  {"!a.pageRestoreContinuationCurrent(origin)", "origin.resources", "origin.snapshot", "a.beginSearchRead"},
			"resolveSearchStep":   {"a.commandTarget(true, commandInput{Repository: args.Repository, Page: args.Page})", "a.workspaceModalOpen()", "a.closing", "search.Step(h, "},
		}
		if rel == "internal/feature/admission.go" {
			guards["AddressFields"] = []string{`case "repository":`, "repository = true", `case "page":`, "page = true"}
		}
		if rel == "internal/feature/search/interactions.go" {
			guards["MenuCommand"] = []string{"consumed", `choice.Scope == ""`, "choice.Scope != scope", "choice.Scope != expected", "!valid()", "menu[choice.Key]"}
			guards["Acknowledge"] = []string{`executed.Status != "rejected" && applied()`}
		}
		if rel == searchHostFile {
			if fn.Name.Name == "valid" {
				guards["valid"] = []string{"p.app.searchFrameValid(p.frame)", "p.expected == p.app.searchFrameToken(p.frame.owner, p.frame.page)"}
			}
			if fn.Name.Name == "selectIntent" {
				guards["selectIntent"] = []string{"!p.valid()", "search.Selected(", "p.app.runSearchAction(p.frame, action, intent.Source)", "search.Acknowledge(executed,", "resultProjection(shown).Summary() == after"}
			}
			if fn.Name.Name == "chooseMenu" {
				guards["chooseMenu"] = []string{"search.MenuCommand(p.menu, choice, p.scope, p.expected, p.consumed, p.valid)", "p.consumed = true", "p.app.runSearchAction"}
			}
		}
		for _, guard := range guards[fn.Name.Name] {
			if !strings.Contains(nodePublicationText(fn.Body), guard) {
				issue("source or lifecycle guard missing " + fn.Name.Name)
			}
		}
		if rel == searchHostFile {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					switch callName(call.Fun) {
					case "ui.Table", "ui.Button", "ui.TextInput", "ui.Popover", "a.search", "a.searchText", "a.searchContext", "a.readNearby", "a.beginSearchRead", "a.publishReadModel":
						issue("host renders or owns business publication")
					}
				}
				return true
			})
		}
	}
}
