// Package cli owns the local query protocol, its projections and transient display state.
package cli

import (
	"strconv"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Host binds a command to the original observation, settings session or page.
// A query must return its actual snapshot, never perform a second observation.
type Host interface {
	feature.Host
	Before() any
	Specifications() any
	Result(string) (cmdexec.Result, bool)
	Status() Status
	Context(automation.Request) automation.Response
	Inputs(Action) Inputs
	Matches(MarkGroup, Location) bool
	Coordinate(Change) (feature.Intent[Host], error)
}

const stateMarks feature.StateID = "cli-marks"
const stateReport feature.StateID = "cli-report"

func Feature() feature.Feature[Host] {
	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}

	choice := func(name, title string, values ...string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: true, Enum: values}
	}
	return feature.Feature[Host]{
		Name: "cli",
		States: []feature.StateContract{{ID: string(stateReport), Owners: []string{"current-run"}, Fields: []string{"automation.reportVisible", "automation.usageCount", "automation.feedbackCount", "automation.usageActive", "automation.feedbackActive"},
			Default: "预览关闭，本次连接的计数初始为空", Save: "预览只属于本次设置会话。清空先核对报告版本与收集开关，再发布本机连接的新周期",
			SaveFailure: "保留原报告、去重记录和版本", Restore: "不恢复预览、计数或清空授权。是否收集仍由应用设置决定"},
			{ID: string(stateMarks), Owners: []string{"current-run", "page"}, Fields: []string{"automation"}, Default: "每位作者在本页初始没有标记", Save: "仅保留本次运行中的页与内容版本", SaveFailure: "保留原标记版本", Restore: "重启不安装标记，切页后旧标记失效"}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{ID: "automation.configure", Outcomes: feature.Publishes("automation.configured"), Title: "设置本机 CLI 连接", Action: "settings", PageForm: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateSettings, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{feature.Parameter{Name: "enabled", Title: "启用本机 CLI 连接", Type: "boolean"}}}, configure),
			feature.NewCommand(feature.Definition{ID: "automation.report", Outcomes: feature.Publishes("automation.report.show", "automation.report.hide", "automation.report.clear"), Target: feature.TargetPolicy{Subject: reportSubject}, Title: "管理 CLI 使用报告", Action: "settings", PageForm: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: stateReport, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{choice("kind", "报告操作", "show", "hide", "clear")}}, report),
			feature.NewQuery(feature.Definition{ID: "automation.context", Title: "查询已加载阅读上下文", Action: "settings", PageForm: true, Admission: feature.AdmitForeground, Availability: feature.AvailableObservation, Parameters: []feature.Parameter{str("run", "应用运行标识", true), str("repository", "仓库身份", true), str("page", "页面 ID", true), choice("mode", "上下文类型", "summary", "commit", "file", "diff-old", "diff-new"), str("revision", "正文版本", false), str("line", "起始行", false), str("count", "读取行数", false)}}, readContext),
			feature.NewQuery(feature.Definition{ID: "automation.status", Title: "查询本机 CLI 连接", Action: "settings", PageForm: true, Admission: feature.AdmitForeground, Availability: feature.AvailableObservation}, status),
			feature.NewQuery(feature.Definition{ID: "ui.state", Title: "查询 UI 状态", Action: "", PageForm: true, Admission: feature.AdmitForeground, Availability: feature.AvailableObservation}, current),
			feature.NewQuery(feature.Definition{ID: "ui.commands", Title: "查询命令列表", Action: "", PageForm: true, Admission: feature.AdmitForeground, Availability: feature.AvailableObservation}, specifications),
			feature.NewQuery(feature.Definition{ID: "ui.result", Title: "查询命令结果", Action: "", PageForm: true, Admission: feature.AdmitForeground, Availability: feature.AvailableObservation, Parameters: []feature.Parameter{str("requestId", "请求 ID", true)}}, result),
			feature.NewCommand(feature.Definition{ID: "ui.show", Outcomes: feature.OpenPage().Closes("commands"), Title: "显示已验证的代码或讨论", Action: "new-search-tab", PageForm: true, Needs: feature.NeedsPage, FrontOnly: true, Async: true, Candidate: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: feature.StateWorkspace, Result: feature.ResultRepository, Parameters: []feature.Parameter{str("repository", "仓库身份", false), str("page", "来源页", true), str("projectionToken", "前台现场", true)}}, show),
			feature.NewCommand(feature.Definition{ID: "ui.mark.set", Outcomes: feature.Publishes("automation.marks.changed"), Title: "显示 AI 标记", Action: "layout", PageForm: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: stateMarks, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{str("target", "组编号", true), str("revision", "新组修订", true)}}, setMark),
			feature.NewCommand(feature.Definition{ID: "ui.mark.clear", Outcomes: feature.Publishes("automation.marks.changed"), Title: "清除 AI 标记", Action: "layout", PageForm: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: stateMarks, Result: feature.ResultAuxiliary, Parameters: []feature.Parameter{str("target", "组编号", true), str("revision", "组修订", true), str("repository", "仓库身份", false), str("page", "标记页", false), str("projectionToken", "前台现场", false)}}, clearMark),
		},
	}
}

type ContextArgs struct {
	Run        string `json:"run"`
	Repository string `json:"repository"`
	Page       string `json:"page"`
	Mode       string `json:"mode"`
	Revision   string `json:"revision"`
	Line       string `json:"line"`
	Count      string `json:"count"`
}
type resultArgs struct {
	RequestID string `json:"requestId"`
}

func current(h Host, _ struct{}) (any, *cmdkernel.Error)        { return h.Before(), nil }
func specifications(h Host, _ struct{}) (any, *cmdkernel.Error) { return h.Specifications(), nil }
func status(h Host, _ struct{}) (any, *cmdkernel.Error)         { return h.Status(), nil }
func result(h Host, v resultArgs) (any, *cmdkernel.Error) {
	if r, ok := h.Result(v.RequestID); ok {
		return r, nil
	}
	return nil, &cmdkernel.Error{Code: "unknown_request", Message: "命令结果已不存在"}
}
func readContext(h Host, args ContextArgs) (any, *cmdkernel.Error) {
	req, ok := args.request()
	if !ok {
		return nil, &cmdkernel.Error{Code: "invalid_arguments", Message: "invalid_arguments"}
	}
	v := h.Context(req)
	if v.Error != nil {
		return nil, &cmdkernel.Error{Code: v.Error.Code, Message: v.Error.Message}
	}
	return v, nil
}
func (args ContextArgs) request() (automation.Request, bool) {
	start, count := 0, 0
	var err error
	if args.Line != "" {
		start, err = strconv.Atoi(args.Line)
		if err != nil || start < 1 {
			return automation.Request{}, false
		}
	}
	if args.Count != "" {
		count, err = strconv.Atoi(args.Count)
		if err != nil || count < 1 {
			return automation.Request{}, false
		}
	}
	req := automation.Request{Method: "context", Run: args.Run, Repository: args.Repository, Page: args.Page, Kind: args.Mode, Revision: args.Revision, StartLine: start, LineCount: count}
	if err = automation.Validate(req); err != nil {
		return automation.Request{}, false
	}
	return req, true
}

func reportSubject(p feature.CommandInput) feature.Subject {
	if p.Kind == "clear" {
		return feature.UsageReport
	}
	return feature.NoSubject
}
