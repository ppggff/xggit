package commandaudit

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

// pageParts are the fields in which a page keeps the state of a feature. Such a
// field changes only by keeping what one of the listed calls made of it, and
// checkFeatureControllers judges who may make them. The commands of a feature
// change it through SetState and SetColumns, which nothing here calls.
var pageParts = map[string]map[string][]string{
	".blame": {
		"blame_pages.go:SetState":                  {"v"},
		"blame_pages.go:showBlame":                 {"p.blame.WithContent"},
		"blame_pages.go:awaitBlame":                {"p.blame.Awaiting"},
		"blame_pages.go:captureBlameComponentPose": {"p.blame.WithPosition"},
		"blame_read_result.go:beginBlameRead":      {"p.blame.WithRead", "p.blame.WithoutRead"},
		"blame_read_result.go:publishBlameResult":  {"p.blame.WithoutRead"},
		"blame_host.go:consumeBlameReport":         {"f.page.blame.WithDelivered"},
		"page_list_reading.go:blameTop":            {"p.blame.MovedTo"},
		"workspace_state.go:restorePageReading":    {"p.blame.MovedTo"},
		"restore.go:applyPageInputs":               {"p.blame.WithSelection"},
	},
	".search": {
		"search_pages.go:SetState":                   {"v"},
		"search_pages.go:fillResults":                {"p.search.Within"},
		"search_pages.go:showResults":                {"p.search.WithResults"},
		"search_pages.go:captureSearchComponentPose": {"p.shownSearch"},
		"search_read_result.go:readRestoredSearch":   {"p.search.Awaiting"},
		"search_read_result.go:beginSearchRead":      {"p.search.WithRead"},
		"search_context_result.go:readNearby":        {"p.search.Asking"},
		"search_context_result.go:publishNearby":     {"p.search.WithNearby"},
		"search_host.go:consumeSearchReport":         {"f.page.search.WithDelivered"},
		"page_slots.go:awaitRestore":                 {"p.search.NotWaiting"},
		"page_list_reading.go:searchTop":             {"p.search.MovedTo"},
		"workspace_state.go:restorePageReading":      {"p.search.ScrolledTo"},
		"restore.go:applyPageInputs":                 {"p.search.Within"},
	},
	".searchPanel": {
		"reading_presentation.go:readingPresentationPlan":  {"p.searchPanel.Showing"},
		"reading_presentation.go:searchInputPlan":          {"p.searchPanel.Filtered"},
		"panel_coordination.go:closeReplayedSearchRecords": {"p.searchPanel.Closed"},
		"workspace_state.go:applyInputs":                   {"p.searchPanel.Restored"},
	},
}

// Fields of other types that have the same names.
var pagePartNames = []string{
	"result_projection.go:resultProjection v.blame", // the cached identity of the shown rows
	"collaboration_projection.go:listEntries c.search",
	"collaboration_projection.go:collaborationViewState c.search",
	"cli_ui_find.go:cliUIFind a.automation.ui.search",
}

func pagePartSource(r *Report, rel string, file *ast.File) {
	name, ok := strings.CutPrefix(rel, "internal/app/")
	if !ok {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "Page part "+reason+": "+rel) }
	for _, decl := range file.Decls {
		where := name + ":"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			where += fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if x.Sel.Name == "SetState" || x.Sel.Name == "SetColumns" {
					issue("changes for a command of its feature only, not in " + where)
				}
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					text := selectorText(lhs)
					if slices.Contains(pagePartNames, where+" "+text) {
						continue
					}
					for field, changes := range pageParts {
						if strings.Contains(text, field+".") {
							issue("changes outside its owner " + where)
						}
						if !strings.HasSuffix(text, field) {
							continue
						}
						if len(x.Lhs) == len(x.Rhs) && x.Tok == token.ASSIGN {
							made := ast.Unparen(x.Rhs[i])
							if call, ok := made.(*ast.CallExpr); ok {
								made = call.Fun
							}
							if slices.Contains(changes[where], selectorText(made)) {
								continue
							}
						}
						issue("changes outside its owner " + where)
					}
				}
			}
			return true
		})
	}
}
