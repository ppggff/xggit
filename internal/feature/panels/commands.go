// Package panels owns window transitions, draft admission and the history
// of notifications. It never opens another command during preparation.
package panels

import (
	"xggit/internal/feature"
)

const stateOperationHistory feature.StateID = "operation-history"
const availableSettingsOpen feature.AvailabilityID = "settings-open"
const stateAbout feature.StateID = "about"
const availableDiagnostic feature.AvailabilityID = "diagnostic"

// Host joins changes of panel ownership to the execution that opened or
// dismissed the window. Readers and mounted editors remain with the host.
type Host interface {
	feature.Host
	Checking() (program, settings bool)
	Open(Opening) (feature.Intent[Host], error)
	Close(CloseRequest) (feature.Intent[Host], error)
	DraftToken(panel string) string
	EditDraft(DraftRequest) (feature.Intent[Host], error)
	Notices() State
	Mark(HistoryChange) (feature.Intent[Host], error)
}

func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name:  "panels",
		Rules: []feature.Rule[Host]{{ID: availableSettingsOpen, Unavailable: settingsUnavailable}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "operations.open", Outcomes: feature.PanelOpening(),
				Title:        "操作历史",
				Action:       "open-panel",
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: feature.AvailableBase,
				State:        stateOperationHistory,
				Result:       feature.ResultAuxiliary,
			}, operations),
			feature.NewCommand(feature.Definition{
				ID: "settings.open", Outcomes: feature.PanelOpening(),
				Title:        "设置",
				Action:       "open-panel",
				Parameters:   []feature.Parameter{{Name: "target", Title: "管理分类", Type: "string", Enum: []string{"settings", "drafts"}}},
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: availableSettingsOpen,
				State:        feature.StateSettingsDraft,
				Result:       feature.ResultAuxiliary,
			}, settings),
			feature.NewCommand(feature.Definition{
				ID: "repo.ssh.dialog", Outcomes: feature.PanelOpening(),
				Title:        "打开 SSH 仓库…",
				Action:       "open-panel",
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: feature.AvailableBase,
				State:        feature.StateSettingsDraft,
				Result:       feature.ResultAuxiliary,
			}, ssh),
			feature.NewCommand(feature.Definition{
				ID: "app.updates", Outcomes: feature.PanelOpening().After("settings", "panel.closed").After("activity", "panel.closed"),
				Title:        "版本与更新",
				Action:       "open-panel",
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: feature.AvailableBase,
				State:        feature.StateUpdate,
				Result:       feature.ResultUpdate,
			}, updates),
			feature.NewCommand(feature.Definition{
				ID: "app.about", Outcomes: feature.Publishes("panel.opened", "panel.refreshed"),
				Title:        "关于 xggit",
				Action:       "open-panel",
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: feature.AvailableBase,
				State:        stateAbout,
				Result:       feature.ResultAuxiliary,
			}, about),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.settings", Outcomes: feature.Publishes("panel.task.cancel.requested").And(feature.PanelOpening()),
				Title:        "打开日志设置",
				Action:       "diagnostics",
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: availableDiagnostic,
				State:        feature.StateLog,
				Result:       feature.ResultLog,
			}, logSettings),
			feature.NewCommand(feature.Definition{
				ID: "diagnostics.operations", Outcomes: feature.Publishes("panel.task.cancel.requested").And(feature.PanelOpening()),
				Title:        "返回关联操作历史",
				Action:       "diagnostics",
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: availableDiagnostic,
				State:        feature.StateLog,
				Result:       feature.ResultLog,
			}, logOperations),
			feature.NewCommand(feature.Definition{
				ID: "panel.close", Outcomes: feature.Publishes("panel.closed", "log.console.closed", "task.cancel.requested"), Target: feature.TargetPolicy{Subject: closeSubject},
				Title:        "关闭辅助面板",
				Action:       "close-panel",
				Parameters:   []feature.Parameter{{Name: "panel", Title: "面板", Type: "string", Required: true, Enum: []string{"activity", "commands", "command-library", "catalog", "settings", "message", "operations", "navigator", "export-notice", "notification", "ssh", "updates", "diagnostics", "about"}}, {Name: "projectionToken", Title: "原面板或通知身份", Type: "string"}},
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: feature.AvailableBase,
				State:        feature.StateCommandPanel,
				Result:       feature.ResultAuxiliary,
			}, closePanel),
			feature.NewCommand(feature.Definition{
				ID: "repo.draft", Outcomes: feature.Publishes("repository.draft.applied"),
				Title:        "编辑打开仓库草稿",
				Action:       "repository-draft",
				Parameters:   []feature.Parameter{{Name: "target", Title: "草稿类型", Type: "string", Required: true, Enum: []string{"local", "ssh"}}, {Name: "fields", Title: "表单草稿", Type: "object[]", Required: true, Fields: []feature.Parameter{{Name: "name", Title: "字段", Type: "string", Required: true}, feature.DraftValue()}}, {Name: "projectionToken", Title: "草稿版本", Type: "string"}},
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: feature.AvailableBase,
				State:        feature.StateSettingsDraft,
				Result:       feature.ResultAuxiliary,
			}, editDraft),
			feature.NewCommand(feature.Definition{
				ID: "notification.history", Outcomes: feature.Publishes("panel.notification.read", "panel.notification.cleared"), Target: feature.TargetPolicy{Subject: feature.NoticeHistory.Fixed},
				Title:        "管理通知记录",
				Action:       "notification",
				Parameters:   []feature.Parameter{{Name: "mode", Title: "通知操作", Type: "string", Required: true, Enum: []string{"read", "clear-read"}}, {Name: "projectionToken", Title: "通知记录版本", Type: "string", Required: true}},
				CheckTypes:   true,
				Admission:    feature.AdmitResolved,
				Availability: feature.AvailableBase,
				State:        feature.StateCommandPanel,
				Result:       feature.ResultAuxiliary,
			}, manageHistory),
		},
	}
}

func closeSubject(p feature.CommandInput) feature.Subject {
	switch p.Panel {
	case "notification":
		return feature.ActiveNotice
	case "export-notice":
		return feature.ExportNotice
	}
	return feature.NoSubject
}
