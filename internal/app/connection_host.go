package app

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
)

func (a *App) consumeConnectionReport(f connectionFrame, report connectionui.Report) error {
	v := f.model.Values()
	if a.closing || a.commandRun() != f.run {
		return fmt.Errorf("应用现场已变化")
	}
	switch f.origin {
	case "welcome":
		if a.current() != nil || a.catalog.store != f.store {
			return fmt.Errorf("打开仓库现场已变化")
		}
	case "ssh":
		if !a.ssh.Open || a.sshDialogSession != f.session {
			return fmt.Errorf("SSH 窗口已变化")
		}
	case "catalog":
		if !a.catalog.panel.Open || a.catalog.inputSession != f.session || a.catalog.store != f.store || a.catalog.readingVersion != v.Reading.Version {
			return fmt.Errorf("仓库管理窗口已变化")
		}
	default:
		return fmt.Errorf("未知连接界面")
	}
	keys := map[string]bool{}
	names := map[string]bool{}
	for _, field := range f.model.Fields() {
		if field.InputKey != "" {
			keys[field.InputKey] = true
		}
		names[field.Name] = true
	}
	if f.origin == "catalog" {
		keys["catalog/query"] = true
	}
	for _, input := range report.Inputs {
		if !keys[input.Key] {
			return fmt.Errorf("未知连接输入组件")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if report.HasReading {
		r := report.Reading
		if f.origin != "catalog" || r.Version != v.Reading.Version || r.X < 0 || r.Y < 0 || r.Position.Row < 0 || r.Position.Offset < 0 || math.IsNaN(float64(r.X)) || math.IsNaN(float64(r.Y)) || math.IsInf(float64(r.X), 0) || math.IsInf(float64(r.Y), 0) || math.IsNaN(r.Position.Offset) || math.IsInf(r.Position.Offset, 0) {
			return fmt.Errorf("无效仓库管理阅读状态")
		}
		a.catalog.panel.Position = r.Position
		a.catalog.panel.ScrollX, a.catalog.panel.ScrollY = r.X, r.Y
	}
	expectedPanel, expectedDraft := v.PanelToken, v.DraftToken
	selectedPrefix := ""
	for _, action := range report.Actions {
		if action.Scene != v.Scene || action.PanelToken != v.PanelToken || action.DraftToken != v.DraftToken {
			return fmt.Errorf("连接表单已变化")
		}
		source := action.Source
		if source != "button" && source != "menu" && source != "internal" {
			return fmt.Errorf("未知连接事件来源")
		}
		currentDraft := ""
		switch f.origin {
		case "welcome":
			currentDraft = a.draftFormState("repository", "").Token
		case "ssh":
			currentDraft = a.draftFormState("ssh", "").Token
		case "catalog":
			if a.catalogPanelToken() != expectedPanel {
				return fmt.Errorf("仓库管理已变化，请重新查询")
			}
			if v.ProfileKind != "" {
				currentDraft = a.draftFormState("profile", profileKey(v.ProfileKind, v.Target)).Token
			} else {
				currentDraft = a.draftFormState("catalog", v.Target).Token
			}
		}
		if currentDraft != expectedDraft {
			return fmt.Errorf("连接草稿已变化，请重新查询")
		}
		if selectedPrefix != "" && (action.Kind != connectionview.ActivateRow || action.Value != selectedPrefix) {
			return fmt.Errorf("选择后旧编辑器事件已失效")
		}
		id := ""
		args := map[string]any{}
		continued := false
		switch action.Kind {
		case connectionview.EditField, connectionview.ChooseSavedSSH:
			fields := []cmdexec.FormField{}
			if action.Kind == connectionview.EditField {
				if !names[action.Name] {
					return fmt.Errorf("未知连接字段")
				}
				fields = []cmdexec.FormField{{Name: action.Name, Value: action.Value}}
			} else {
				var ok bool
				fields, ok = f.savedSSH[action.Value]
				if !ok {
					return fmt.Errorf("原连接候选已失效")
				}
			}
			switch f.origin {
			case "welcome", "ssh":
				id = "repo.draft"
				target := "local"
				if f.origin == "ssh" {
					target = "ssh"
				}
				args = map[string]any{"target": target, "fields": fields, "projectionToken": expectedDraft}
			case "catalog":
				id = "catalog.draft"
				args = map[string]any{"repository": v.Target, "projectionToken": expectedDraft}
				if v.ProfileKind != "" {
					id = "catalog.profile.draft"
					args = map[string]any{"kind": v.ProfileKind, "target": v.Target, "projectionToken": expectedDraft}
				}
				for _, field := range fields {
					if field.Name == "favorite" {
						value, err := strconv.ParseBool(field.Value)
						if err != nil {
							return err
						}
						args[field.Name] = value
					} else {
						args[field.Name] = field.Value
					}
				}
			}
			continued = true
		case connectionview.CloseSSH:
			if f.origin != "ssh" {
				return fmt.Errorf("SSH 入口无效")
			}
			id = "panel.close"
			args["panel"] = "ssh"
		case connectionview.OpenSSHHelp:
			if f.origin != "ssh" || source != "button" {
				return fmt.Errorf("SSH 入口无效")
			}
			id = "repo.ssh.help"
		case connectionview.ProbeSSH, connectionview.OpenSSH:
			if f.origin != "ssh" {
				return fmt.Errorf("SSH 入口无效")
			}
			candidate := a.sshDraftArgs()
			if action.Kind == connectionview.ProbeSSH {
				candidate.Path = ""
				id = "repo.ssh.probe"
			} else {
				id = "repo.ssh.open"
			}
			args = map[string]any{"host": candidate.Host, "path": candidate.Path, "user": candidate.User, "port": candidate.Port, "git": candidate.Git, "python": candidate.Python, "adapter": candidate.Adapter}
			if action.Kind == connectionview.ProbeSSH {
				delete(args, "path")
			}
		case connectionview.CancelJob:
			request, ok := f.jobs[action.Value]
			if !ok {
				return fmt.Errorf("原任务已失效")
			}
			current := false
			for _, task := range a.activityJobs() {
				if task.Identity == action.Value && task.Cancel != nil {
					current = true
					break
				}
			}
			if !current {
				return fmt.Errorf("任务已变化")
			}
			a.cancelTaskFromUI(&request)
			return nil
		case connectionview.OpenLocal:
			if f.origin != "welcome" {
				return fmt.Errorf("本地打开入口无效")
			}
			id = "repo.open"
			args["path"] = a.pathInput
		case connectionview.OpenCatalog:
			if f.origin != "welcome" {
				return fmt.Errorf("目录入口无效")
			}
			id = "catalog.open"
		case connectionview.OpenRecentLocal:
			if f.origin != "welcome" || v.Available || !f.rows[action.Value] {
				return fmt.Errorf("最近仓库已变化")
			}
			id = "repo.open"
			args["path"] = action.Value
		case connectionview.ActivateRow:
			if !f.rows[action.Value] || f.origin == "ssh" || v.ProfileKind != "" {
				return fmt.Errorf("仓库候选已变化")
			}
			id = "catalog.activate"
			args = map[string]any{"repository": action.Value, "projectionToken": expectedPanel}
		default:
			if f.origin != "catalog" {
				return fmt.Errorf("仓库管理入口无效")
			}
			args["projectionToken"] = expectedPanel
			switch action.Kind {
			case connectionview.BrowseCatalogPath:
				if v.ProfileKind != "" || v.Target == "" {
					return fmt.Errorf("仓库草稿目标无效")
				}
				id = "repo.browse"
				args["mode"], args["repository"] = "catalog", v.Target
			case connectionview.CloseCatalog:
				id = "catalog.open"
				args["visible"] = false
			case connectionview.RevealSelection:
				if !v.Outside {
					return fmt.Errorf("当前条目已显示")
				}
				id = "catalog.filter"
				args["query"] = ""
				if v.RevealAll {
					args["mode"] = "all"
				}
			case connectionview.ChangeSection:
				id = "catalog.section"
				args["mode"] = action.Value
			case connectionview.FilterQuery:
				id = "catalog.filter"
				args["query"] = action.Value
			case connectionview.FilterMode:
				id = "catalog.filter"
				args["mode"] = action.Value
			case connectionview.FilterOrder:
				id = "catalog.filter"
				args["sort"] = action.Value
			case connectionview.NewEntry, connectionview.SelectRow:
				target := action.Value
				if action.Kind == connectionview.NewEntry {
					target = "new"
				} else if !f.rows[target] {
					return fmt.Errorf("列表候选已变化")
				}
				if v.ProfileKind != "" {
					id = "catalog.profile.select"
					args["kind"], args["target"] = v.ProfileKind, target
				} else {
					id = "catalog.select"
					args["repository"] = target
				}
				if action.Kind == connectionview.SelectRow {
					continued = true
					selectedPrefix = target
				}
			case connectionview.FollowReference, connectionview.SelectSource:
				if !f.references[action.Value] {
					return fmt.Errorf("来源候选已变化")
				}
				id = "catalog.select"
				args["repository"] = action.Value
				if action.Kind == connectionview.FollowReference {
					args["mode"] = "repositories"
				}
			case connectionview.UseSource:
				if !f.references[action.Value] {
					return fmt.Errorf("来源候选已变化")
				}
				id = "repo.source.select"
				ref, ok := a.catalog.store.Snapshot().Resolve(v.Target)
				if !ok {
					return fmt.Errorf("仓库来源不存在")
				}
				args["repository"], args["target"] = ref.EntryID, action.Value
			case connectionview.SaveRepository, connectionview.SaveAndOpenRepository:
				if v.ProfileKind != "" {
					return fmt.Errorf("仓库草稿目标无效")
				}
				key, d := a.catalogDraftValue(v.Target)
				if key == "new" {
					id = "catalog.add"
					args = catalogDraftArguments(&d)
					args["open"] = action.Kind == connectionview.SaveAndOpenRepository
					args["projectionToken"] = expectedPanel
				} else if catalogTargetKey(d) != d.Baseline {
					id = "repo.source.configure"
					args = catalogDraftArguments(&d)
					args["repository"], args["projectionToken"] = key, expectedPanel
				} else {
					id = "catalog.edit"
					args["repository"], args["name"], args["group"], args["favorite"] = key, d.Name, d.Group, d.Favorite
				}
			case connectionview.ActivateRepository:
				id = "catalog.activate"
				args["repository"] = v.Target
			case connectionview.MoveRepository:
				id = "catalog.edit"
				args["repository"], args["direction"] = v.Target, action.Value
			case connectionview.CloseRepository:
				id = "catalog.close"
				args["repository"] = v.Target
			case connectionview.ArchiveRepository:
				if v.Outside || source != "menu" || expectedPanel != v.PanelToken || expectedDraft != v.DraftToken {
					return fmt.Errorf("请重新确认归档目标")
				}
				id = "catalog.remove"
				args["repository"] = v.Target
			case connectionview.RestoreRepository:
				id = "catalog.restore"
				args["repository"] = v.Target
			case connectionview.ConfigureProfile, connectionview.ProbeProfile, connectionview.RemoveProfile:
				kind, target := v.ProfileKind, v.Target
				if kind != "connection" && kind != "execution" {
					return fmt.Errorf("共享配置目标无效")
				}
				if action.Kind == connectionview.RemoveProfile {
					if v.Outside || source != "menu" || expectedPanel != v.PanelToken || expectedDraft != v.DraftToken {
						return fmt.Errorf("请重新确认删除目标")
					}
					id = kind + ".remove"
					args["target"] = target
				} else {
					d := a.profileDraftValue(kind, target)
					id = kind + ".configure"
					if action.Kind == connectionview.ProbeProfile {
						if kind != "connection" {
							return fmt.Errorf("连接探测目标无效")
						}
						id = "connection.probe"
					}
					args["name"] = d.Name
					if target != "new" {
						args["target"] = target
					}
					if kind == "connection" {
						args["host"], args["user"], args["port"] = d.Host, d.User, d.Port
					} else {
						adapter := d.Adapter
						if d.Backend == "local-git" {
							adapter = "local"
						}
						args["kind"], args["git"], args["python"], args["connection"], args["adapter"] = d.Backend, d.Git, d.Python, d.Connection, adapter
					}
				}
			default:
				return fmt.Errorf("未知连接语义事件")
			}
		}
		data, err := json.Marshal(args)
		if err != nil {
			return err
		}
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: source})
		if f.origin == "catalog" || id == "catalog.open" || id == "catalog.activate" {
			a.catalog.panel.interactionError = ""
			a.catalog.panel.interactionRequest = ""
			if result.Status == "accepted" {
				a.catalog.panel.interactionRequest = result.RequestID
			}
			if result.Error != nil && result.Status != "canceled" {
				a.catalog.panel.interactionError = result.Error.Message
			}
		}
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !continued || result.Status != "completed" {
			return nil
		}
		expectedPanel = a.catalogPanelToken()
		switch f.origin {
		case "welcome":
			expectedDraft = a.draftFormState("repository", "").Token
		case "ssh":
			expectedDraft = a.draftFormState("ssh", "").Token
		case "catalog":
			if v.ProfileKind != "" {
				expectedDraft = a.draftFormState("profile", profileKey(v.ProfileKind, v.Target)).Token
			} else {
				expectedDraft = a.draftFormState("catalog", v.Target).Token
			}
		}
	}
	return nil
}
func (a *App) sshOpenView(c *ui.Context) {
	if !a.ssh.Open {
		return
	}
	if a.connectionUI == nil {
		a.connectionUI = connectionui.New()
	}
	frame := a.connectionProjection(c, "ssh")
	report := a.connectionUI.SSH(c, frame.model)
	if err := a.consumeConnectionReport(frame, report); err != nil {
		a.error = err.Error()
	}
}
func (a *App) catalogView(c *ui.Context) {
	if !a.catalog.panel.Open {
		return
	}
	if a.connectionUI == nil {
		a.connectionUI = connectionui.New()
	}
	frame := a.connectionProjection(c, "catalog")
	report := a.connectionUI.Catalog(c, frame.model)
	a.catalog.readingScene = frame.model.Values().Scene
	if err := a.consumeConnectionReport(frame, report); err != nil {
		a.error = err.Error()
	}
}
func (a *App) welcome(c *ui.Context) {
	if a.connectionUI == nil {
		a.connectionUI = connectionui.New()
	}
	frame := a.connectionProjection(c, "welcome")
	report := a.connectionUI.Welcome(c, frame.model)
	if err := a.consumeConnectionReport(frame, report); err != nil {
		a.error = err.Error()
	}
}
