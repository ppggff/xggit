package app

// Native mount. Validate command panel and library reports against their original native
// frame.

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"reflect"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/commandui"
	"xggit/internal/commandview"
)

func (a *App) commandFrameToken(library bool) string {
	if library {
		return a.commandLibraryToken()
	}
	return a.commandPanelProjectionToken()
}
func (a *App) commandFrameValid(f commandFrame) bool {
	if a.closing || a.commandRun() != f.run || a.commandBook.store != f.store {
		return false
	}
	if f.library {
		return a.commandLibrary.Open() && a.commandLibrary.Session() == f.session
	}
	return a.commandPanel.Open() && a.commandPanel.Session() == f.session
}
func (a *App) acceptCommandSource(f commandFrame, body commandui.BodyReading) error {
	v := f.model.Values()
	original := v.Source
	if !f.library || !v.Definition.Visible || f.source == nil || !a.commandBook.SameDraft(v.Definition.ID, f.draft) || f.source != a.commandBook.texts[v.Definition.ID] || body.Identity != original.Identity || body.Lifetime != original.Lifetime || body.ReadingVersion != original.ReadingVersion {
		return fmt.Errorf("原定义输入已失效")
	}
	reading, err := json.Marshal(definitionSourceReading{Identity: original.Identity, Reading: body.Reading})
	if err != nil {
		return err
	}
	result := a.invokeCommand("commands.definition.draft", "button", draftInput{Target: v.Definition.ID, ProjectionToken: v.Definition.Token, Fields: []cmdexec.FormField{{Name: "source", Value: body.Text}, {Name: "reading", Value: string(reading)}}})
	if !a.commandFrameValid(f) {
		return fmt.Errorf("原定义输入现场已变化")
	}
	current := a.commandBook.Draft(v.Definition.ID)
	if current == nil {
		return fmt.Errorf("原定义已关闭")
	}
	accepted := result.Status == "completed" && result.Error == nil
	ed := a.commandBook.texts[current.ID]
	mount, _, mountErr := a.commandBodyBinding("definition")
	if mountErr != nil || ed == nil || mount.document != ed {
		return fmt.Errorf("原定义正文已替换")
	}
	if !accepted {
		a.commandBook.Book = a.commandBook.WithRejectedEdit(current.ID)
		current = a.commandBook.Draft(current.ID)
	}
	outcome := commandview.SourceOutcome{Scene: v.Library.Scene, Lifetime: body.Lifetime, BeforeIdentity: body.Identity, Identity: mount.identity, Candidate: body.Text, InputVersion: body.InputVersion, Text: ed.index.String(), ReadingVersion: current.ReaderEpoch(), ResetSerial: current.RejectSerial(), Reading: mount.reading, DraftToken: a.definitionDraftToken(current), LibraryToken: a.commandLibraryToken(), Accepted: accepted}
	a.commandUI.SourceOutcome(outcome)
	if result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	if !accepted {
		return fmt.Errorf("定义输入未完成发布")
	}
	return nil
}
func (a *App) consumeCommandReport(f commandFrame, report commandui.Report) error {
	v := f.model.Values()
	scene, token, body, scope := v.Panel.Scene, v.Panel.Token, v.Output, "command-output"
	if f.library {
		scene, token, body, scope = v.Library.Scene, v.Library.Token, v.Source, "definition"
	}
	if !a.commandFrameValid(f) || a.commandFrameToken(f.library) != token {
		return fmt.Errorf("命令视图已变化")
	}
	keys := map[string]bool{}
	if f.library {
		keys["command-library/query"] = true
	} else {
		for _, field := range v.Panel.Fields {
			keys["commands/argument/"+field.Name] = true
		}
	}
	if body.Loaded {
		keys[body.FindKey], keys[body.GoToKey] = true, true
	}
	for _, input := range report.Inputs {
		if !keys[input.Key] || input.Key == "" {
			return fmt.Errorf("未知命令输入组件")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	expected, draftToken, readerIdentity := token, v.Definition.Token, body.Identity
	if report.HasBody {
		native := report.Body
		if native.Identity != body.Identity || native.Lifetime != body.Lifetime || native.ReadingVersion != body.ReadingVersion {
			return fmt.Errorf("命令正文事件已失效")
		}
		if native.Edited {
			if err := a.acceptCommandSource(f, native); err != nil {
				return err
			}
			expected = a.commandFrameToken(f.library)
			draftToken = a.definitionDraftToken(a.commandBook.Draft(v.Definition.ID))
			m, _, err := a.commandBodyBinding(scope)
			if err != nil {
				return err
			}
			readerIdentity = m.identity
		} else {
			if err := a.installCommandComponentReading(scope, native); err != nil {
				return err
			}
			if !reflect.DeepEqual(body.Reading.Folds, native.Reading.Folds) {
				folds := native.Reading.Folds
				if folds == nil {
					folds = [][2]int{}
				}
				raw, _ := json.Marshal(folds)
				result := a.invokeCommand("reader.control", "button", readerInput{Scope: scope, Source: body.Source, Target: "source", ProjectionToken: readerIdentity, Mode: "folds.set", Folds: string(raw)})
				if result.Error != nil {
					return fmt.Errorf("%s", result.Error.Message)
				}
				if result.Status != "completed" {
					return fmt.Errorf("正文折叠未完成")
				}
				expected = a.commandFrameToken(f.library)
				if f.library {
					draftToken = a.definitionDraftToken(a.commandBook.Draft(v.Definition.ID))
				}
			}
		}
	}
	if f.library {
		p := a.commandLibrary
		if !validCommandScroll(report.ListReading, p.ListVersion()) || !validCommandScroll(report.DetailReading, p.DetailsVersion()) {
			return fmt.Errorf("无效命令库阅读位置")
		}
		a.commandLibrary = p.WithList(report.ListReading).WithDetails(report.DetailReading)
	} else {
		if !validCommandScroll(report.PanelReading, v.Panel.Reading.Version) {
			return fmt.Errorf("无效命令表单阅读位置")
		}
		a.commandPanel.State = a.commandPanel.WithScroll(report.PanelReading)
	}
	a.consumeReaderFocus(report.FocusConsumed, report.FocusIdentity)
	ownFormEdits := false
	for _, action := range report.Actions {
		if !a.commandFrameValid(f) || action.Scene != scene || action.Token != token || a.commandFrameToken(f.library) != expected {
			return fmt.Errorf("命令界面事件已失效")
		}
		if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" && action.Source != "internal" {
			return fmt.Errorf("未知命令事件来源")
		}
		if f.library && action.DraftToken != v.Definition.Token {
			return fmt.Errorf("原定义动作已失效")
		}
		id := ""
		args := map[string]any{}
		continued := false
		switch action.Kind {
		case commandview.ClosePanel, commandview.CloseLibrary:
			id = "panel.close"
			args["panel"] = "commands"
			if f.library {
				args["panel"] = "command-library"
			}
		case commandview.OpenPanel:
			id = "commands.open"
		case commandview.OpenNavigator:
			id = "navigation.open"
		case commandview.OpenLibrary:
			id = "commands.library.open"
			args["target"] = v.Panel.CommandID
		case commandview.QueryState:
			if f.library {
				return fmt.Errorf("无效状态查询入口")
			}
			result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "ui.state", Source: "console"})
			a.setCommandPanelResult(result)
			return nil
		case commandview.CopyResult:
			if f.library || !v.Panel.HasResult {
				return fmt.Errorf("原命令结果不可复制")
			}
			id = "clipboard.copy"
			args["kind"], args["target"] = "command-result", a.commandPanel.result.RequestID
		case commandview.SelectCommand:
			if f.library || !slices.ContainsFunc(v.Panel.Commands, func(c commandview.Choice) bool { return c.ID == action.Value }) {
				return fmt.Errorf("未知表单命令")
			}
			id = "commands.form"
			args["mode"], args["target"], args["projectionToken"] = "select", action.Value, a.commandFormState().Token
		case commandview.EditField:
			if f.library || action.Target != v.Panel.CommandID || !slices.ContainsFunc(v.Panel.Fields, func(field commandview.Field) bool { return field.Name == action.Name }) {
				return fmt.Errorf("原命令字段已变化")
			}
			id = "commands.form"
			args["mode"], args["target"], args["fields"], args["projectionToken"] = "edit", v.Panel.CommandID, []cmdexec.FormField{{Name: action.Name, Value: action.Value}}, a.commandFormState().Token
			continued, ownFormEdits = true, true
		case commandview.Execute:
			if f.library || action.Target != v.Panel.CommandID || f.execute.ID == "" {
				return fmt.Errorf("原命令表单不可执行")
			}
			request := f.execute
			if ownFormEdits {
				d, ok := a.formDefinition(request.ID)
				if !ok {
					return fmt.Errorf("原命令已不可用")
				}
				request.Arguments = a.panelCommandArguments(d)
				expected := a.uiStateToken()
				request.Expected = &expected
			}
			a.executePanelRequest(request)
			return nil
		case commandview.CancelSequence:
			if f.library || !v.Panel.SequenceRunning || action.Target != v.Panel.SequenceID {
				return fmt.Errorf("原组合运行已变化")
			}
			id = "commands.sequence.cancel"
			args["target"] = v.Panel.SequenceID
		case commandview.ExpandOutput:
			if f.library || !v.Panel.OutputLimited {
				return fmt.Errorf("原结果展开不可用")
			}
			id = "commands.output"
			args["projectionToken"], args["expanded"] = v.Panel.OutputToken, action.Enabled
		case commandview.LibraryFilter:
			if !f.library || (action.Name != "query" && action.Name != "kind" && action.Name != "source") {
				return fmt.Errorf("未知命令库筛选")
			}
			id = "commands.library.filter"
			args[action.Name], args["projectionToken"] = action.Value, expected
			continued = true
		case commandview.LibrarySelect:
			if !f.library || !slices.ContainsFunc(v.Library.Rows, func(row commandview.Row) bool { return row.ID == action.Target }) {
				return fmt.Errorf("命令不在原列表中")
			}
			id = "commands.library.select"
			args["target"], args["projectionToken"] = action.Target, expected
		case commandview.OpenForm:
			if !f.library || action.Target != v.Library.Selected {
				return fmt.Errorf("原命令选择已变化")
			}
			id = "commands.open"
			args["target"] = action.Target
		case commandview.NewDefinition:
			if !f.library {
				return fmt.Errorf("无效定义入口")
			}
			id = "commands.definition.new"
			args["kind"] = action.Mode
		case commandview.EditDefinition:
			if !f.library || action.Target != v.Library.Selected {
				return fmt.Errorf("原定义选择已变化")
			}
			id = "commands.definition.edit"
			args["mode"], args["target"] = action.Mode, action.Target
		case commandview.ArchiveDefinition:
			if !f.library || action.Target != v.Library.Selected || v.Library.Revision == "" {
				return fmt.Errorf("原定义修订已变化")
			}
			id = "commands.definition.archive"
			args["mode"], args["target"], args["revision"] = action.Mode, action.Target, v.Library.Revision
		case commandview.SaveDefinition, commandview.DiscardDefinition, commandview.EditorAction, commandview.OpenTemplates:
			if !f.library || v.Definition.ID == "" || draftToken == "" {
				return fmt.Errorf("原定义草稿不可用")
			}
			if action.Kind == commandview.OpenTemplates {
				id = "commands.library.open"
				args["query"], args["kind"], args["source"], args["target"], args["projectionToken"] = "", "all", "builtin", "ui.state", expected
				break
			}
			id = "commands.definition.editor"
			args["target"], args["projectionToken"] = v.Definition.ID, draftToken
			switch action.Kind {
			case commandview.SaveDefinition:
				id = "commands.definition.save"
			case commandview.DiscardDefinition:
				id = "commands.definition.discard"
			case commandview.EditorAction:
				args["mode"] = action.Mode
				if action.Mode == "insert" {
					if action.Target != v.Library.Selected || !v.Library.CanInsert {
						return fmt.Errorf("原模板已变化")
					}
					args["source"] = v.Library.Selected
				}
				if action.Name == "line" {
					args["line"] = action.Value
				}
			}
		case commandview.ReaderAction:
			if !body.Loaded || action.Identity != body.Identity || action.Lifetime != body.Lifetime {
				return fmt.Errorf("原阅读目标已变化")
			}
			intent := action.Reader
			id = "reader.control"
			args["scope"], args["source"], args["target"], args["projectionToken"], args["mode"] = scope, body.Source, "source", readerIdentity, intent.Mode
			if intent.HasQuery {
				args["query"] = intent.Query
			}
			if intent.HasLine {
				args["line"] = intent.Line
			}
			if intent.Direction != "" {
				args["direction"] = intent.Direction
			}
			if intent.Option != "" {
				if !slices.Contains([]string{"caseSensitive", "wholeWord", "regexp", "inSelection"}, intent.Option) {
					return fmt.Errorf("未知查找选项")
				}
				args[intent.Option] = intent.Enabled
			}
			continued = intent.Mode == "find.edit" || intent.Mode == "goto"
		default:
			return fmt.Errorf("未知命令界面意图")
		}
		// A native shortcut may be queued after an acknowledged own edit between
		// frames. It still needs the original scene/body, never an ambient target.
		if action.Identity != "" && (action.Identity != body.Identity || action.Lifetime != body.Lifetime) {
			return fmt.Errorf("原正文快捷键已变化")
		}
		raw, err := json.Marshal(args)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: raw, Source: action.Source})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if action.Kind == commandview.CancelSequence {
			if actual, ok := a.UICommandResult(v.Panel.SequenceID); ok {
				a.setCommandPanelResult(actual)
			}
		}
		if !continued || result.Status != "completed" {
			return nil
		}
		expected = a.commandFrameToken(f.library)
		if f.library && v.Definition.ID != "" {
			draftToken = a.definitionDraftToken(a.commandBook.Draft(v.Definition.ID))
		}
	}
	return nil
}
func (a *App) commandConsoleView(c *ui.Context, library bool) {
	if library && !a.commandLibrary.Open() || !library && !a.commandPanel.Open() {
		return
	}
	if a.commandUI == nil {
		a.commandUI = commandui.New()
	}
	frame := a.commandProjection(c, library)
	scope := "command-output"
	if library {
		scope = "definition"
	}
	var report commandui.Report
	if library {
		report = a.commandUI.Library(c, frame.model)
	} else {
		report = a.commandUI.Panel(c, frame.model)
	}
	if err := a.consumeCommandReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
	a.registerCommandNativeFocus(scope)
	a.releaseClosedCommandComponents()
}
func (a *App) commandPanelView(c *ui.Context)   { a.commandConsoleView(c, false) }
func (a *App) commandLibraryView(c *ui.Context) { a.commandConsoleView(c, true) }

type draftInput struct {
	cmdexec.Empty
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
	Target          string              `json:"target,omitempty"`
}
