package connections

import (
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

const (
	probeCommand     = "git.probe"
	configureCommand = "git.configure"
	connectCommand   = "repo.ssh.probe"
	guideCommand     = "repo.ssh.help"
	// SettingsCommand verifies the program and saves the current settings together.
	SettingsCommand = "settings.apply"

	// Available admits the commands that verify a program or a server.
	Available  feature.AvailabilityID = "execution-configuration"
	withWindow feature.AvailabilityID = "ssh-help"
)

// unavailable is why a program or a server cannot be verified now, or "".
func unavailable(h Host, id string) string {
	c, settings := h.Connections(), h.Settings()
	if id == connectCommand {
		if c.ssh.Busy {
			return "请等待 SSH 测试结束，或先取消"
		}
	} else if c.git.Busy {
		return "请等待 Git 探测结束，或先取消"
	}
	if id == SettingsCommand {
		form := settings.Form()
		if !form.Open {
			return "请先打开设置"
		}
		if value, err := gitread.NormalizeExecutable(form.Git); err == nil && value == settings.Git() {
			return ""
		}
	}
	if !h.Windowed() {
		return "此命令需要应用窗口"
	}
	return ""
}

func text(name, title string) feature.Parameter {
	return feature.Parameter{Name: name, Title: title, Type: "string"}
}

func required(p feature.Parameter) feature.Parameter {
	p.Required = true
	return p
}

// Feature is everything the connections add to the application.
func Feature() feature.Feature[Host] {
	program := []feature.Parameter{text("executable", "Git 可执行文件")}
	profile, token := text("target", "配置 ID"), text("projectionToken", "管理面板版本")
	connection := []feature.Parameter{profile, text("name", "显示名称"), text("host", "SSH 主机"), text("user", "SSH 用户"), text("port", "SSH 端口"), token}
	return feature.Feature[Host]{
		Name: "connections",
		States: []feature.StateContract{{
			ID: string(feature.StateExecution), Owners: []string{"application-settings", "repository", "current-run"},
			Fields:      []string{"settingsForm", "git", "sshProbe", "catalog"},
			Default:     "preferences.Defaults()原Git/SSH默认；已应用、草稿与运行探测分离",
			Save:        "原settings与catalog默认执行配置分步真实保存；探测/Binding不保存为动作",
			SaveFailure: "已保存settings前缀保留；catalog失败独立报告，旧有效目录不丢，明确重试补齐",
			Restore:     "直接装已应用配置/草稿/目录，独立启动读取；不重放probe/configure或借旧Binding续任务",
		}},
		Rules: []feature.Rule[Host]{
			{ID: withWindow, Unavailable: windowClosed},
			{ID: Available, Windowless: true, Unavailable: func(h Host, q feature.Question) string { return unavailable(h, q.Command) }},
			{ID: feature.AvailableCatalog, Windowless: true, Unavailable: func(h Host, _ feature.Question) string { return h.Catalog().Unavailable() }},
		},
		Parts: []feature.Part{saved},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "repo.ssh.help", Title: "SSH 配置说明", Action: "open-link",
				Admission: feature.AdmitResolved, Availability: withWindow, State: feature.StateExternalOutput, Result: feature.ResultExternal,
			}, prepareGuide),
			feature.NewCommand(feature.Definition{
				ID: "repo.ssh.probe", Title: "测试 SSH 连接", Action: "open-panel", Parameters: []feature.Parameter{required(text("host", "SSH 主机")), text("user", "SSH 用户"), text("port", "SSH 端口"), text("git", "远端 Git"), text("python", "远端 Python"), text("adapter", "SSH 策略")},
				Admission: feature.AdmitForeground, Availability: Available, State: feature.StateExecution, Result: feature.ResultExecution, Async: true, ApplicationControl: true,
			}, prepareConnect),
			feature.NewCommand(feature.Definition{
				ID: "git.probe", Title: "探测本地 Git", Action: "settings", Parameters: program,
				Admission: feature.AdmitForeground, Availability: Available, State: feature.StateExecution, Result: feature.ResultExecution, Async: true, ApplicationControl: true,
			}, prepareProbe),
			feature.NewCommand(feature.Definition{
				ID: "git.configure", Title: "配置本地 Git", Action: "settings", Parameters: program,
				Admission: feature.AdmitForeground, Availability: Available, State: feature.StateExecution, Result: feature.ResultExecution, Async: true, ApplicationControl: true,
			}, prepareConfigure),
			feature.NewCommand(feature.Definition{
				ID: "connection.probe", Title: "测试连接配置", Action: "catalog", Parameters: connection,
				Admission: feature.AdmitForeground, Availability: feature.AvailableCatalog, State: feature.StateCatalog, Result: feature.ResultCatalog, Async: true, ApplicationControl: true,
			}, prepareProbeConnection),
			feature.NewCommand(feature.Definition{
				ID: "connection.configure", Title: "保存连接配置", Action: "catalog", Parameters: connection,
				Admission: feature.AdmitForeground, Availability: feature.AvailableCatalog, State: feature.StateCatalog, Result: feature.ResultCatalog, Async: true, ApplicationControl: true,
			}, prepareConfigureConnection),
			feature.NewCommand(feature.Definition{
				ID: "connection.remove", Title: "删除连接配置", Action: "catalog", Parameters: []feature.Parameter{required(profile), token},
				Admission: feature.AdmitForeground, Availability: feature.AvailableCatalog, State: feature.StateCatalog, Result: feature.ResultCatalog, ApplicationControl: true,
			}, prepareRemoveConnection),
			feature.NewCommand(feature.Definition{
				ID: "execution.configure", Title: "保存执行配置", Action: "catalog", Parameters: []feature.Parameter{profile, text("name", "显示名称"), text("kind", "执行后端"), text("git", "Git 程序"), text("python", "远端 Python"), text("adapter", "SSH 策略"), text("connection", "验证连接"), token},
				Admission: feature.AdmitForeground, Availability: feature.AvailableCatalog, State: feature.StateCatalog, Result: feature.ResultCatalog, Async: true, ApplicationControl: true,
			}, prepareConfigureExecution),
			feature.NewCommand(feature.Definition{
				ID: "execution.remove", Title: "删除执行配置", Action: "catalog", Parameters: []feature.Parameter{required(profile), token},
				Admission: feature.AdmitForeground, Availability: feature.AvailableCatalog, State: feature.StateCatalog, Result: feature.ResultCatalog, ApplicationControl: true,
			}, prepareRemoveExecution),
			feature.NewCommand(feature.Definition{
				ID:                 "settings.apply",
				Title:              "保存设置",
				Action:             "settings",
				Async:              true,
				CheckTypes:         true,
				ApplicationControl: true,
				Admission:          feature.AdmitForeground,
				Availability:       Available,
				State:              feature.StateExecution,
				Result:             feature.ResultExecution,
			}, prepareSettings),
		},
	}
}
