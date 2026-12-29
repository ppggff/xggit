package commandaudit

import (
	"go/ast"
	"slices"
	"strings"
)

func historyHostSource(r *Report, rel string, file *ast.File) {
	if rel == "internal/feature/history/events.go" {
		historyCommandGuards(r, rel, file, map[string][]string{
			"Interpret":       {`action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" && action.Source != "internal"`, `if _, ok := model.Index(action.Target); !ok || action.Name != "hash" && action.Name != "message"`, `if _, ok := model.Index(action.Target); !ok || meta.ComparisonView == "" && cursor() != action.Target`, `if _, ok := model.Index(action.Target); !ok {`, "args.ProjectionToken = meta.Projection", "return EventPlan{Registered: true}, nil"},
			"RegisteredInput": {`id == "history.search"`, "action.Key == meta.Search.Key", `ownFilterDraft && id == "history.filter.add"`, "draft.Filter()"},
			"ConfirmedFocus":  {"consumed == 0 || consumed != meta.FocusSerial || serial != consumed", "return current == expected"},
		})
		return
	}
	if rel == "internal/feature/history/menu.go" {
		historyCommandGuards(r, rel, file, map[string][]string{
			"OfferMenu":     {`!item.Disabled && item.Key != "" && item.Key != historyview.HistoryColumnsMenuKey`, `keys[item.Key] = item.InputValue != ""`, "collect(item.Children)", "collect(items)"},
			"Entry":         {"input, permitted = s.keys[key]"},
			"Matches":       {"return s.token == token && s.selection == selection()"},
			"ResolveChoice": {"input && choice.Key == historyview.GraphSpacingInputKey", "GraphSpacing(choice.Value, tr)", `else if choice.Value != ""`, "ok = false", "if !ok"},
		})
		return
	}
	if rel == "internal/feature/history/acknowledgement.go" {
		historyAcknowledgementSource(r, rel, file)
		return
	}
	if rel == "internal/feature/history/pose.go" {
		historyPoseSource(r, rel, file)
		return
	}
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
			"installHistoryComponentReading": {"!a.historyFrameValid(frame)", "report.Scene != frame.scene", "Projection: historyProjectionToken(p)", "Instance: p.commandInstance", "FindReveal: p.historyFindReveal", "RevealSerial: p.historyRevealSerial", "List: p.historyReadingVersion", "Graph: p.historyGraphReadingVersion", "Conditions: p.historyConditionReadingVersion", "accepted := p.timeline.AcceptFrame(frame.model, current, report.Reading, report.GraphViewport, p.restoreUnfinished)", "if accepted.List || accepted.Graph || accepted.Conditions", "p.timeline = p.timeline.WithLivePose(report.Reading, accepted)", "if accepted.Reveal", "if accepted.Viewport"},
			"historyFrameValid":              {"a.current() == frame.owner", "frame.owner.commandEpoch == frame.epoch", "frame.owner.current() == frame.page", "frame.page.commandInstance == frame.instance", "a.commandRun() == frame.run"},
			"selectIntent":                   {`intent.Source != "button" && intent.Source != "menu"`, "!b.valid()", "intent.Sequence == 0", "intent.Projection != historyProjectionToken(b.frame.page)", "intent.Base != historySelectionToken(b.frame.page)", "b.selections[intent.Sequence]", "history.SelectionArgs(intent)", "args.Repository, args.Page = b.frame.ownerKey, b.frame.page.ID()", `ID: "history.select"`, "history.SelectionReceipt(intent.Sequence, executed,", "return historySelectionToken(b.frame.page)", "return b.app.historyFrameValid(b.frame)", "return b.finishSelection(intent, result)"},
			"describeMenu":                   {"!b.valid()", "b.frame.rows.Index(request.Row)", "history.ColumnItems(", "b.scopes[scope] = history.OfferMenu(b.expected, historySelectionToken(b.frame.page), items)"},
			"chooseMenu":                     {"b.scopes[choice.Scope]", "scope.Entry(choice.Key)", "!ok || !permitted || !b.valid()", "!scope.Matches(b.expected,", "return historySelectionToken(b.frame.page)", "b.app.navigationMenuValid(b.frame.plan)", "b.frame.plan.requests[choice.Key]", "history.ResolveChoice(choice, input, ok, b.app.tr)", "delete(b.scopes, choice.Scope)", `ID: "history.graph.spacing"`, "b.app.ExecuteUICommand(request)"},
			"consumeHistoryReport":           {"report.Scene != frame.scene", "a.historyProofs.VerifyMenu(frame.proofSource(), report.MenuResult)", "bridge.app.historyProofs.VerifySelection(bridge.frame.proofSource(), report.Selection, report.SelectionResult)", "!bridge.valid()", "action.Scene != frame.scene", "action.Token != frame.token", "frame.plan.requests[action.Key]", "history.RecognizesInput(&meta, input.Key)", "history.ConfirmedFocus(&meta, report.FocusConsumed, frame.page.historyFocusSerial, frame.page.timeline.ConditionFocus())", "event.Interpret(&meta, &frame.model, frame.page.timeline.Cursor)", "if plan.Registered", "!a.navigationMenuValid(frame.plan)", "event.RegisteredInput(request.ID, &meta, frame.page.timeline.Draft(), ownFilterDraft)", "plan.Input.Repository, plan.Input.Page = frame.ownerKey, frame.page.ID()", "request.Source = action.Source", "a.ExecuteUICommand(request)"},
			"finishSelection":                {"b.app.historyProofs.Selection(b.frame.proofSource(), intent, result)", "b.selections[intent.Sequence] = result"},
			"menuResult":                     {"b.app.historyProofs.SignMenu(b.frame.proofSource(), result)"},
			"proofSource":                    {"frame.run, frame.owner, frame.epoch, frame.page, frame.instance, frame.scene"},
		}
		if rel == "internal/app/history_reading.go" && fn.Name.Name == "historyComponentPose" {
			for _, guard := range []string{"p.historySource.owner != p", "p.historySource.native.Read()", "report.Scene != p.historySource.scene", "report.Rows != p.timeline.ReadingRowsToken(p.commandInstance)", "p.timeline.Visible() == 0", "viewstate.ValidCoordinate"} {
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
			const released = "p.timeline.WithFinalPose(native.Reading, history.ReadingVersions{List: p.historyReadingVersion, Graph: p.historyGraphReadingVersion, Conditions: p.historyConditionReadingVersion})"
			for _, guard := range []string{"p.historyComponentPose()", "p.timeline = " + released} {
				if !strings.Contains(body, guard) {
					issue("release primitive version guard missing")
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					for _, lhs := range x.Lhs {
						text := nodePublicationText(lhs)
						if strings.HasPrefix(text, "p.") && nodePublicationText(x) != "p.timeline = "+released {
							issue("release primitive writes business state")
						}
					}
				case *ast.CallExpr:
					if !slices.Contains([]string{"p.historyComponentPose()", released}, nodePublicationText(x)) {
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

// Only these primitive assignments may cross a history scene release.
// Check guards and values here even if the host still uses the approved call.
func historyPoseSource(r *Report, rel string, file *ast.File) {
	issue := func(why string) { r.Violations = append(r.Violations, "history "+why+": "+rel) }
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		body := nodePublicationText(fn.Body)
		switch fn.Name.Name {
		case "AcceptFrame":
			if fn.Body == nil || len(fn.Body.List) != 5 {
				issue("original command or receipt guard missing")
				continue
			}
			for i, expected := range []string{
				"projection, comparing, model := frame.ReadingIdentity()",
				"if current.Projection != projection || reading.Rows != model.Rows || !comparing && reading.Rows != s.ReadingRowsToken(current.Instance) {\n\treturn AcceptedReading{}\n}",
				"count := frame.Count()",
				"if count == 0 && restoring() {\n\treturn AcceptedReading{}\n}",
				"return current.Versions.Accept(model, reading, count, comparing, viewport, current.FindReveal, current.RevealSerial)",
			} {
				if nodePublicationText(fn.Body.List[i]) != expected {
					issue("original command or receipt guard missing")
				}
			}
		case "Accept":
			for _, guard := range []string{"reading.Version == model.Version", "reading.Version == versions.List", "reading.GraphVersion == model.GraphVersion", "reading.GraphVersion == versions.Graph", "reading.ConditionVersion == model.ConditionVersion", "reading.ConditionVersion == versions.Conditions", "position.Row >= 0", "position.Row < max(1, count)", "viewstate.ValidCoordinate(position.Offset)", "viewstate.ValidCoordinate(float64(viewport))", "viewstate.ValidCoordinate(float64(reading.GraphX))", "viewstate.ValidCoordinate(float64(reading.ConditionX))", "viewstate.ValidCoordinate(float64(reading.ConditionY))", "if comparing", "reading.RevealSerial == findReveal", "reading.RevealSerial == serial"} {
				if !strings.Contains(body, guard) {
					issue("original command or receipt guard missing")
				}
			}
		case "WithFinalPose", "WithLivePose":
			allowed := map[string]string{
				"native.Version == versions.List":                "s = s.WithPosition(native.Position)",
				"native.GraphVersion == versions.Graph":          "s = s.WithGraphX(native.GraphX)",
				"native.ConditionVersion == versions.Conditions": "s = s.WithConditionX(native.ConditionX).WithConditionY(native.ConditionY)",
			}
			if fn.Name.Name == "WithLivePose" {
				allowed = map[string]string{
					"accepted.List":       "s = s.WithPosition(reading.Position)",
					"accepted.Graph":      "s = s.WithGraphX(reading.GraphX)",
					"accepted.Conditions": "s = s.WithConditionX(reading.ConditionX).WithConditionY(reading.ConditionY)",
				}
			}
			if fn.Body == nil || len(fn.Body.List) != 4 {
				issue("release primitive writes business state")
				continue
			}
			for _, statement := range fn.Body.List[:3] {
				branch, ok := statement.(*ast.IfStmt)
				if !ok || branch.Init != nil || branch.Else != nil || len(branch.Body.List) != 1 {
					issue("release primitive writes business state")
					continue
				}
				key := nodePublicationText(branch.Cond)
				if allowed[key] != nodePublicationText(branch.Body.List[0]) {
					issue("release primitive version guard missing")
				}
				delete(allowed, key)
			}
			if len(allowed) != 0 || nodePublicationText(fn.Body.List[3]) != "return s" {
				issue("release primitive writes business state")
			}
		}
	}
}

func historyAcknowledgementSource(r *Report, rel string, file *ast.File) {
	guards := map[string][]string{
		"seal":             {`if a.key == ""`, "a.key = operation.Token()", "{source, kind, value}", "hmac.New(sha256.New, []byte(a.key))", "mac.Write(raw)", "hex.EncodeToString(mac.Sum(nil))"},
		"Selection":        {`result.Proof = ""`, "result.Proposal = cmdkernel.Key(intent)", `a.seal(source, "selection", result)`},
		"SignMenu":         {`result.Proof = ""`, `a.seal(source, "menu", result)`},
		"VerifyMenu":       {`if a.key == ""`, `result.Proof = ""`, `proof != "" && hmac.Equal([]byte(proof), []byte(a.seal(source, "menu", result)))`},
		"VerifySelection":  {`if a.key == ""`, `plain.Proof = ""`, "result.Sequence != intent.Sequence", "result.Proposal != cmdkernel.Key(intent)", `proof == "" || !hmac.Equal([]byte(proof), []byte(a.seal(source, "selection", plain)))`},
		"SelectionReceipt": {`effect.Kind == "history.selection.applied" && effect.After.SelectionKey == selected() && current()`, "result.Accepted = true"},
	}
	historyCommandGuards(r, rel, file, guards)
}
func historyCommandGuards(r *Report, rel string, file *ast.File, guards map[string][]string) {
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		body := nodePublicationText(fn.Body)
		for _, guard := range guards[fn.Name.Name] {
			if !strings.Contains(body, guard) {
				r.Violations = append(r.Violations, "history original command or receipt guard missing: "+rel+"."+fn.Name.Name+" "+guard)
			}
		}
		delete(guards, fn.Name.Name)
	}
	if len(guards) != 0 {
		r.Violations = append(r.Violations, "history original command or receipt source missing: "+rel)
	}
}
