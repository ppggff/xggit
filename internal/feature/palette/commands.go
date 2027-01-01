package palette

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Host exposes borrowed values and native reading reports. The command
// coordinator alone installs the result and owns the lifetime of live editors.
type Host interface {
	feature.Host
	Window() Window
	Prefill(string) (string, []cmdexec.FormField, error)
	FormInputs(FormRequest) (map[string]string, FormAdjustment)
	Arguments(string) json.RawMessage
	Matching() []string
	Capture(string) error
	Mount(string) (SourceReading, error)
	Coordinate(*Change) (feature.Intent[Host], error)
}

type action uint8

const (
	opLibraryOpen action = iota + 1
	opLibraryFilter
	opLibrarySelect
	opNew
	opEdit
	opDraft
	opEditor
	opInput
	opStep
	opBinding
	opSave
	opDiscard
	opArchive
)
const (
	AvailableOutput feature.AvailabilityID = "command-output"
)

func Feature() feature.Feature[Host] {
	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	boolean := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean", Required: true}
	}
	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	fields := feature.Parameter{Name: "fields", Title: "编辑字段", Type: "object[]", Fields: []feature.Parameter{str("name", "字段", true), feature.DraftValue()}}
	target := str("target", "用户定义 ID", true)
	token := str("projectionToken", "定义草稿版本", false)
	return feature.Feature[Host]{Name: "palette",
		States: []feature.StateContract{
			{ID: string(feature.StateCommandPanel), Owners: []string{"workspace", "current-run"}, Fields: []string{"commandForm", "commandOutput", "commandLibrary", "panels", "notifications"}, Default: "原表单/空结果和面板默认；通知历史为空并收起", Save: "原workspace表单/阅读及最近50条通知历史；执行、当前弹出和通知展开不保存", SaveFailure: "保未提交参数和真实执行前缀、旧有效快照", Restore: "直接安装只读历史及原表单/阅读，不重弹通知、执行选中命令或继续组合"},
			{ID: string(feature.StateCommandDefinitions), Owners: []string{"application-settings", "workspace", "current-run"}, Fields: []string{"commandDefinitions", "userShortcuts", "readers", "commandLibrary"}, Default: "原定义目录/空新建草稿；Source与Reading唯一Core归属", Save: "原定义存储与workspace草稿/阅读；明确save才保存定义和绑定", SaveFailure: "保原已保存定义/绑定、未提交Source和实际前缀", Restore: "直接安装定义/草稿/阅读；不保存草稿、不执行组合/步骤"},
		},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{ID: "commands.library.open", Windows: feature.DismissCommandPanel, Outcomes: feature.Publishes("panel.opened"), Title: "命令库", Action: "open-panel", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandPanel, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{feature.From(str("target", "命令 ID", false), feature.FromCommand), str("query", "搜索命令", false), feature.Parameter{Name: "kind", Title: "命令类型", Type: "string", Enum: []string{"all", "action", "query", "preset", "composite"}}, feature.Parameter{Name: "source", Title: "命令来源", Type: "string", Enum: []string{"all", "builtin", "user", "archived"}}, str("projectionToken", "命令库版本", false)}}, prepareLibraryOpen),
			feature.NewCommand(feature.Definition{ID: "commands.library.filter", Outcomes: feature.Publishes("command.library.filtered"), Title: "筛选命令库", Action: "command-library", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandPanel, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{str("query", "搜索命令", false), feature.Parameter{Name: "kind", Title: "命令类型", Type: "string", Enum: []string{"all", "action", "query", "preset", "composite"}}, feature.Parameter{Name: "source", Title: "命令来源", Type: "string", Enum: []string{"all", "builtin", "user", "archived"}}, str("projectionToken", "命令库版本", false)}}, prepareLibraryFilter),
			feature.NewCommand(feature.Definition{ID: "commands.library.select", Outcomes: feature.Publishes("command.library.selected"), Title: "选择库中命令", Action: "command-library", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandPanel, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{feature.From(str("target", "命令 ID", true), feature.FromCommand), str("projectionToken", "命令库版本", false)}}, prepareLibrarySelect),
			feature.NewCommand(feature.Definition{ID: "commands.form", Outcomes: feature.Publishes("command.form.applied"), Title: "编辑命令表单", Action: "command-form", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandPanel, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{choice("mode", "表单操作", "select", "edit"), feature.From(str("target", "命令 ID", false), feature.FromCommand), feature.Parameter{Name: "fields", Title: "参数草稿", Type: "object[]", Fields: []feature.Parameter{str("name", "参数名", true), feature.DraftValue()}}, str("projectionToken", "表单版本", false)}}, form),
			feature.NewCommand(feature.Definition{ID: "commands.output", Outcomes: feature.Publishes("command.output.applied"), Target: feature.TargetPolicy{Subject: feature.CommandOutput.Fixed}, Title: "展开或收起命令结果", Action: "layout", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: AvailableOutput, State: feature.StateCommandPanel, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{boolean("expanded", "展开完整结果"), str("projectionToken", "命令结果版本", false)}}, output),
			feature.NewCommand(feature.Definition{ID: "commands.open", Outcomes: feature.Publishes("command.form.applied", "panel.focus.deferred", "panel.task.cancel.requested").And(feature.PanelOpening()), Title: "命令与状态", Action: "open-panel", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandPanel, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{feature.From(str("target", "命令 ID", false), feature.FromCommand), feature.From(str("operation", "操作记录 ID", false), feature.FromAction), feature.Parameter{Name: "fields", Title: "参数草稿", Type: "object[]", Fields: []feature.Parameter{str("name", "参数名", true), feature.DraftValue()}}}}, open),
			feature.NewCommand(feature.Definition{ID: "commands.definition.new", Windows: feature.DismissCommandPanel, Outcomes: feature.Publishes("definition.draft.opened"), Title: "新建用户命令", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{choice("kind", "定义类型", "preset", "composite")}}, prepareNew),
			feature.NewCommand(feature.Definition{ID: "commands.definition.edit", Windows: feature.DismissCommandPanel, Outcomes: feature.Publishes("definition.draft.opened"), Title: "编辑或复制命令", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{feature.From(str("target", "命令 ID", true), feature.FromCommand), choice("mode", "编辑方式", "edit", "copy")}}, prepareEdit),
			feature.NewCommand(feature.Definition{ID: "commands.definition.draft", Outcomes: feature.Publishes("definition.draft.applied"), Title: "编辑定义草稿", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, ArgumentLimit: SourceBytes*6 + 2048, Parameters: []feature.Parameter{target, fields, token}}, prepareDraft),
			feature.NewCommand(feature.Definition{ID: "commands.definition.editor", Outcomes: feature.Publishes("definition.editor.applied"), Title: "操作定义编辑器", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{target, choice("mode", "编辑器操作", "format", "fold-all", "unfold-all", "toggle-fold", "insert", "find", "focus", "reveal"), feature.From(str("source", "模板命令 ID", false), feature.FromCommand), str("line", "行号", false), str("query", "查找文本", false), token}}, prepareEditor),
			feature.NewCommand(feature.Definition{ID: "commands.definition.input", Outcomes: feature.Publishes("definition.draft.applied"), Title: "编辑命令输入", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{target, choice("mode", "输入操作", "add", "remove", "edit"), str("input", "输入 ID", false), fields, token}}, prepareInput),
			feature.NewCommand(feature.Definition{ID: "commands.definition.step", Outcomes: feature.Publishes("definition.draft.applied"), Title: "编辑命令步骤", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{target, choice("mode", "步骤操作", "add", "remove", "move", "select", "edit"), str("step", "步骤 ID", false), str("direction", "移动方向", false), fields, token}}, prepareStep),
			feature.NewCommand(feature.Definition{ID: "commands.definition.binding", Outcomes: feature.Publishes("definition.draft.applied"), Title: "编辑参数绑定", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{target, choice("mode", "绑定操作", "add", "remove", "edit"), str("step", "步骤 ID", true), str("binding", "绑定 ID", false), fields, token}}, prepareBinding),
			feature.NewQuery(feature.Definition{ID: "commands.definition.validate", Title: "校验用户命令", Action: "command-definition", PageForm: true, Admission: feature.AdmitForeground, Availability: feature.AvailableObservation, Parameters: []feature.Parameter{str("target", "用户定义 ID", false)}}, validate),
			feature.NewCommand(feature.Definition{ID: "commands.definition.save", Outcomes: feature.Publishes("definition.saved"), Title: "保存用户命令", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{target, token}}, prepareSave),
			feature.NewCommand(feature.Definition{ID: "commands.definition.discard", Outcomes: feature.Publishes("definition.draft.discarded"), Title: "丢弃定义草稿", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{target, token}}, prepareDiscard),
			feature.NewCommand(feature.Definition{ID: "commands.definition.archive", Outcomes: feature.Publishes("definition.archived"), Title: "归档或恢复定义", Action: "command-definition", PageForm: true, CheckTypes: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateCommandDefinitions, Result: feature.ResultDefinitions, Parameters: []feature.Parameter{target, choice("mode", "定义操作", "archive", "restore"), str("revision", "定义修订", true)}}, prepareArchive),
		}}
}
func (p State) OutputDisabled() string {
	if !p.outputLimited {
		return "当前结果无需展开"
	}
	return ""
}

type validationArgs struct {
	Target string `json:"target,omitempty"`
}

func validate(h Host, v validationArgs) (any, *cmdkernel.Error) {
	if value, ok := h.Window().Validate(v.Target); ok {
		return value, nil
	}
	return nil, &cmdkernel.Error{Code: "unknown_definition", Message: "用户定义不存在"}
}
func definition(h Host, op action, args Edit) (feature.Intent[Host], error) {
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	v, err := h.Window().prepareDefinition(h, op, args)
	if err != nil {
		return nil, err
	}
	v.definition = true
	return h.Coordinate(v)
}
func library(h Host, op action, args LibraryArgs) (feature.Intent[Host], error) {
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	v, err := h.Window().prepareLibrary(h, op, args)
	if err != nil {
		return nil, err
	}
	return h.Coordinate(v)
}

type Edit struct {
	Target          string              `json:"target,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
	Mode            string              `json:"mode,omitempty"`
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	Direction       string              `json:"direction,omitempty"`
	Source          string              `json:"source,omitempty"`
	Kind            string              `json:"kind,omitempty"`
	Step            string              `json:"step,omitempty"`
	Input           string              `json:"input,omitempty"`
	Binding         string              `json:"binding,omitempty"`
	Revision        string              `json:"revision,omitempty"`
	Query           *string             `json:"query,omitempty"`
	Line            string              `json:"line,omitempty"`
}

type LibraryArgs struct {
	Target          string  `json:"target,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Query           *string `json:"query,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Source          string  `json:"source,omitempty"`
}

type FormArgs struct {
	Mode            string              `json:"mode,omitempty"`
	Target          string              `json:"target,omitempty"`
	Fields          []cmdexec.FormField `json:"fields,omitempty"`
	ProjectionToken string              `json:"projectionToken,omitempty"`
}

type OpenArgs struct {
	Operation string              `json:"operation,omitempty"`
	Target    string              `json:"target,omitempty"`
	Fields    []cmdexec.FormField `json:"fields,omitempty"`
}

type OutputArgs struct {
	Expanded        *bool  `json:"expanded,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

func prepareNew(h Host, v Edit) (feature.Intent[Host], error)     { return definition(h, opNew, v) }
func prepareEdit(h Host, v Edit) (feature.Intent[Host], error)    { return definition(h, opEdit, v) }
func prepareDraft(h Host, v Edit) (feature.Intent[Host], error)   { return definition(h, opDraft, v) }
func prepareEditor(h Host, v Edit) (feature.Intent[Host], error)  { return definition(h, opEditor, v) }
func prepareInput(h Host, v Edit) (feature.Intent[Host], error)   { return definition(h, opInput, v) }
func prepareStep(h Host, v Edit) (feature.Intent[Host], error)    { return definition(h, opStep, v) }
func prepareBinding(h Host, v Edit) (feature.Intent[Host], error) { return definition(h, opBinding, v) }
func prepareSave(h Host, v Edit) (feature.Intent[Host], error)    { return definition(h, opSave, v) }
func prepareDiscard(h Host, v Edit) (feature.Intent[Host], error) { return definition(h, opDiscard, v) }
func prepareArchive(h Host, v Edit) (feature.Intent[Host], error) { return definition(h, opArchive, v) }
func prepareLibraryOpen(h Host, v LibraryArgs) (feature.Intent[Host], error) {
	return library(h, opLibraryOpen, v)
}
func prepareLibraryFilter(h Host, v LibraryArgs) (feature.Intent[Host], error) {
	return library(h, opLibraryFilter, v)
}
func prepareLibrarySelect(h Host, v LibraryArgs) (feature.Intent[Host], error) {
	return library(h, opLibrarySelect, v)
}
