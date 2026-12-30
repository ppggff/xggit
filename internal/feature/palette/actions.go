package palette

import (
	"encoding/json"
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/commandui"
	"xggit/internal/commandview"
)

// ReportTargets contains only the original presentation. The library uses
// its own versioned store. The panel binds each action to the object it uses.
type ReportTargets struct {
	Library string
	Panel   commandview.Panel
	Choices CommandList
}

func (t *ReportTargets) Token(kind commandview.ActionKind) string {
	if t.Library != "" {
		return t.Library
	}
	return t.Panel.Gesture(kind)
}

func (t *ReportTargets) Accepts(live *ReportTargets, kind commandview.ActionKind) bool {
	key := t.Token(kind)
	return key != "" && key == live.Token(kind)
}

// Check all pending actions before adopting any component state. A report
// may also contain a text input or an output reader without a command.
func (t *ReportTargets) Current(live *ReportTargets, r *commandui.Report) bool {
	if t.Library != "" {
		return t.Library == live.Library
	}
	if len(r.Inputs) > 0 && !t.Accepts(live, commandview.EditField) ||
		r.HasBody && !t.Accepts(live, commandview.ReaderAction) {
		return false
	}
	for _, action := range r.Actions {
		if action.Token != t.Token(action.Kind) || !t.Accepts(live, action.Kind) {
			return false
		}
		if action.Kind == commandview.SelectCommand {
			title, disabled, ok := live.Choices.Find(action.Value)
			if !ok || !slices.Contains(t.Panel.Commands, panelChoice(action.Value, title, disabled)) {
				return false
			}
		}
	}
	return true
}

// ActionContext belongs to one native report. The window rechecks the
// original frame before every action and updates only the versions affected
// by edits accepted earlier in this same report.
type ActionContext struct {
	Library                                     bool
	Scope, Expected, DraftToken, ReaderIdentity string
	Request, ExecutionID                        string
	FormToken                                   func() string
}
type Submission struct {
	Query, Execute, Continue, FormEdit, Cancel bool
	ID                                         string
	Arguments                                  json.RawMessage
}

// Plan has no command port. In particular, execution consumes the captured
// request, not a newly inferred command or the current form selection.
func (c ActionContext) Plan(v *commandview.Values, action commandui.Action) (Submission, error) {
	body := &v.Output
	if c.Library {
		body = &v.Source
	}
	if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" && action.Source != "internal" {
		return Submission{}, fmt.Errorf("未知命令事件来源")
	}
	if c.Library && action.DraftToken != v.Definition.Token {
		return Submission{}, fmt.Errorf("原定义动作已失效")
	}
	id := ""
	args := map[string]any{}
	continued := false
	switch action.Kind {
	case commandview.ClosePanel, commandview.CloseLibrary:
		id = "panel.close"
		args["panel"] = "commands"
		if c.Library {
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
		if c.Library {
			return Submission{}, fmt.Errorf("无效状态查询入口")
		}
		return Submission{Query: true}, nil
	case commandview.CopyResult:
		if c.Library || !v.Panel.HasResult {
			return Submission{}, fmt.Errorf("原命令结果不可复制")
		}
		id = "clipboard.copy"
		args["kind"], args["target"] = "command-result", c.Request
	case commandview.SelectCommand:
		if c.Library || !slices.ContainsFunc(v.Panel.Commands, func(c commandview.Choice) bool { return c.ID == action.Value }) {
			return Submission{}, fmt.Errorf("未知表单命令")
		}
		id = "commands.form"
		args["mode"], args["target"], args["projectionToken"] = "select", action.Value, c.FormToken()
	case commandview.EditField:
		if c.Library || action.Target != v.Panel.CommandID || !slices.ContainsFunc(v.Panel.Fields, func(field commandview.Field) bool { return field.Name == action.Name }) {
			return Submission{}, fmt.Errorf("原命令字段已变化")
		}
		id = "commands.form"
		args["mode"], args["target"], args["fields"], args["projectionToken"] = "edit", v.Panel.CommandID, []cmdexec.FormField{{Name: action.Name, Value: action.Value}}, c.FormToken()
		continued = true
	case commandview.Execute:
		if c.Library || action.Target != v.Panel.CommandID || c.ExecutionID == "" {
			return Submission{}, fmt.Errorf("原命令表单不可执行")
		}
		return Submission{Execute: true}, nil
	case commandview.CancelSequence:
		if c.Library || !v.Panel.SequenceRunning || action.Target != v.Panel.SequenceID {
			return Submission{}, fmt.Errorf("原组合运行已变化")
		}
		id = "commands.sequence.cancel"
		args["target"] = v.Panel.SequenceID
	case commandview.ExpandOutput:
		if c.Library || !v.Panel.OutputLimited {
			return Submission{}, fmt.Errorf("原结果展开不可用")
		}
		id = "commands.output"
		args["projectionToken"], args["expanded"] = v.Panel.OutputToken, action.Enabled
	case commandview.LibraryFilter:
		if !c.Library || (action.Name != "query" && action.Name != "kind" && action.Name != "source") {
			return Submission{}, fmt.Errorf("未知命令库筛选")
		}
		id = "commands.library.filter"
		args[action.Name], args["projectionToken"] = action.Value, c.Expected
		continued = true
	case commandview.LibrarySelect:
		if !c.Library || !slices.ContainsFunc(v.Library.Rows, func(row commandview.Row) bool { return row.ID == action.Target }) {
			return Submission{}, fmt.Errorf("命令不在原列表中")
		}
		id = "commands.library.select"
		args["target"], args["projectionToken"] = action.Target, c.Expected
	case commandview.OpenForm:
		if !c.Library || action.Target != v.Library.Selected {
			return Submission{}, fmt.Errorf("原命令选择已变化")
		}
		id = "commands.open"
		args["target"] = action.Target
	case commandview.NewDefinition:
		if !c.Library {
			return Submission{}, fmt.Errorf("无效定义入口")
		}
		id = "commands.definition.new"
		args["kind"] = action.Mode
	case commandview.EditDefinition:
		if !c.Library || action.Target != v.Library.Selected {
			return Submission{}, fmt.Errorf("原定义选择已变化")
		}
		id = "commands.definition.edit"
		args["mode"], args["target"] = action.Mode, action.Target
	case commandview.ArchiveDefinition:
		if !c.Library || action.Target != v.Library.Selected || v.Library.Revision == "" {
			return Submission{}, fmt.Errorf("原定义修订已变化")
		}
		id = "commands.definition.archive"
		args["mode"], args["target"], args["revision"] = action.Mode, action.Target, v.Library.Revision
	case commandview.SaveDefinition, commandview.DiscardDefinition, commandview.EditorAction, commandview.OpenTemplates:
		if !c.Library || v.Definition.ID == "" || c.DraftToken == "" {
			return Submission{}, fmt.Errorf("原定义草稿不可用")
		}
		if action.Kind == commandview.OpenTemplates {
			id = "commands.library.open"
			args["query"], args["kind"], args["source"], args["target"], args["projectionToken"] = "", "all", "builtin", "ui.state", c.Expected
			break
		}
		id = "commands.definition.editor"
		args["target"], args["projectionToken"] = v.Definition.ID, c.DraftToken
		switch action.Kind {
		case commandview.SaveDefinition:
			id = "commands.definition.save"
		case commandview.DiscardDefinition:
			id = "commands.definition.discard"
		case commandview.EditorAction:
			args["mode"] = action.Mode
			if action.Mode == "insert" {
				if action.Target != v.Library.Selected || !v.Library.CanInsert {
					return Submission{}, fmt.Errorf("原模板已变化")
				}
				args["source"] = v.Library.Selected
			}
			if action.Name == "line" {
				args["line"] = action.Value
			}
		}
	case commandview.ReaderAction:
		if !body.Loaded || action.Identity != body.Identity || action.Lifetime != body.Lifetime {
			return Submission{}, fmt.Errorf("原阅读目标已变化")
		}
		intent := action.Reader
		id = "reader.control"
		args["scope"], args["source"], args["target"], args["projectionToken"], args["mode"] = c.Scope, body.Source, "source", c.ReaderIdentity, intent.Mode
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
				return Submission{}, fmt.Errorf("未知查找选项")
			}
			args[intent.Option] = intent.Enabled
		}
		continued = intent.Mode == "find.edit" || intent.Mode == "goto"
	default:
		return Submission{}, fmt.Errorf("未知命令界面意图")
	}
	// A native shortcut may be queued after an acknowledged own edit between
	// frames. It still needs the original scene/body, never an ambient target.
	if action.Identity != "" && (action.Identity != body.Identity || action.Lifetime != body.Lifetime) {
		return Submission{}, fmt.Errorf("原正文快捷键已变化")
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return Submission{}, err
	}

	return Submission{ID: id, Arguments: raw, Continue: continued, FormEdit: action.Kind == commandview.EditField, Cancel: action.Kind == commandview.CancelSequence}, nil
}
