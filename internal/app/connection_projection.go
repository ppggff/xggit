package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionview"
	"xggit/internal/repocatalog"
)

type connectionFrame struct {
	model      connectionview.Snapshot
	origin     string
	run        string
	store      *repocatalog.Store
	session    uint64
	savedSSH   map[string][]cmdexec.FormField
	jobs       map[string]UICommandRequest
	rows       map[string]bool
	references map[string]bool
}

func (a *App) connectionStyle(c *ui.Context) connectionview.Style {
	return connectionview.Style{LinkText: dialogLinkColor(c.Theme()), MenuDecorated: widgetDecorated(c, "action.border", a), InputDecorated: widgetDecorated(c, "input.border", a), PrimaryDecorated: widgetDecorated(c, "primary", a), MenuBorder: paletteWidget(c, "action.border", a), InputBorder: paletteWidget(c, "input.border", a), Primary: paletteWidget(c, "primary.background", a), PrimaryHover: paletteWidget(c, "primary.hover", a), PrimaryPressed: paletteWidget(c, "primary.pressed", a), PrimaryText: paletteWidget(c, "primary.text", a)}
}
func (a *App) catalogReadingValue() connectionview.Reading {
	value := connectionview.Reading{Position: a.catalog.panel.Position, X: a.catalog.panel.ScrollX, Y: a.catalog.panel.ScrollY, Version: a.catalog.readingVersion}
	if scene, reading, ok := a.connectionUI.CatalogReading(); ok && scene == a.catalog.readingScene && reading.Version == value.Version {
		value = reading
	}
	return value
}
func (a *App) connectionProjection(c *ui.Context, origin string) connectionFrame {
	t := func(key string) string { return localize(c.Locale(), key) }
	f := connectionFrame{origin: origin, run: a.commandRun(), store: a.catalog.store, savedSSH: map[string][]cmdexec.FormField{}, jobs: map[string]UICommandRequest{}, rows: map[string]bool{}, references: map[string]bool{}}
	v := connectionview.Values{NoRowHover: a.prefs.noListHover("repositories"), Style: a.connectionStyle(c), Available: a.catalog.store != nil, PanelToken: a.catalogPanelToken()}
	var fields []connectionview.Field
	var rows []connectionview.Row
	var buttons []connectionview.Button
	var menus []connectionview.Menu
	text := func(name, label, value, key, placeholder string) {
		fields = append(fields, connectionview.Field{Name: name, Label: t(label), Caption: t(label), Value: value, InputKey: key, Lifetime: a.textLifetime(key), Placeholder: t(placeholder), Kind: connectionview.TextField})
	}
	choose := func(name, label, value, caption string, choices []connectionview.Choice) {
		fields = append(fields, connectionview.Field{Name: name, Label: t(label), Value: value, Caption: caption, Kind: connectionview.MenuField, Fill: true, Choices: choices})
	}
	button := func(kind connectionview.ActionKind, label, value string, primary, disabled bool, group uint8) {
		buttons = append(buttons, connectionview.Button{Kind: kind, Value: value, Label: t(label), Key: fmt.Sprintf("%d:%s", kind, value), Primary: primary, Disabled: disabled, Group: group})
	}
	job := func(name string, j *cmdexec.Slot) connectionview.Job {
		value := connectionview.Job{Busy: j.Busy, Error: jobErrorFor(c, j), ErrorDetail: j.Err}
		for _, task := range a.activityJobs() {
			if task.Name == name {
				value.Identity = task.Identity
				value.Cancel = task.Cancel != nil
				if task.Cancel != nil {
					request := *task.Cancel
					request.Arguments = slices.Clone(request.Arguments)
					f.jobs[value.Identity] = request
				}
				break
			}
		}
		return value
	}
	adapter := func(value string) {
		label := "Python helper"
		if value == "ssh-native" {
			label = "SSH + SFTP"
		}
		choose("adapter", "SSH 策略", value, label, []connectionview.Choice{{Value: "ssh-native", Label: "SSH + SFTP"}, {Value: "ssh-helper", Label: "Python helper"}})
		fields[len(fields)-1].Accessible = t("SSH 策略")
	}
	savedMenu := func(after string, last bool) {
		menu := connectionview.Menu{Kind: connectionview.ChooseSavedSSH, Key: "saved-ssh", Label: t("已有连接"), AfterField: after, AfterFields: last}
		for _, cfg := range a.sshConnections() {
			port := ""
			if cfg.Port > 0 {
				port = strconv.Itoa(cfg.Port)
			}
			id := cfg.ID()
			menu.Choices = append(menu.Choices, connectionview.Choice{Value: id, Label: id})
			f.savedSSH[id] = []cmdexec.FormField{{Name: "host", Value: cfg.Host}, {Name: "user", Value: cfg.User}, {Name: "port", Value: port}, {Name: "git", Value: cfg.Git}, {Name: "python", Value: cfg.Python}, {Name: "adapter", Value: cfg.EffectiveAdapter()}}
		}
		if len(menu.Choices) > 0 {
			menus = append(menus, menu)
		}
	}
	storeIdentity := cmdkernel.Key(fmt.Sprintf("%s:%p", f.run, f.store))
	catalog := repocatalog.New()
	if a.catalog.store != nil {
		catalog = a.catalog.store.Snapshot()
	}
	chooseConnectionField := func(value, label string) {
		name := t("自定义连接")
		if p, ok := catalog.Connections[value]; ok {
			name = p.Name
			if name == "" {
				name = p.Host
			}
		}
		choices := []connectionview.Choice{{Value: "", Label: t("自定义连接")}}
		for _, id := range sortedProfileIDs(catalog.Connections) {
			p := catalog.Connections[id]
			choices = append(choices, connectionview.Choice{Value: id, Label: p.Name + " · " + p.Endpoint()})
		}
		choose("connection", label, value, name, choices)
	}
	v.RowsToken = fmt.Sprintf("%s:%d", storeIdentity, catalog.Revision)
	switch origin {
	case "welcome":
		v.Scene = f.run + ":welcome"
		v.DraftToken = a.draftFormState("repository", "").Token
		text("path", "本地 Git 仓库路径", a.pathInput, "path", "本地 Git 仓库路径")
		if a.catalog.store != nil {
			for _, entry := range a.catalogHomeEntries() {
				rows = append(rows, connectionview.Row{ID: entry.ID, Name: catalogName(entry), Detail: catalogSourceLocation(catalog, entry.Sources[entry.DefaultSourceID])})
				f.rows[entry.ID] = true
			}
		} else {
			for _, path := range a.prefs.RecentRepos {
				rows = append(rows, connectionview.Row{ID: path, Name: path})
				f.rows[path] = true
			}
		}
	case "ssh":
		f.session = a.sshDialogSession
		v.Scene = fmt.Sprintf("%s:ssh:%d", f.run, f.session)
		v.Open = a.ssh.Open
		v.PanelToken = ""
		v.DraftToken = a.draftFormState("ssh", "").Token
		d := a.ssh
		text("host", "SSH 主机", d.Host, "ssh/host", "host-alias")
		text("path", "远程绝对路径", d.Path, "ssh/path", "/absolute/repository")
		fields[len(fields)-1].Caption = t("远程仓库路径")
		text("user", "用户", d.User, "ssh/user", "使用 SSH 配置")
		fields[len(fields)-1].Caption = t("SSH 用户")
		text("port", "端口", d.Port, "ssh/port", "使用 SSH 配置")
		fields[len(fields)-1].Caption = t("SSH 端口")
		text("git", "远端 Git", d.Git, "ssh/git", "")
		adapter(d.Adapter)
		if d.Adapter == "" || d.Adapter == "ssh-helper" {
			text("python", "远端 Python", d.Python, "ssh/python", "")
		}
		savedMenu("", true)
		args := a.sshDraftArgs()
		_, _, err := sshArguments(args)

		v.OpenDisabled = err != nil || d.Path == "" || a.openJob.Busy
		if err != nil && (d.Host != "" || d.Port != "" || d.Path != "") {
			v.Validation = t(err.Error())
		}
		args.Path = ""
		candidate, _, probeErr := sshArguments(args)
		v.ProbeDisabled = probeErr != nil || a.sshProbe.Busy || a.openJob.Busy
		if err != nil && err.Error() == "SSH 端口无效" {
			v.Validation = ""
			for i := range fields {
				if fields[i].Name == "port" {
					fields[i].Invalid = true
					fields[i].Error = t("请输入 1–65535")
					fields[i].Tooltip = t("SSH 端口无效，请输入 1–65535")
				}
			}
		}
		v.ProbeJob = job("ssh-probe", &a.sshProbe)
		v.OpenJob = job("open-repository", &a.openJob)
		if candidate != a.sshProbeFor && !a.sshProbe.Busy {
			v.ProbeJob.Error = ""
			v.ProbeJob.ErrorDetail = ""
		}
		if a.sshProbeInfo != nil && candidate == a.sshProbeFor {
			v.ProbeVersion = a.sshProbeInfo.GitVersion
		}
	case "catalog":
		f.session = a.catalog.inputSession
		v.Scene = fmt.Sprintf("%s:catalog:%d", f.run+":"+storeIdentity, f.session)
		v.Open = a.catalog.panel.Open
		v.Reading = a.catalogReadingValue()
		p := a.catalog.panel
		v.Section, v.Query, v.Mode, v.Order = p.Section, p.Query, p.Mode, catalog.Sort
		v.QueryLifetime = a.textLifetime("catalog/query")
		v.RowsToken = fmt.Sprintf("%s:%d:%s", storeIdentity, catalog.Revision, p.Section)
		v.Busy = a.catalog.job.Busy
		v.EditorDisabled = v.Busy || a.catalog.store == nil || a.catalog.err != ""
		v.Error, v.InteractionError = a.catalog.err, a.catalogInteractionError()
		v.Job = job("catalog-management", &a.catalog.job)
		if p.Section == "connections" || p.Section == "executions" {
			kind, target := a.activeProfileDraft()
			d := a.profileDraftValue(kind, target)
			v.ProfileKind, v.Target = kind, target
			v.EditorTitle = t("新增执行配置")
			if kind == "connection" {
				v.EditorTitle = t("新增连接配置")
			}
			if target != "new" {
				name := catalog.Executions[target].Name
				if kind == "connection" {
					name = catalog.Connections[target].Name
				}
				if name == "" {
					name = target
				}
				v.EditorTitle = t("编辑配置") + " · " + name
				v.Dirty = d != a.initialProfileDraft(kind, target)
			}
			v.DraftToken = a.draftFormState("profile", profileKey(kind, target)).Token
			v.Selected = target
			ids := sortedProfileIDs(catalog.Executions)
			if kind == "connection" {
				ids = sortedProfileIDs(catalog.Connections)
			}
			for _, id := range ids {
				ep := catalog.Executions[id]
				name, detail := ep.Name, executionSummary(ep, t)
				search := name + " " + detail + " " + string(ep.Backend) + " " + ep.Adapter + " " + ep.Git + " " + ep.Python
				if kind == "connection" {
					cp := catalog.Connections[id]
					name, detail, search = cp.Name, cp.Endpoint(), cp.Name+" "+cp.Endpoint()+" "+cp.Host+" "+cp.User
				}
				if !strings.Contains(strings.ToLower(search+" "+id), strings.ToLower(p.Query)) {
					continue
				}
				if name == "" {
					name = id
				}
				rows = append(rows, connectionview.Row{ID: id, Name: name, Detail: detail})
				f.rows[id] = true
			}
			v.Outside = target != "new" && !f.rows[target]
			prefix := "profile/" + profileKey(kind, target) + "/"
			text("name", "显示名称", d.Name, prefix+"name", "")
			if kind == "connection" {
				text("host", "SSH 主机", d.Host, prefix+"host", "")
				text("user", "SSH 用户", d.User, prefix+"user", "")
				text("port", "SSH 端口", d.Port, prefix+"port", "")
			} else {
				label := t("本地 Git")
				if d.Backend == "ssh-git" {
					label = t("SSH")
				}
				choose("mode", "执行后端", d.Backend, label, []connectionview.Choice{{Value: "local-git", Label: t("本地 Git")}, {Value: "ssh-git", Label: t("SSH")}})
				text("git", "Git 程序", d.Git, prefix+"git", "")
				if d.Backend == "ssh-git" {
					adapter(d.Adapter)
					if d.Adapter == "" || d.Adapter == "ssh-helper" {
						text("python", "远端 Python", d.Python, prefix+"python", "")
					}
					chooseConnectionField(d.Connection, "验证连接")
				}
			}
			refs := catalog.ExecutionRefs(target)
			if kind == "connection" {
				refs = catalog.ConnectionRefs(target)
			}
			if len(refs) > 0 {
				menu := connectionview.Menu{Kind: connectionview.FollowReference, Key: "references", Label: fmt.Sprintf(t("引用来源：%d"), len(refs)), AfterFields: true}
				for _, ref := range refs {
					entry := catalog.Entries[ref.EntryID]
					menu.Choices = append(menu.Choices, connectionview.Choice{Value: ref.SourceID, Label: catalogName(entry) + " · " + catalogSourceDisplay(catalog, entry.Sources[ref.SourceID])})
					f.references[ref.SourceID] = true
				}
				menus = append(menus, menu)
			}
			if target != "new" {
				readonly := kind == "connection" && catalog.ReservedConnection(target) || kind == "execution" && catalog.ReservedExecution(target)
				button(connectionview.RemoveProfile, "删除配置", "", false, len(refs) > 0 || readonly || v.Outside, 0)
				b := &buttons[len(buttons)-1]
				b.Confirm = t("确认删除此配置")
				b.Description = v.EditorTitle + " · " + executionSummary(catalog.Executions[target], t)
				if kind == "connection" {
					b.Description = v.EditorTitle + " · " + catalog.Connections[target].Endpoint()
				}
				if readonly {
					b.Reason = t("内置配置不能删除")
				} else if len(refs) > 0 {
					b.Reason = fmt.Sprintf(t("仍有 %d 个来源引用此配置"), len(refs))
				} else if v.Outside {
					b.Reason = t("请先显示此项")
				}
				if v.Dirty {
					b.Description += " · " + t("包含未保存的修改")
				}
			}
			if kind == "connection" {
				button(connectionview.ProbeProfile, "测试连接", "", false, false, 0)
			}
			button(connectionview.ConfigureProfile, "保存", "", true, false, 0)
			if check := a.catalog.check; check != nil && check.Kind == kind && check.Target == target && p.ProfileSelected == profileKey(kind, target) {
				v.CheckVersion = check.Version
			}
		} else {
			key, d := a.catalogDraftValue(p.Selected)
			v.Target = key
			v.DraftToken = a.draftFormState("catalog", key).Token
			selected := p.Selected
			if ref, ok := catalog.Resolve(p.Selected); ok {
				selected = ref.EntryID
			}
			v.Selected = selected
			opened := map[string]int{}
			activeSources := map[string]bool{}
			for _, session := range a.sessions.All() {
				if ref, ok := a.catalogRefForSession(session); ok {
					opened[ref.EntryID]++
					activeSources[ref.SourceID] = true
				}
			}
			for _, entry := range a.catalogEntries() {
				rows = append(rows, connectionview.Row{ID: entry.ID, Name: catalogName(entry), Detail: catalogSourceDisplay(catalog, entry.Sources[entry.DefaultSourceID]), Group: entry.Group, Favorite: entry.Favorite, Archived: entry.Archived, Active: opened[entry.ID] > 0})
				f.rows[entry.ID] = true
			}
			adding := key == "new"
			v.EditorTitle = t("新增仓库")
			var entry repocatalog.Entry
			if !adding {
				var saved repocatalog.Source
				_, entry, saved, _ = catalog.Lookup(key)
				v.Outside = !f.rows[selected]
				initial := a.initialCatalogDraft(key)
				v.Dirty = !sameCatalogDraft(d, initial)
				v.SavedSource = catalogSourceDisplay(catalog, saved)
				if d.Path != "" && d.Path != initial.Path {
					v.DraftPath = d.Path
				}
				// A name search alone should not discard the existing scope.
				switch p.Mode {
				case "all":
				case "archived":
					v.RevealAll = !entry.Archived
				case "favorites":
					v.RevealAll = entry.Archived || !entry.Favorite
				default:
					v.RevealAll = entry.Archived
				}
				if entry.Archived {
					v.EditorStatus = t("已归档")
				} else if opened[entry.ID] > 0 {
					v.EditorStatus = t("已打开")
				}
				v.EditorTitle = t("编辑仓库") + " · " + catalogName(entry)
			}
			if !adding && len(entry.Sources) > 1 {
				menu := connectionview.Menu{Kind: connectionview.SelectSource, Key: "sources", Label: t("访问来源")}
				for _, id := range sortedProfileIDs(entry.Sources) {
					menu.Choices = append(menu.Choices, connectionview.Choice{Value: id, Label: catalogSourceDisplay(catalog, entry.Sources[id])})
					f.references[id] = true
				}
				menus = append(menus, menu)
			}
			label := t("本地 Git")
			if d.Kind == "ssh-git" {
				label = t("SSH")
			}
			choose("kind", "来源", d.Kind, label, []connectionview.Choice{{Value: "local-git", Label: t("本地 Git")}, {Value: "ssh-git", Label: t("SSH")}})
			fields[len(fields)-1].Accessible = t("仓库来源")
			text("path", "仓库路径", d.Path, "catalog/"+key+"/path", "已有仓库的路径")
			fields[len(fields)-1].Browse = true
			if d.Kind == "ssh-git" {
				chooseConnectionField(d.Connection, "连接配置")
				if d.Connection == "" {
					savedMenu("connection", false)
					text("host", "SSH 主机", d.Host, "catalog/"+key+"/host", "host-alias")
					text("user", "SSH 用户", d.User, "catalog/"+key+"/user", "使用 SSH 配置")
					text("port", "SSH 端口", d.Port, "catalog/"+key+"/port", "使用 SSH 配置")
				}
			}
			text("name", "显示名称", d.Name, "catalog/"+key+"/name", "使用仓库名称")
			text("group", "分组", d.Group, "catalog/"+key+"/group", "未分组")
			fields = append(fields, connectionview.Field{Name: "favorite", Value: strconv.FormatBool(d.Favorite), Caption: t("收藏"), Kind: connectionview.ToggleField, Standalone: true})
			executionName := t("自定义程序")
			if e, ok := catalog.Executions[d.Execution]; ok {
				executionName = e.Name
			}
			choices := []connectionview.Choice{{Value: "", Label: t("自定义程序")}}
			for _, id := range sortedProfileIDs(catalog.Executions) {
				e := catalog.Executions[id]
				if string(e.Backend) == d.Kind {
					choices = append(choices, connectionview.Choice{Value: id, Label: e.Name + " · " + e.Git})
				}
			}
			choose("execution", "执行配置", d.Execution, executionName, choices)
			if d.Execution == "" {
				placeholder := "留空使用应用默认，git 使用 PATH"
				if d.Kind == "ssh-git" {
					placeholder = "git 或远端绝对路径"
				}
				text("git", "Git 程序", d.Git, "catalog/"+key+"/git", placeholder)
				if d.Kind == "ssh-git" {
					adapter(d.Adapter)
					if d.Adapter == "" || d.Adapter == "ssh-helper" {
						text("python", "远端 Python", d.Python, "catalog/"+key+"/python", "python3")
					}
				}
			}
			if adding {
				button(connectionview.SaveAndOpenRepository, "添加并打开", "", false, false, 0)
				button(connectionview.SaveRepository, "添加", "", true, false, 0)
			} else {
				if !entry.Archived {
					label := "打开"
					if v.Dirty {
						label = "打开已保存版本"
					}
					button(connectionview.ActivateRepository, label, "", false, v.Outside, 0)
				}
				if entry.Archived {
					button(connectionview.RestoreRepository, "恢复条目", "", true, v.Outside, 0)
				}
				button(connectionview.SaveRepository, "保存", "", !entry.Archived, false, 0)
			}
			if !adding {
				if ref, ok := catalog.Resolve(key); ok && ref.SourceID != entry.DefaultSourceID {
					button(connectionview.UseSource, "使用此来源", ref.SourceID, false, false, 1)
					f.references[ref.SourceID] = true
				}
				if catalog.Sort == "custom" && !v.Outside {
					canUp, canDown, passed := false, false, false
					for _, row := range rows {
						if row.ID == entry.ID {
							passed = true
							continue
						}
						if row.Group != entry.Group {
							continue
						}
						if passed {
							canDown = true
						} else {
							canUp = true
						}
					}
					button(connectionview.MoveRepository, "↑", "up", false, !canUp, 2)
					buttons[len(buttons)-1].Accessible = t("上移仓库")
					button(connectionview.MoveRepository, "↓", "down", false, !canDown, 2)
					buttons[len(buttons)-1].Accessible = t("下移仓库")
					v.MoveHint = t("组内排序")
					if !canUp && !canDown {
						v.MoveHint = t("组内没有其他可见条目")
					}
				}
				if activeSources[key] {
					button(connectionview.CloseRepository, "关闭仓库", "", false, v.Outside, 3)
				}
				if !entry.Archived {
					button(connectionview.ArchiveRepository, "归档条目", "", false, v.Outside, 3)
					b := &buttons[len(buttons)-1]
					b.Description = catalogName(entry) + " · " + v.SavedSource
					b.Confirm = t("确认归档此仓库")
					if count := opened[entry.ID]; count > 0 {
						b.Confirm = fmt.Sprintf(t("归档并关闭 %d 个已打开的来源"), count)
					}
					if v.Outside {
						b.Reason = t("请先显示此项")
					}
				}
			}
		}
	}
	icons := []connectionview.Icon{}
	for _, name := range []string{"plus", "close"} {
		color := paletteIcon(c, name, a)
		if widgetDecorated(c, "icon", a) {
			color = paletteWidget(c, "icon", a)
		}
		icons = append(icons, connectionview.Icon{Name: name, Image: appIcons[name], Color: color})
	}
	labels := map[string]string{}
	for _, key := range []string{
		"已打开", "未保存", "已保存来源", "编辑中", "搜索名称、用户、主机或端口", "搜索名称、后端或程序路径", "没有匹配的配置", "筛选外", "显示此项", "搜索名称或主机", "搜索配置名称", "我的仓库", "未归档", "输入主机后可测试连接", "填写远程绝对路径后可打开仓库", "浏览代码的来路", "本地 Git 仓库路径", "打开 SSH 仓库", "取消", "读取中…", "测试连接", "打开",
		"xggit 使用系统 SSH 配置。请先配置公钥登录，再测试连接。", "SSH 配置说明",
		"浏览…",
		"仓库管理", "登记仓库", "新增配置", "关闭管理窗口", "仓库", "连接配置", "执行配置", "连接", "执行环境", "搜索仓库", "搜索名称、分组或位置",
		"清除仓库搜索", "收藏", "已归档", "全部", "条目范围", "最近打开", "名称", "自定义顺序", "仓库排序", "仓库管理操作失败：", "仓库目录列表", "共享配置列表", "没有匹配的仓库", "关闭",
	} {
		labels[key] = t(key)
	}
	f.model = connectionview.New(v, fields, rows, buttons, menus, labels, icons)
	return f
}

// Identify saved tools without using any unsubmitted form fields.
func executionSummary(p repocatalog.ExecutionProfile, t func(string) string) string {
	backend := t("本地 Git")
	if p.Backend == repocatalog.SSHGit {
		backend = "SSH + SFTP"
		if p.Adapter == "ssh-helper" {
			backend = "Python helper"
		}
	}
	if p.Git != "" {
		backend += " · " + p.Git
	}
	if p.Python != "" && p.Adapter == "ssh-helper" {
		backend += " · " + p.Python
	}
	return backend
}
