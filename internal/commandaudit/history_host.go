package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func historyHostSource(r *Report, rel string, file *ast.File) {
	if rel == "internal/feature/history/resume.go" {
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "WithReport" {
				continue
			}
			body := nodePublicationText(fn.Body)
			for _, guard := range []string{"native.Version == versions.List", "native.GraphVersion == versions.Graph", "native.ConditionVersion == versions.Conditions"} {
				if !strings.Contains(body, guard) {
					r.Violations = append(r.Violations, "history snapshot primitive version guard missing: "+rel)
				}
			}
			if strings.Contains(body, "native.Columns") {
				r.Violations = append(r.Violations, "history snapshot saves native business preview: "+rel)
			}
		}
		return
	}

	if !application(rel) && !strings.HasPrefix(rel, "internal/historycommand/") {
		return
	}
	issue := func(reason string) { r.Violations = append(r.Violations, "history "+reason+": "+rel) }
	aliases := map[string]string{}
	for _, imp := range file.Imports {
		name := literal(imp.Path)
		name = name[strings.LastIndex(name, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = literal(imp.Path)
	}
	if strings.HasPrefix(rel, "internal/historycommand/") {
		historyCommandSource(r, rel, file)
		return
	}
	for _, decl := range file.Decls {
		fn, _ := decl.(*ast.FuncDecl)
		ast.Inspect(decl, func(n ast.Node) bool {
			if selector, ok := n.(*ast.SelectorExpr); ok {
				if pkg, ok := selector.X.(*ast.Ident); ok && aliases[pkg.Name] == "xggit/internal/historycommand" && selector.Sel.Name == "Bind" && !(rel == "internal/app/history_command_port.go" && fn != nil && fn.Name.Name == "bindHistoryCommands") {
					issue("command factory escapes Core assembly")
				}
			}
			return true
		})
		if fn == nil {
			continue
		}
		if slices.Contains([]string{"bindHistorySelection", "historyCandidateArguments", "historyCommitMenu", "historyToolbar", "historyFilterEditor", "activeFiltersView", "historyFiltersButton", "graphCell", "graphScrollView", "refBadges", "referenceTooltip", "commitMessageTooltip", "historyFilterShortcut", "focusHistoryCondition"}, fn.Name.Name) {
			issue("retired native business renderer")
		}
		body := nodePublicationText(fn.Body)
		required := map[string][]string{
			"bindHistoryCommands":            {"historycommand.Bind(bridge.selectIntent, bridge.describeMenu, bridge.chooseMenu)"},
			"installHistoryComponentReading": {"!a.historyFrameValid(frame)", "report.Scene != frame.scene", "reading.Rows != historyReadingRowsToken(p)", "reading.Version == p.historyReadingVersion", "viewstate.ValidCoordinate(position.Offset)", "reading.GraphVersion == p.historyGraphReadingVersion", "reading.ConditionVersion == p.historyConditionReadingVersion"},
			"historyFrameValid":              {"a.current() == frame.owner", "frame.owner.commandEpoch == frame.epoch", "frame.owner.current() == frame.page", "frame.page.commandInstance == frame.instance", "a.commandRun() == frame.run"},
			"selectIntent":                   {"!b.valid()", "intent.Projection != historyProjectionToken(b.frame.page)", "intent.Base != historySelectionToken(b.frame.page)", `ID: "history.select"`, `effect.Kind == "history.selection.applied"`, `effect.After.SelectionKey == historySelectionToken(b.frame.page)`},
			"chooseMenu":                     {"scope.keys[choice.Key]", "!permitted", "!b.valid()", "scope.token != b.expected", "scope.selection != historySelectionToken(b.frame.page)", "b.app.navigationMenuValid(b.frame.plan)", "b.frame.plan.requests[choice.Key]", "input && choice.Key == historyview.GraphSpacingInputKey", "b.app.graphSpacingValue(choice.Value)", "b.app.ExecuteUICommand(request)"},
			"consumeHistoryReport":           {"report.Scene != frame.scene", "a.verifyHistoryMenuResult(frame, report.MenuResult)", "bridge.selectionAcknowledged(report.Selection, report.SelectionResult)", "!bridge.valid()", "action.Scene != frame.scene", "action.Token != frame.token", "frame.plan.requests[action.Key]"},
			"selectionAcknowledged":          {"result.Sequence != intent.Sequence", "result.Proposal != cmdkernel.Key(intent)", "hmac.Equal"},
		}
		if rel == "internal/app/history_reading.go" && fn.Name.Name == "historyComponentPose" {
			for _, guard := range []string{"p.historySource.owner != p", "p.historySource.native.Read()", "report.Scene != p.historySource.scene", "report.Rows != historyReadingRowsToken(p)", "p.timeline.Visible() == 0", "viewstate.ValidCoordinate"} {
				if !strings.Contains(body, guard) {
					issue("snapshot primitive source guard missing")
				}
			}
		}
		if rel == "internal/app/history_checkpoint.go" && fn.Name.Name == "captureHistoryPosition" {
			for _, guard := range []string{"p.historyComponentPose()", "List: p.historyReadingVersion", "Graph: p.historyGraphReadingVersion", "Conditions: p.historyConditionReadingVersion", "pose.WithReport(native.Reading, versions)"} {
				if !strings.Contains(body, guard) {
					issue("snapshot primitive version guard missing")
				}
			}
			if strings.Contains(body, "native.Reading.Columns") {
				issue("snapshot saves native business preview")
			}
		}
		if rel == "internal/app/history_command_port.go" || rel == "internal/app/history_host.go" {
			for _, guard := range required[fn.Name.Name] {
				if !strings.Contains(body, guard) {
					issue("original command or receipt guard missing")
				}
			}
		}
		if rel == "internal/app/history_reading.go" && fn.Name.Name == "captureHistoryComponentPose" {
			for _, guard := range []string{"p.historyComponentPose()", "native.Reading.Version == p.historyReadingVersion", "native.Reading.GraphVersion == p.historyGraphReadingVersion", "native.Reading.ConditionVersion == p.historyConditionReadingVersion"} {
				if !strings.Contains(body, guard) {
					issue("release primitive version guard missing")
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						text := nodePublicationText(lhs)
						if strings.HasPrefix(text, "p.") && !slices.Contains([]string{
							"p.timeline = p.timeline.WithPosition(native.Reading.Position)",
							"p.timeline = p.timeline.WithGraphX(native.Reading.GraphX)",
							"p.timeline = p.timeline.WithConditionX(native.Reading.ConditionX).WithConditionY(native.Reading.ConditionY)",
						}, nodePublicationText(x)) {
							issue("release primitive writes business state")
						}
					}
				case *ast.CallExpr:
					if !slices.Contains([]string{"p.historyComponentPose()", "p.timeline.WithPosition(native.Reading.Position)", "p.timeline.WithGraphX(native.Reading.GraphX)", "p.timeline.WithConditionX(native.Reading.ConditionX)", "p.timeline.WithConditionX(native.Reading.ConditionX).WithConditionY(native.Reading.ConditionY)"}, nodePublicationText(x)) {
						issue("release primitive calls unbounded helper")
					}
				case *ast.FuncLit, *ast.GoStmt:
					issue("release primitive captures hidden authority")
				}
				return true
			})
		}
		if rel == "internal/app/history_reading.go" && fn.Name.Name == "historyView" {
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					issue("assembly captures business closure")
				case *ast.CallExpr:
					call := callName(x.Fun)
					if !slices.Contains([]string{"a.bindClipboard", "historyui.New", "a.projectHistory", "a.historyMount.show", "a.historyUI.Source", "a.bindHistoryCommands", "a.historyUI.Render", "a.consumeHistoryReport", "a.reportError", "err.Error", "p.Kind", "tablecolumns.Of", "tablecolumns.Columns", "a.historyUI.ColumnsOutcome", "a.historyFrameValid", "slices.Equal", "a.requestAvatars"}, call) {
						issue("assembly calls unbounded helper")
					}
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						if strings.HasPrefix(nodePublicationText(lhs), "p.") && !slices.Contains([]string{"p.historySource"}, nodePublicationText(lhs)) {
							issue("assembly writes business state")
						}
					}
				}
				return true
			})
		}
	}
}

func historyCommandBind(rel string, fn *ast.FuncDecl, selector *ast.SelectorExpr) bool {
	return rel == "internal/app/history_command_port.go" && fn.Name.Name == "bindHistoryCommands" && nodePublicationText(selector) == "historycommand.Bind"
}

func historyCommandSource(r *Report, rel string, file *ast.File) {
	issue := func(reason string) { r.Violations = append(r.Violations, "history "+reason+": "+rel) }
	for _, imp := range file.Imports {
		if literal(imp.Path) != "xggit/internal/historyview" || imp.Name != nil {
			issue("command port imports authority")
		}
	}
	allowedFields := map[string]map[string]string{
		"Client":          {"selectIntent": "func(historyview.Selection) SelectionResult", "describeMenu": "func(MenuRequest) historyview.MenuSnapshot", "chooseMenu": "func(MenuChoice) Result"},
		"SelectionResult": {"Sequence": "uint64", "Accepted": "bool", "RequestID": "string", "SelectionToken": "string", "Token": "string", "Error": "string", "Proposal": "string", "Proof": "string"},
		"MenuRequest":     {"Row": "string", "Column": "string", "Reference": "string"},
		"MenuChoice":      {"Scope": "string", "Key": "string", "Value": "string", "Reading": "historyview.Reading", "GraphViewport": "float32"},
		"Result":          {"RequestID": "string", "Status": "string", "Error": "string", "Scope": "string", "Proof": "string"},
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			contracts := map[string][2][]string{
				"Bind":   {{"func(historyview.Selection) SelectionResult", "func(MenuRequest) historyview.MenuSnapshot", "func(MenuChoice) Result"}, {"Client"}},
				"Select": {{"historyview.Selection"}, {"SelectionResult"}}, "Menu": {{"MenuRequest"}, {"historyview.MenuSnapshot"}}, "Choose": {{"MenuChoice"}, {"Result"}},
			}
			contract, ok := contracts[fn.Name.Name]
			if !ok || !closedRendererAPI(fn, nil, contract) {
				issue("command port exposes generic execution")
			}
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				st, ok := x.Type.(*ast.StructType)
				if !ok || x.Assign.IsValid() {
					issue("command port hides authority")
					return true
				}
				fields, ok := allowedFields[x.Name.Name]
				if !ok {
					issue("command port hides authority")
					return true
				}
				for _, field := range st.Fields.List {
					if len(field.Names) == 0 {
						issue("command port hides authority")
					}
					for _, name := range field.Names {
						if fields[name.Name] != nodePublicationText(field.Type) {
							issue("command port retains extra capability")
						}
					}
				}
			case *ast.GoStmt, *ast.InterfaceType, *ast.ChanType:
				issue("command port hides authority")
			}
			return true
		})
	}
}
