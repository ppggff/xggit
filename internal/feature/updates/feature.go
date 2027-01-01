package updates

import "xggit/internal/feature"

const (
	CheckCommand   = "updates.check"
	InstallCommand = "updates.install"
	CancelCommand  = "updates.cancel"
	RevealCommand  = "updates.recovery.reveal"

	available feature.AvailabilityID = "updates"
)

// Feature is everything updates add to the application.
func Feature() feature.Feature[Host] {
	token := feature.Parameter{Name: "projectionToken", Title: "更新状态版本", Type: "string"}
	return feature.Feature[Host]{
		Name: "updates", Parts: []feature.Part{feature.NewPart("AppSavedPanels", RestorePanel)},
		States: []feature.StateContract{{
			ID: string(feature.StateUpdate), Owners: []string{"application-settings", "current-run"},
			Fields:      []string{"updates", "restart", "panels", "activity.updateAvailable", "notifications"},
			Default:     "原selfupdate状态机；自动检查开启；当前任务、候选与提醒记录默认为空",
			Save:        "原事务journal与备份；按渠道和源保存最近检查、最后成功时间、远程可用版本和提醒去重；通知历史随workspace",
			SaveFailure: "原事务按真实验证/回滚结算；检查失败保留远程候选并撤销旧本地候选，本地复核失败保留原事务；去重写入失败不发新提醒",
			Restore:     "直接恢复已观察版本和历史；无下载能力和待执行操作；调度和健康确认归启动生命周期",
		}},
		Rules: []feature.Rule[Host]{{ID: available, Unavailable: func(h Host, q feature.Question) string {
			return h.Updates().Unavailable(h, q.Command)
		}}},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "updates.check", Outcomes: feature.Publishes("update.checked", "update.offer.invalidated").Reads(), Sequence: feature.Standalone, Title: "检查更新", Action: "check-update", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: available, State: feature.StateUpdate, Result: feature.ResultUpdate, Async: true,
			}, prepareCheck),
			feature.NewCommand(feature.Definition{
				ID: "updates.install", Outcomes: installStages(), Sequence: feature.Standalone, Title: "下载并安装", Action: "install-update", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: available, State: feature.StateUpdate, Result: feature.ResultUpdate, Async: true,
			}, prepareInstall),
			feature.NewCommand(feature.Definition{
				ID: "updates.cancel", Outcomes: feature.Publishes("task.cancel.requested"), Sequence: feature.Standalone, Title: "取消更新任务", Action: "cancel-update",
				Parameters: []feature.Parameter{{Name: "taskToken", Title: "更新任务版本", Type: "string"}, token},
				Admission:  feature.AdmitResolved, Availability: available, State: feature.StateUpdate, Result: feature.ResultCancel,
			}, prepareCancel),
			feature.NewCommand(feature.Definition{
				ID: "updates.recovery.reveal", Outcomes: revealStages(), Sequence: feature.Standalone, Title: "打开恢复工具位置", Action: "reveal-recovery", Parameters: []feature.Parameter{token},
				Admission: feature.AdmitResolved, Availability: available, State: feature.StateUpdate, Result: feature.ResultUpdate, Async: true,
			}, prepareReveal),
		},
	}
}
