package sidebar

import (
	"path/filepath"
	"slices"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"
	"xggit/internal/pathlabel"
	"xggit/internal/refname"
)

// Keep only the immutable rows already held by the current renderer.
// Commands, native input lifetimes and the rest of the frame are rebuilt.
type FrameKey struct {
	Scene, input, locale, worktree, branch string
}

type FrameRows struct {
	key  FrameKey
	rows navigationview.SidebarRows
}

func (c FrameRows) Key() FrameKey { return c.key }

type Appearance struct {
	Owner, Page                *gitread.Repo
	State                      State
	Reading                    Reading
	Locale, Scope, Explanation string
	Dynamic                    bool
	Stars                      []bookmark.Bookmark
}

// Labels and membership are borrowed for this call only. Keep them
// separate from the data used to form the cached frame key.
type Decoration struct {
	Text               func(string) string
	Includes, Excludes func(string) bool
}

func (p Projection) controls(v navigationview.Sidebar, in Appearance, text func(string) string) navigationview.Sidebar {
	rows := p.List()
	v.RepositoryLabel = filepath.Base(in.Page.Path) + " · " + refname.Label(in.Page.Branch)
	v.RepositoryTip = in.Page.Path + "\n" + in.Page.Head
	v.Filter, v.Sort, v.FoldersFirst, v.Mode = in.State.Filter(), in.State.BaseOrder(), in.State.FoldersFirst(), in.State.ModeID()
	v.ScopeLabel = text("历史：") + in.Scope
	if !in.Dynamic {
		v.ScopeLabel = text("本页：") + in.Scope
	}
	v.ScopeTip = in.Scope + "\n" + in.Explanation
	v.Cursor, v.AllClosed = -1, p.AllCollapsed()
	v.Reading = navigationview.Reading{Position: in.Reading.Position(), Version: in.Reading.Version()}
	v.RevealSerial, v.RevealIndex = in.Reading.Serial(), in.Reading.Index()
	for _, sort := range []string{"名称", "最近提交"} {
		v.Sorts = append(v.Sorts, navigationview.Choice{ID: OrderID(sort), Label: text(sort)})
	}
	for _, mode := range []struct{ id, label string }{{"all", "全部"}, {"references", "仅引用"}, {"selected", "选定引用"}, {"hidden", "隐藏的"}} {
		v.Modes = append(v.Modes, navigationview.Choice{ID: mode.id, Label: text(mode.label)})
	}
	v.Empty = text("当前条件没有匹配的条目")
	if in.State.Scope() == "隐藏的" {
		v.Empty = text("没有手动隐藏的引用")
	}
	// The keyboard follows the first matching key. As in the original
	// row loop, the visual outline follows the last one for duplicate keys.
	if requested := in.State.Cursor(); requested != "" && rows.Len() > 0 {
		v.Cursor, v.CursorIsFallback = 0, true
		for i := rows.Len() - 1; i >= 0; i-- {
			if KeyMatches(rows.At(i), requested) {
				v.Cursor, v.CursorIsFallback = i, false
				break
			}
		}
	}

	return v
}

// Rows are reused only for the same page input and worktree marker.
// The requested cursor, scroll state and command token belong to this frame.
func (c *FrameRows) Model(snapshot Projection, v navigationview.Sidebar, in Appearance, paint Decoration, build func(navigationview.Sidebar) navigationview.Snapshot) navigationview.Snapshot {
	v = snapshot.controls(v, in, paint.Text)
	key := FrameKey{Scene: v.Scene, input: snapshot.Key(), locale: in.Locale, worktree: in.Owner.Path, branch: in.Owner.Branch}
	if c.key == key {
		return build(v).WithSidebarRows(c.rows)
	}
	rows := snapshot.rows
	bookmarks := in.Stars
	favorites := make(map[bookmark.Key]bool, len(bookmarks))
	for _, bookmark := range bookmarks {
		favorites[bookmark.Key()] = true
	}
	v.Rows = slices.Grow(v.Rows, len(rows))
	for i, row := range rows {
		key := RowKey(row)
		label := row.DisplayLabel(paint.Text)
		tip := row.Target
		if row.Kind == "worktree" {
			tip = row.Path + "\n" + row.Target
		}
		if row.Header || row.Folder {
			tip = paint.Text("展开/收起分组 · ") + row.Path
		}
		closed := snapshot.Closed(row.Target)
		value := navigationview.SidebarRow{Key: key, NativeKey: v.Scene + ":" + key, Label: label, Tooltip: tip, Icon: row.Icon(), Depth: row.Depth, Header: row.Header, Folder: row.Folder, Reference: refname.IsReference(row.Kind), Closed: closed}
		if value.Reference {
			value.LabelHead, value.LabelTail = pathlabel.Split(label)
			value.LabelFocus = snapshot.LabelFocus(i)
		}
		if row.Header {
			if order, ok := in.State.Order(row.Target); ok {
				value.CustomOrder = slices.Contains(Choices(row.Target), order.Order)
			}
		}
		value.ContextMarker = row.Marker(in.Owner.Path, in.Owner.Branch)
		if value.ContextMarker == "当前" {
			value.ContextMarker = ""
			value.Markers[navigationview.SidebarSelection] = navigationview.SidebarMarker{
				Text: "✓", Label: paint.Text("当前工作区"), Tooltip: paint.Text("当前打开的工作区；与历史范围勾选无关"),
			}
		} else if refname.IsReference(row.Kind) {
			if paint.Includes(row.Target) {
				value.Markers[navigationview.SidebarSelection] = navigationview.SidebarMarker{Text: "✓", Label: paint.Text("历史范围标记")}
			}
			if paint.Excludes(row.Target) {
				value.Markers[navigationview.SidebarVisibility] = navigationview.SidebarMarker{Text: "eye-off", Label: paint.Text("已隐藏")}
			}
		}
		if favorites[bookmark.Key{Kind: row.Kind, Target: row.Target, Path: row.Path}] {
			value.Markers[navigationview.SidebarFavorite] = navigationview.SidebarMarker{Text: "★", Label: paint.Text("已收藏")}
		}
		v.Rows = append(v.Rows, value)
	}

	model := build(v)
	*c = FrameRows{key: key, rows: model.SidebarRows()}
	return model
}
