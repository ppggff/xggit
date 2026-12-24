package app

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature/connections"
	"xggit/internal/repocatalog"
)

// catalogWindow is what the controls of the management window stand for.
type catalogWindow struct {
	values  connectionview.Values
	fields  []connectionview.Field
	rows    []connectionview.Row
	sources map[string]bool
	servers map[string][]connectionform.Value
}

func (a *App) catalogSnapshot() repocatalog.Catalog {
	if a.catalog.store == nil {
		return repocatalog.New()
	}
	return a.catalog.store.Snapshot()
}

func (a *App) catalogStoreIdentity() string {
	return cmdkernel.Key(fmt.Sprintf("%s:%p", a.commandRun(), a.catalog.store))
}

// catalogRowsToken changes with the entries that a window lists.
func (a *App) catalogRowsToken() string {
	return fmt.Sprintf("%s:%d", a.catalogStoreIdentity(), a.catalogSnapshot().Revision)
}

func (a *App) catalogReadingValue() connectionview.Reading {
	value := connectionview.Reading{Position: a.catalog.panel.Position, X: a.catalog.panel.ScrollX, Y: a.catalog.panel.ScrollY, Version: a.catalog.readingVersion}
	if scene, reading, ok := a.connectionUI.CatalogReading(); ok && scene == a.catalog.readingScene && reading.Version == value.Version {
		value = reading
	}
	return value
}

// welcomeFrame draws the page that is there while no repository is open.
func (a *App) welcomeFrame(c *ui.Context) connectionFrame {
	f := connectionFrame{run: a.commandRun(), jobs: map[string]UICommandRequest{}}
	b, v := a.connectionForm(c)
	token := func() string { return a.draftFormState("repository", "").Token }
	v.Scene, v.DraftToken, v.RowsToken = f.run+":welcome", token(), a.catalogRowsToken()
	b.Text("path", "本地 Git 仓库路径", a.pathInput, "path", "本地 Git 仓库路径")
	var rows []connectionview.Row
	if a.catalog.store != nil {
		catalog := a.catalog.store.Snapshot()
		for _, entry := range a.catalogHomeEntries() {
			rows = append(rows, connectionview.Row{ID: entry.ID, Name: entry.Label(), Detail: catalogSourceLocation(catalog, entry.Sources[entry.DefaultSourceID])})
		}
	} else {
		for _, path := range a.prefs.RecentRepos {
			rows = append(rows, connectionview.Row{ID: path, Name: path})
		}
	}
	f.model = b.Snapshot(v, rows, a.connectionIcons(c))
	store := a.catalog.store
	f.current = func() error {
		if a.current() != nil || a.catalog.store != store {
			return fmt.Errorf("打开仓库现场已变化")
		}
		return nil
	}
	f.tokens = func() connections.Tokens { return connections.Tokens{Panel: v.PanelToken, Draft: token()} }
	f.order = a.welcomeOrder(v, rows)
	f.ran = func(id string, result cmdexec.Result) {
		if id == "catalog.open" || id == "catalog.activate" {
			a.noteCatalogResult(result)
		}
	}
	return f
}

// catalogFrame draws the management window: one section for the repositories and
// two for the shared profiles, which belong to the connections.
func (a *App) catalogFrame(c *ui.Context) connectionFrame {
	f := connectionFrame{run: a.commandRun(), jobs: map[string]UICommandRequest{}, inputs: []string{"catalog/query"}}
	b, v := a.connectionForm(c)
	catalog, p, session := a.catalogSnapshot(), a.catalog.panel, a.catalog.inputSession
	v.Scene = fmt.Sprintf("%s:%s:catalog:%d", f.run, a.catalogStoreIdentity(), session)
	v.Open, v.Reading = p.Open, a.catalogReadingValue()
	v.Section, v.Query, v.Mode, v.Order = p.Section, p.Query, p.Mode, catalog.Sort
	v.QueryLifetime = a.textLifetime("catalog/query")
	v.RowsToken = a.catalogRowsToken() + ":" + p.Section
	v.Busy = a.catalog.job.Busy
	v.EditorDisabled = v.Busy || a.catalog.store == nil || a.catalog.err != ""
	v.Error, v.InteractionError = a.catalog.err, a.catalogInteractionError()
	v.Job = a.connectionJob(c, &f, "catalog-management", &a.catalog.job)
	w := catalogWindow{sources: map[string]bool{}}
	draftToken := func() string { return a.draftFormState("catalog", v.Target).Token }
	if p.Section == "connections" || p.Section == "executions" {
		kind, target := a.activeProfileDraft()
		key := connectionform.Key(kind, target)
		draftToken = func() string { return a.draftFormState("profile", key).Token }
		editor := a.connections.Profiles(b, &v, catalog, connections.ProfileInput{
			Kind: kind, Target: target, Draft: a.profileDraftValue(kind, target), Saved: a.initialProfileDraft(kind, target),
			Token: draftToken(), Query: p.Query, Selected: p.ProfileSelected == key,
		})
		w.rows, w.sources = editor.Rows, editor.Sources
	} else {
		a.projectRepositoryEditor(b, &v, catalog, &w)
	}
	f.model = b.Snapshot(v, w.rows, a.connectionIcons(c))
	w.values, w.fields = v, f.model.Fields()
	store := a.catalog.store
	f.current = func() error {
		if !a.catalog.panel.Open || a.catalog.inputSession != session || a.catalog.store != store || a.catalog.readingVersion != v.Reading.Version {
			return fmt.Errorf("仓库管理窗口已变化")
		}
		return nil
	}
	f.tokens = func() connections.Tokens {
		return connections.Tokens{Panel: a.catalogPanelToken(), Draft: draftToken()}
	}
	f.order = func(tokens connections.Tokens, action connectionui.Action) (connections.Order, error) {
		return a.resolveCatalogOrder(w, tokens, action)
	}
	f.reading = func(r connectionview.Reading) error { return a.installCatalogReading(v.Reading.Version, r) }
	f.ran = func(_ string, result cmdexec.Result) { a.noteCatalogResult(result) }
	return f
}

// projectRepositoryEditor adds the editor of a catalog entry and lists the
// others.
func (a *App) projectRepositoryEditor(b *connectionform.Builder, v *connectionview.Values, catalog repocatalog.Catalog, w *catalogWindow) {
	p, t := a.catalog.panel, b.T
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
		w.rows = append(w.rows, connectionview.Row{ID: entry.ID, Name: entry.Label(), Detail: catalog.SourceDisplay(entry.Sources[entry.DefaultSourceID]), Group: entry.Group, Favorite: entry.Favorite, Archived: entry.Archived, Active: opened[entry.ID] > 0})
	}
	adding := key == "new"
	v.EditorTitle = t("新增仓库")
	var entry repocatalog.Entry
	if !adding {
		var saved repocatalog.Source
		_, entry, saved, _ = catalog.Lookup(key)
		v.Outside = !slices.ContainsFunc(w.rows, func(r connectionview.Row) bool { return r.ID == selected })
		initial := a.initialCatalogDraft(key)
		v.Dirty = !sameCatalogDraft(d, initial)
		v.SavedSource = catalog.SourceDisplay(saved)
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
		v.EditorTitle = t("编辑仓库") + " · " + entry.Label()
	}
	if !adding && len(entry.Sources) > 1 {
		menu := connectionview.Menu{Kind: connectionview.SelectSource, Key: "sources", Label: t("访问来源")}
		for _, id := range repocatalog.SortedIDs(entry.Sources) {
			menu.Choices = append(menu.Choices, connectionview.Choice{Value: id, Label: catalog.SourceDisplay(entry.Sources[id])})
			w.sources[id] = true
		}
		b.Menu(menu)
	}
	b.Backends("kind", "来源", d.Kind).Accessible = t("仓库来源")
	b.Text("path", "仓库路径", d.Path, "catalog/"+key+"/path", "已有仓库的路径").Browse = true
	if d.Kind == "ssh-git" {
		b.Connection(catalog, d.Connection, "连接配置")
		if d.Connection == "" {
			w.servers = b.Servers(connections.Known(a.prefs.SSHProfiles), "connection", false)
			b.Text("host", "SSH 主机", d.Host, "catalog/"+key+"/host", "host-alias")
			b.Text("user", "SSH 用户", d.User, "catalog/"+key+"/user", "使用 SSH 配置")
			b.Text("port", "SSH 端口", d.Port, "catalog/"+key+"/port", "使用 SSH 配置")
		}
	}
	b.Text("name", "显示名称", d.Name, "catalog/"+key+"/name", "使用仓库名称")
	b.Text("group", "分组", d.Group, "catalog/"+key+"/group", "未分组")
	b.Add(connectionview.Field{Name: "favorite", Value: strconv.FormatBool(d.Favorite), Caption: t("收藏"), Kind: connectionview.ToggleField, Standalone: true})
	executionName := t("自定义程序")
	if e, ok := catalog.Executions[d.Execution]; ok {
		executionName = e.Name
	}
	choices := []connectionview.Choice{{Value: "", Label: t("自定义程序")}}
	for _, id := range repocatalog.SortedIDs(catalog.Executions) {
		e := catalog.Executions[id]
		if string(e.Backend) == d.Kind {
			choices = append(choices, connectionview.Choice{Value: id, Label: e.Name + " · " + e.Git})
		}
	}
	b.Choose("execution", "执行配置", d.Execution, executionName, choices)
	if d.Execution == "" {
		placeholder := "留空使用应用默认，git 使用 PATH"
		if d.Kind == "ssh-git" {
			placeholder = "git 或远端绝对路径"
		}
		b.Text("git", "Git 程序", d.Git, "catalog/"+key+"/git", placeholder)
		if d.Kind == "ssh-git" {
			b.Adapter(d.Adapter, d.Python, "catalog/"+key+"/python", "python3")
		}
	}
	if adding {
		b.Button(connectionview.SaveAndOpenRepository, "添加并打开", "", false, false, 0)
		b.Button(connectionview.SaveRepository, "添加", "", true, false, 0)
	} else {
		if !entry.Archived {
			label := "打开"
			if v.Dirty {
				label = "打开已保存版本"
			}
			b.Button(connectionview.ActivateRepository, label, "", false, v.Outside, 0)
		}
		if entry.Archived {
			b.Button(connectionview.RestoreRepository, "恢复条目", "", true, v.Outside, 0)
		}
		b.Button(connectionview.SaveRepository, "保存", "", !entry.Archived, false, 0)
	}
	if !adding {
		if ref, ok := catalog.Resolve(key); ok && ref.SourceID != entry.DefaultSourceID {
			b.Button(connectionview.UseSource, "使用此来源", ref.SourceID, false, false, 1)
			w.sources[ref.SourceID] = true
		}
		if catalog.Sort == "custom" && !v.Outside {
			canUp, canDown, passed := false, false, false
			for _, row := range w.rows {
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
			b.Button(connectionview.MoveRepository, "↑", "up", false, !canUp, 2).Accessible = t("上移仓库")
			b.Button(connectionview.MoveRepository, "↓", "down", false, !canDown, 2).Accessible = t("下移仓库")
			v.MoveHint = t("组内排序")
			if !canUp && !canDown {
				v.MoveHint = t("组内没有其他可见条目")
			}
		}
		if activeSources[key] {
			b.Button(connectionview.CloseRepository, "关闭仓库", "", false, v.Outside, 3)
		}
		if !entry.Archived {
			archive := b.Button(connectionview.ArchiveRepository, "归档条目", "", false, v.Outside, 3)
			archive.Description = entry.Label() + " · " + v.SavedSource
			archive.Confirm = t("确认归档此仓库")
			if count := opened[entry.ID]; count > 0 {
				archive.Confirm = fmt.Sprintf(t("归档并关闭 %d 个已打开的来源"), count)
			}
			if v.Outside {
				archive.Reason = t("请先显示此项")
			}
		}
	}
}
