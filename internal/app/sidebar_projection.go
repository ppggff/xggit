package app

// Native mount. Build a detached sidebar frame for the current repository.

import (
	"path/filepath"
	"slices"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/sidebar"
	"xggit/internal/navigationview"
	"xggit/internal/pathlabel"
	"xggit/internal/refname"
	"xggit/internal/typeface"

	"github.com/egoist/mygo/ui"
)

type sidebarFrame struct {
	model               navigationview.Snapshot
	owner               *session
	page                *page
	epoch, pageInstance uint64
	run, scene, token   string
	sidebarRows         []sideRow
}

func (a *App) sidebarScene(owner *session) string {
	p := owner.current()
	if p == nil {
		return ""
	}
	return a.pageMountScene("sidebar", owner, p)
}

// Keep only the immutable rows already held by the current renderer.
// Commands, native input lifetimes and the rest of the frame are rebuilt.
type sidebarFrameKey struct {
	scene, input, locale, worktree, branch string
}

type sidebarFrameRows struct {
	key  sidebarFrameKey
	rows navigationview.SidebarRows
}

func (a *App) sidebarProjection(c *ui.Context, owner *session) sidebarFrame {
	snapshot := a.cachedSidebarRows(owner, nil)
	rows, view := snapshot.rows, snapshot.view
	f := sidebarFrame{owner: owner, page: owner.current(), epoch: owner.commandEpoch, run: a.commandRun(), scene: a.sidebarScene(owner), token: a.sidebarTokenForRows(owner, snapshot.key), sidebarRows: rows}
	if f.page != nil {
		f.pageInstance = f.page.commandInstance
	}
	scope, explanation := historyScope(owner, c.Locale())
	scopeLabel := localize(c.Locale(), "历史：") + scope
	if !f.page.dynamicReferences() {
		scopeLabel = localize(c.Locale(), "本页：") + scope
	}
	v := navigationview.Sidebar{NoRowHover: a.prefs.NoListHover("sidebar"), Scene: f.scene, Token: f.token, RepositoryLabel: filepath.Base(f.page.repo.Path) + " · " + refname.Label(f.page.repo.Branch), RepositoryTip: f.page.repo.Path + "\n" + f.page.repo.Head, Filter: owner.current().sidebar.Filter(), FilterKey: pageFocusKey(owner.current(), "sidebar"), Sort: f.page.sidebar.BaseOrder(), FoldersFirst: f.page.sidebar.FoldersFirst(), Mode: map[string]string{"全部": "all", "仅引用": "references", "选定引用": "selected", "隐藏的": "hidden"}[owner.current().sidebar.Scope()], ScopeLabel: scopeLabel, ScopeTip: scope + "\n" + explanation, Cursor: -1, AllClosed: sidebarAllCollapsed(rows, view), Reading: navigationview.Reading{Position: owner.current().sideReading.Position(), Version: owner.current().sideReading.Version()}}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "sidebar", "", 0)
	v.FilterLifetime = a.textLifetime(v.FilterKey)
	v.RevealSerial, v.RevealIndex = owner.current().sideReading.Serial(), owner.current().sideReading.Index()
	for _, j := range []*cmdexec.Slot{owner.worktreeReadSlot(), owner.moduleReadSlot(), owner.current().referenceReadSlot()} {
		if j.Err != "" {
			v.Errors = append(v.Errors, jobErrorFor(c, j))
		}
	}
	for _, sort := range []string{"名称", "最近提交"} {
		v.Sorts = append(v.Sorts, navigationview.Choice{ID: sidebar.OrderID(sort), Label: localize(c.Locale(), sort)})
	}
	for _, mode := range []struct{ id, label string }{{"all", "全部"}, {"references", "仅引用"}, {"selected", "选定引用"}, {"hidden", "隐藏的"}} {
		v.Modes = append(v.Modes, navigationview.Choice{ID: mode.id, Label: localize(c.Locale(), mode.label)})
	}
	v.Empty = localize(c.Locale(), "当前条件没有匹配的条目")
	if owner.current().sidebar.Scope() == "隐藏的" {
		v.Empty = localize(c.Locale(), "没有手动隐藏的引用")
	}
	// The keyboard follows the first matching key. As in the original
	// row loop, the visual outline follows the last one for duplicate keys.
	if requested := f.page.sidebar.Cursor(); requested != "" && len(rows) > 0 {
		v.Cursor, v.CursorIsFallback = 0, true
		for i := len(rows) - 1; i >= 0; i-- {
			if sidebarKeyMatches(rows[i], requested) {
				v.Cursor, v.CursorIsFallback = i, false
				break
			}
		}
	}
	// Cursor, reading and command token are fresh even when rows match.
	// The context marker also uses the owning repository, which can differ
	// from the page's repository when inspecting another worktree.
	key := sidebarFrameKey{scene: f.scene, input: snapshot.key, locale: c.Locale(), worktree: owner.repo.Path, branch: owner.repo.Branch}
	if cached := a.navigationSidebarRows; cached.key == key {
		f.model = a.navigationModel(c, navigationview.Values{Sidebar: v}).WithSidebarRows(cached.rows)
		return f
	}
	bookmarks := a.prefs.Stars[owner.repo.Identity()]
	favorites := make(map[bookmark.Key]bool, len(bookmarks))
	for _, bookmark := range bookmarks {
		favorites[bookmark.Key()] = true
	}
	v.Rows = slices.Grow(v.Rows, len(rows))
	for i, row := range rows {
		key := sidebarRowKey(row)
		label := row.DisplayLabel(localeText([]string{c.Locale()}))
		tip := row.Target
		if row.Kind == "worktree" {
			tip = row.Path + "\n" + row.Target
		}
		if row.Header || row.Folder {
			tip = localize(c.Locale(), "展开/收起分组 · ") + row.Path
		}
		closed := view.closed(row.Target)
		value := navigationview.SidebarRow{Key: key, NativeKey: f.scene + ":" + key, Label: label, Tooltip: tip, Icon: row.Icon(), Depth: row.Depth, Header: row.Header, Folder: row.Folder, Reference: refname.IsReference(row.Kind), Closed: closed}
		if value.Reference {
			value.LabelHead, value.LabelTail = pathlabel.Split(label)
			value.LabelFocus = snapshot.labelFocus[i]
		}
		if row.Header {
			if order, ok := owner.current().sidebar.Order(row.Target); ok {
				value.CustomOrder = slices.Contains(sidebar.Choices(row.Target), order.Order)
			}
		}
		value.ContextMarker = row.Marker(owner.repo.Path, owner.repo.Branch)
		if value.ContextMarker == "当前" {
			value.ContextMarker = ""
			value.Markers[navigationview.SidebarSelection] = navigationview.SidebarMarker{
				Text: "✓", Label: localize(c.Locale(), "当前工作区"), Tooltip: localize(c.Locale(), "当前打开的工作区；与历史范围勾选无关"),
			}
		} else if refname.IsReference(row.Kind) {
			if owner.current().timeline.Includes(row.Target) {
				value.Markers[navigationview.SidebarSelection] = navigationview.SidebarMarker{Text: "✓", Label: localize(c.Locale(), "历史范围标记")}
			}
			if owner.current().timeline.Excludes(row.Target) {
				value.Markers[navigationview.SidebarVisibility] = navigationview.SidebarMarker{Text: "eye-off", Label: localize(c.Locale(), "已隐藏")}
			}
		}
		if favorites[bookmark.Key{Kind: row.Kind, Target: row.Target, Path: row.Path}] {
			value.Markers[navigationview.SidebarFavorite] = navigationview.SidebarMarker{Text: "★", Label: localize(c.Locale(), "已收藏")}
		}
		v.Rows = append(v.Rows, value)
	}
	f.model = a.navigationModel(c, navigationview.Values{Sidebar: v})
	a.navigationSidebarRows = sidebarFrameRows{key: key, rows: f.model.SidebarRows()}
	return f
}
