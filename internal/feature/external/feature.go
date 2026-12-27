package external

import "xggit/internal/feature"

// Feature reports repository freshness. A window schedules observations. A
// saved workspace never instructs the application to repeat a check.
func Feature() feature.Feature[feature.Host] {
	return feature.Feature[feature.Host]{
		Name: "external",
		States: []feature.StateContract{{
			ID: "repository-freshness", Owners: []string{"repository", "current-run"},
			Fields:      []string{"repositories.freshness"},
			Default:     "本次运行尚未检查仓库，窗口进入前台后按仓库能力检查",
			Save:        "不保存检查时间、观测值、窗口代次或后台任务",
			SaveFailure: "检查失败保留上次观测并延后重试，不修改已显示的页面",
			Restore:     "恢复会话后从当前工作树重新观测，切换页面须重新核对前台身份",
		}},
	}
}
