package sidebar

import (
	"slices"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func (m MenuBuilder) Reference(row Row) []navigationview.MenuItem {
	items := m.FavoriteMoves(row)
	if m.Page.Present {
		kinds := []struct{ kind, label string }{{"ref-name", "复制引用名称"}, {"ref-full", "复制完整引用名"}}
		target := row.Target
		if row.Kind == "worktree" {
			kinds = []struct{ kind, label string }{{"worktree-path", "复制工作区路径"}}
			target = row.Path
		}
		for _, item := range kinds {
			if value, err := m.Copy(item.kind, target); err == nil {
				items = append(items, m.Item(m.Text(item.label), "clipboard.copy", MenuInput{Kind: item.kind, Target: target, Revision: cmdkernel.Key(value)}, false, false))
			}
		}
		if len(items) > 0 {
			items = append(items, navigationview.MenuItem{Separator: true})
		}
	}
	locate := MenuInput{Target: row.Target, Worktree: m.Worktree}
	if m.Page.Present {
		locate.Worktree = m.PagePath
	}
	for _, ref := range m.Refs {
		if ref.Name == row.Target && ref.IsCommit() {
			locate.Revision = ref.OID
			break
		}
	}
	if row.Kind == "worktree" {
		args := MenuInput{Path: row.Path}
		return append(items, m.Item(m.Text("切换到此工作区"), "worktree.activate", args, !m.Page.Present, false), m.Item(m.Text("定位工作区 HEAD"), "history.locate", locate, !m.HasPrimary, false))
	}
	if row.Kind == "tag" {
		args := MenuInput{Target: row.Target, Worktree: m.Worktree}
		for _, ref := range m.Refs {
			if ref.Name == row.Target {
				args.Revision = ref.ObjectOID
				break
			}
		}
		items = append(items, m.Item(m.Text("查看标签详情"), "tag.open", args, !m.Page.Present, false))
	}
	hasHistory := refname.HasHistory(m.Refs, row.Target)
	items = append(items, m.Item(m.Text("定位到提交"), "history.locate", locate, !hasHistory || !m.HasPrimary, false))
	if m.Dynamic && refname.IsReference(row.Kind) && hasHistory {
		items = append(items, m.Item(m.Text("只显示此引用的历史"), "history.scope", MenuInput{Mode: "only", Target: row.Target}, false, false), m.Item(m.Text("加入选定引用范围"), "history.scope", MenuInput{Mode: "include", Target: row.Target, Enabled: cmdexec.Bool(true)}, false, m.Includes(row.Target)))
		mode, label, enabled := "hide", "隐藏此引用", cmdexec.Bool(true)
		if m.Excludes(row.Target) {
			mode, label, enabled = "restore", "恢复此引用", nil
		}
		items = append(items, m.Item(m.Text(label), "history.scope", MenuInput{Mode: mode, Target: row.Target, Enabled: enabled}, false, false))
	}
	if row.Group == "收藏" || refname.IsReference(row.Kind) || row.Kind == "commit" {
		label := strings.TrimPrefix(row.Label, "★ ")
		if refname.IsReference(row.Kind) {
			label = refname.Label(row.Target)
		}
		item := bookmark.Bookmark{Kind: row.Kind, Target: row.Target, Path: row.Path, Label: label}
		items = append(items, m.Item(m.Text("收藏 / 取消收藏"), "favorite.set", MenuInput{Kind: item.Kind, Target: item.Target, Path: item.Path, Name: item.Label, Enabled: cmdexec.Bool(bookmark.Index(m.Stars, item) < 0)}, false, false))
	}
	return items
}
func (m MenuBuilder) FavoriteMoves(row Row) []navigationview.MenuItem {
	if row.Group != "收藏" {
		return nil
	}
	source := m.FavoritesSource()
	item := row.Bookmark()
	bookmarks := source.Bookmarks("收藏")
	positions := source.VisibleStars(bookmarks)
	at := slices.Index(positions, bookmark.Index(bookmarks, item))
	var children []navigationview.MenuItem
	for _, choice := range []struct {
		label, direction string
		disabled         bool
	}{{"上移收藏", "up", at <= 0}, {"下移收藏", "down", at < 0 || at >= len(positions)-1}, {"置顶收藏", "first", at <= 0}, {"置底收藏", "last", at < 0 || at >= len(positions)-1}} {
		children = append(children, m.Item(m.Text(choice.label), "favorite.move", MenuInput{Kind: item.Kind, Target: item.Target, Path: item.Path, Direction: choice.direction}, choice.disabled, false))
	}
	return []navigationview.MenuItem{{Label: m.Text("调整收藏顺序"), Children: children}, {Separator: true}}
}

func BadgeItems(badge refname.Badge, reference func(Row) []navigationview.MenuItem) []navigationview.MenuItem {
	local := reference(Row{Kind: badge.Kind, Target: badge.Target, Path: badge.Path, Label: badge.Label})
	if badge.Upstream == "" {
		return local
	}
	return []navigationview.MenuItem{{Label: badge.Label, Children: local}, {Label: refname.Label(badge.Upstream), Children: reference(Row{Kind: "remote", Target: badge.Upstream, Label: refname.Label(badge.Upstream)})}}
}
