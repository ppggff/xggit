package catalog

import (
	"fmt"
	"slices"
	"strconv"

	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// WindowInput is what the window shows besides the state of the engine.
type WindowInput struct {
	Opened  []repocatalog.Reference // the source of each repository that is open
	Servers []gitread.SSHConfig     // that have been opened before
}

// Drawing is one drawing of the window. Its controls stand for what it holds.
type Drawing struct {
	values  connectionview.Values
	fields  []connectionview.Field
	rows    []connectionview.Row
	sources map[string]bool // that a control can show or choose
	servers map[string][]connectionform.Value
}

// Profiles is a drawing whose editor and list are about shared profiles, which
// can lead to the sources that use them.
func Profiles(rows []connectionview.Row, sources map[string]bool) Drawing {
	return Drawing{rows: rows, sources: sources}
}

// Frame completes the drawing.
func (d Drawing) Frame(b *connectionform.Builder, v connectionview.Values, icons []connectionview.Icon) (Drawing, connectionview.Snapshot) {
	model := b.Snapshot(v, d.rows, icons)
	d.values, d.fields = v, model.Fields()
	return d, model
}

// storeKey changes when another catalog is put to use.
func (c *Engine) storeKey(run string) string {
	return cmdkernel.Key(fmt.Sprintf("%s:%p", run, c.store))
}

// RowsToken changes with the entries that a window lists.
func (c *Engine) RowsToken(run string) string {
	var revision uint64
	if c.store != nil {
		revision = c.store.Revision()
	} else {
		revision = repocatalog.New().Revision
	}
	return fmt.Sprintf("%s:%d", c.storeKey(run), revision)
}

// Describe fills in what the window shows in every section.
func (c *Engine) Describe(v *connectionview.Values, run string) {
	w := c.State.window
	v.Scene = fmt.Sprintf("%s:%s:catalog:%d", run, c.storeKey(run), c.State.session)
	v.Open, v.Section, v.Query, v.Mode = w.Open, w.Section, w.Query, w.Mode
	v.Order = c.Snapshot().Sort
	v.RowsToken = c.RowsToken(run) + ":" + w.Section
	v.Busy, v.Error = c.job.Busy, c.broken
	v.EditorDisabled = v.Busy || !c.Available()
}

// ListsProfiles reports whether the window shows shared profiles.
func (w Window) ListsProfiles() bool { return w.Section == Connections || w.Section == Executions }

// DraftToken identifies the draft of a source.
func (c *Engine) DraftToken(run, key string) string {
	key, d := c.Draft(key)
	return feature.DraftToken(run, "catalog", key, d)
}

// Current reports whether the window is still the one that was drawn.
func (c *Engine) Current(session uint64, store *repocatalog.Store, reading uint64) bool {
	return c.State.window.Open && c.State.session == session && c.store == store && c.State.reading.Version == reading
}

// Editor adds the editor of a source and lists the repositories.
func (c *Engine) Editor(b *connectionform.Builder, v *connectionview.Values, run string, in WindowInput) Drawing {
	w, catalog, t := c.State.window, c.Snapshot(), b.T
	key, d := c.Draft(w.Selected)
	v.Target, v.DraftToken = key, feature.DraftToken(run, "catalog", key, d)
	v.Selected = w.Selected
	if ref, ok := catalog.Resolve(w.Selected); ok {
		v.Selected = ref.EntryID
	}
	opened, active := map[string]int{}, map[string]bool{}
	for _, ref := range in.Opened {
		opened[ref.EntryID]++
		active[ref.SourceID] = true
	}
	out := Drawing{sources: map[string]bool{}}
	if c.store != nil {
		for _, entry := range Entries(catalog, w.Query, w.Mode) {
			out.rows = append(out.rows, connectionview.Row{ID: entry.ID, Name: entry.Label(), Detail: catalog.SourceDisplay(entry.Sources[entry.DefaultSourceID]), Group: entry.Group, Favorite: entry.Favorite, Archived: entry.Archived, Active: opened[entry.ID] > 0})
		}
	}
	v.EditorTitle = t("新增仓库")
	if key == NewEntry {
		out.form(b, catalog, key, d, in.Servers)
		b.Button(connectionview.SaveAndOpenRepository, "添加并打开", "", false, false, 0)
		b.Button(connectionview.SaveRepository, "添加", "", true, false, 0)
		return out
	}
	_, entry, saved, _ := catalog.Lookup(key)
	v.Outside = !hasRow(out.rows, v.Selected)
	fresh := newDraft(catalog, key)
	v.Dirty = !d.same(fresh)
	v.SavedSource = catalog.SourceDisplay(saved)
	if d.Path != "" && d.Path != fresh.Path {
		v.DraftPath = d.Path
	}
	// A search by name alone need not give up the mode.
	switch w.Mode {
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
	if len(entry.Sources) > 1 {
		menu := connectionview.Menu{Kind: connectionview.SelectSource, Key: "sources", Label: t("访问来源")}
		for _, id := range repocatalog.SortedIDs(entry.Sources) {
			menu.Choices = append(menu.Choices, connectionview.Choice{Value: id, Label: catalog.SourceDisplay(entry.Sources[id])})
			out.sources[id] = true
		}
		b.Menu(menu)
	}
	out.form(b, catalog, key, d, in.Servers)
	out.buttons(b, v, catalog, entry, key, opened[entry.ID], active[key])
	return out
}

// form adds the fields of a source.
func (d *Drawing) form(b *connectionform.Builder, catalog repocatalog.Catalog, key string, draft Draft, servers []gitread.SSHConfig) {
	t, prefix, remote := b.T, "catalog/"+key+"/", draft.Kind == sshGit
	b.Backends("kind", "来源", draft.Kind).Accessible = t("仓库来源")
	b.Text("path", "仓库路径", draft.Path, prefix+"path", "已有仓库的路径").Browse = true
	if remote {
		b.Connection(catalog, draft.Connection, "连接配置")
		if draft.Connection == "" {
			d.servers = b.Servers(servers, "connection", false)
			b.Text("host", "SSH 主机", draft.Host, prefix+"host", "host-alias")
			b.Text("user", "SSH 用户", draft.User, prefix+"user", "使用 SSH 配置")
			b.Text("port", "SSH 端口", draft.Port, prefix+"port", "使用 SSH 配置")
		}
	}
	b.Text("name", "显示名称", draft.Name, prefix+"name", "使用仓库名称")
	b.Text("group", "分组", draft.Group, prefix+"group", "未分组")
	b.Add(connectionview.Field{Name: "favorite", Value: strconv.FormatBool(draft.Favorite), Caption: t("收藏"), Kind: connectionview.ToggleField, Standalone: true})
	program := t("自定义程序")
	choices := []connectionview.Choice{{Value: "", Label: program}}
	if e, ok := catalog.Executions[draft.Execution]; ok {
		program = e.Name
	}
	for _, id := range repocatalog.SortedIDs(catalog.Executions) {
		if e := catalog.Executions[id]; string(e.Backend) == draft.Kind {
			choices = append(choices, connectionview.Choice{Value: id, Label: e.Name + " · " + e.Git})
		}
	}
	b.Choose("execution", "执行配置", draft.Execution, program, choices)
	if draft.Execution != "" {
		return
	}
	placeholder := "留空使用应用默认，git 使用 PATH"
	if remote {
		placeholder = "git 或远端绝对路径"
	}
	b.Text("git", "Git 程序", draft.Git, prefix+"git", placeholder)
	if remote {
		b.Adapter(draft.Adapter, draft.Python, prefix+"python", "python3")
	}
}

// buttons adds what can be done with a repository that has been added. Most of
// it waits until the list shows the repository.
func (d *Drawing) buttons(b *connectionform.Builder, v *connectionview.Values, catalog repocatalog.Catalog, entry repocatalog.Entry, key string, opened int, active bool) {
	t := b.T
	if entry.Archived {
		b.Button(connectionview.RestoreRepository, "恢复条目", "", true, v.Outside, 0)
	} else {
		label := "打开"
		if v.Dirty {
			label = "打开已保存版本"
		}
		b.Button(connectionview.ActivateRepository, label, "", false, v.Outside, 0)
	}
	b.Button(connectionview.SaveRepository, "保存", "", !entry.Archived, false, 0)
	if ref, ok := catalog.Resolve(key); ok && ref.SourceID != entry.DefaultSourceID {
		b.Button(connectionview.UseSource, "使用此来源", ref.SourceID, false, false, 1)
	}
	if catalog.Sort == "custom" && !v.Outside {
		up, down := d.neighbors(entry)
		b.Button(connectionview.MoveRepository, "↑", "up", false, !up, 2).Accessible = t("上移仓库")
		b.Button(connectionview.MoveRepository, "↓", "down", false, !down, 2).Accessible = t("下移仓库")
		v.MoveHint = t("组内排序")
		if !up && !down {
			v.MoveHint = t("组内没有其他可见条目")
		}
	}
	if active {
		b.Button(connectionview.CloseRepository, "关闭仓库", "", false, v.Outside, 3)
	}
	if entry.Archived {
		return
	}
	archive := b.Button(connectionview.ArchiveRepository, "归档条目", "", false, v.Outside, 3)
	archive.Description = entry.Label() + " · " + v.SavedSource
	archive.Confirm = t("确认归档此仓库")
	if opened > 0 {
		archive.Confirm = fmt.Sprintf(t("归档并关闭 %d 个已打开的来源"), opened)
	}
	if v.Outside {
		archive.Reason = t("请先显示此项")
	}
}

// neighbors reports whether the list shows others of the same group before and
// after an entry.
func (d *Drawing) neighbors(entry repocatalog.Entry) (before, after bool) {
	at := slices.IndexFunc(d.rows, func(r connectionview.Row) bool { return r.ID == entry.ID })
	for i, row := range d.rows {
		if row.Group == entry.Group {
			before, after = before || i < at, after || i > at
		}
	}
	return before, after
}

func hasRow(rows []connectionview.Row, id string) bool {
	return slices.ContainsFunc(rows, func(r connectionview.Row) bool { return r.ID == id })
}

// Welcome is the page that is there while no repository is open.
type Welcome struct {
	values connectionview.Values
	rows   []connectionview.Row
	path   string
}

// Welcome draws that page. Without a catalog it lists the paths that were opened
// last.
func (c *Engine) Welcome(b *connectionform.Builder, v connectionview.Values, run string, recent []string, icons []connectionview.Icon) (Welcome, connectionview.Snapshot) {
	out := Welcome{path: c.State.path}
	v.Scene, v.DraftToken, v.RowsToken = run+":welcome", feature.DraftToken(run, "repository", "local", out.path), c.RowsToken(run)
	b.Text("path", "本地 Git 仓库路径", out.path, "path", "本地 Git 仓库路径")
	if c.store != nil {
		catalog := c.store.Snapshot()
		for _, entry := range Entries(catalog, "", "normal") {
			out.rows = append(out.rows, connectionview.Row{ID: entry.ID, Name: entry.Label(), Detail: sourceaccess.Location(catalog, entry.Sources[entry.DefaultSourceID])})
		}
	} else {
		for _, path := range recent {
			out.rows = append(out.rows, connectionview.Row{ID: path, Name: path})
		}
	}
	out.values = v
	return out, b.Snapshot(v, out.rows, icons)
}

// ProfileTarget is the shared-profile portion of this particular catalog
// window. The host supplies the other feature's editor and draft token.
type ProfileTarget struct {
	Kind, Target, Key, Query string
	Selected                 bool
}

func (w Window) ProfileTarget() (ProfileTarget, bool) {
	if !w.ListsProfiles() {
		return ProfileTarget{}, false
	}
	kind, target := w.Profile()
	key := connectionform.Key(kind, target)
	return ProfileTarget{Kind: kind, Target: target, Key: key, Query: w.Query, Selected: w.ProfileSelected == key}, true
}

// WindowGuard checks session, store and reading together before any report.
func (c *Engine) WindowGuard(reading uint64) func() error {
	session, store := c.State.Session(), c.store
	return func() error {
		if !c.Current(session, store, reading) {
			return fmt.Errorf("仓库管理窗口已变化")
		}
		return nil
	}
}
