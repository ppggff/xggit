package operations

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// StateID is the contract of the history, which opening its window also keeps.
const StateID feature.StateID = "operation-history"

var contract = feature.StateContract{ID: string(StateID), Owners: []string{"application-settings", "current-run"}, Fields: []string{"operations", "panels", "diagnostics"}, Default: "原operation/logconsole初值及实际历史记录", Save: "原operation存储和workspace面板过滤/阅读；记录只消费实际收据/终态", SaveFailure: "保真实已完成前缀及旧文件，明确记录保存失败", Restore: "直接装历史及面板；不重执行记录、不重放清空/诊断打开"}

const (
	filterCommand      = "operations.filter"
	selectCommand      = "operations.select"
	clearCommand       = "operations.clear"
	diagnosticsCommand = "operations.diagnostics"
	receiptsCommand    = "operations.receipts"
)

func Feature() feature.Feature[Host] {
	token := feature.Parameter{Name: "projectionToken", Title: "操作历史版本", Type: "string"}
	return feature.Feature[Host]{
		Name:   "operations",
		States: []feature.StateContract{contract},
		Parts:  []feature.Part{feature.NewPart("AppSavedPanels", Restore)},
		Commands: []feature.Command[Host]{
			feature.NewQuery(feature.Definition{
				ID: "operations.receipts", Target: feature.TargetPolicy{Subject: feature.OperationRecord.Fixed}, Title: "查询实际执行收据", Action: "operations-control",
				Parameters: []feature.Parameter{{From: feature.FromAction, Name: "target", Title: "操作记录 ID", Type: "string", Required: true}},
				Admission:  feature.AdmitForeground, Availability: feature.AvailableBase,
			}, receiptsOf),
			feature.NewCommand(feature.Definition{
				ID: "operations.filter", Outcomes: feature.Publishes("operations.view.applied"), Title: "筛选操作历史", Action: "operations-control",
				Parameters: []feature.Parameter{
					{Name: "query", Title: "搜索操作历史", Type: "string"},
					{Name: "scope", Title: "仓库范围", Type: "string", Enum: []string{"all", "repository"}},
					{Name: "result", Title: "操作结果", Type: "string", Enum: []string{allResults, abnormal, running, canceled}},
					token,
				},
				Admission: feature.AdmitResolved, Availability: feature.AvailableBase, State: StateID, Result: feature.ResultAuxiliary,
			}, prepareFilter),
			feature.NewCommand(feature.Definition{
				ID: "operations.select", Outcomes: feature.Publishes("operations.view.applied"), Target: feature.TargetPolicy{Subject: feature.OperationRecord.Fixed}, Title: "展开操作记录", Action: "operations-control",
				Parameters: []feature.Parameter{{From: feature.FromAction, Name: "target", Title: "操作记录 ID，空值收起", Type: "string"}, {Name: "visible", Title: "展开记录", Type: "boolean"}, token},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: StateID, Result: feature.ResultAuxiliary,
			}, prepareSelect),
			feature.NewCommand(feature.Definition{
				ID: "operations.clear", Outcomes: feature.Publishes("operations.history.cleared"), Target: feature.TargetPolicy{Subject: feature.OperationRecord.Fixed}, Title: "清空操作记录", Action: "operations-control",
				Parameters: []feature.Parameter{token},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: StateID, Result: feature.ResultAuxiliary,
			}, prepareClear),
			feature.NewCommand(feature.Definition{
				ID: "operations.diagnostics", Outcomes: feature.Publishes("operations.diagnostics.opened", "log.snapshot.loaded", "log.snapshot.partial").Reads().Closes("commands", "activity", "operations"), Target: feature.TargetPolicy{Subject: feature.OperationRecord.Fixed}, Title: "查看操作关联诊断", Action: "operations-control",
				Parameters: []feature.Parameter{{From: feature.FromAction, Name: "target", Title: "操作记录 ID", Type: "string", Required: true}, {Name: "task", Title: "操作任务键", Type: "string"}, token},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: StateID, Result: feature.ResultAuxiliary,
				Async: true, ApplicationControl: true,
			}, prepareLogs),
		},
	}
}

type ReceiptsRequest struct {
	Target string `json:"target"`
}

func receiptsOf(h Host, args ReceiptsRequest) (any, *cmdkernel.Error) {
	if v, ok := h.Store().ReceiptSnapshot(args.Target); ok {
		return Receipts{OperationID: args.Target, Summary: v.Summary(), History: v}, nil
	}
	return nil, &cmdkernel.Error{Code: "unknown_operation", Message: "操作记录已不再保留"}
}

// shownFor checks the argument with which a command names the list it was
// offered for.
func shownFor(h Host, token string) error {
	if token != "" && token != h.History().Token(h) {
		return fmt.Errorf("操作历史已变化，请重新查询")
	}
	return nil
}
