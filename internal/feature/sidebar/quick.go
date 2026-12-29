package sidebar

import (
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

type QuickAction struct {
	View    navigationview.QuickAction
	Command string
	Args    MenuInput
}

func (in ReferenceActions) Quick(row Row) []QuickAction {
	var actions []QuickAction
	add := func(slot navigationview.SidebarSlot, text, label, id string, args MenuInput) {
		key := id + ":" + args.Mode + ":" + text
		actions = append(actions, QuickAction{navigationview.QuickAction{Key: key, Text: text, Label: in.Text(label), Slot: slot}, id, args})
	}
	if in.Dynamic && refname.IsReference(row.Kind) && refname.HasHistory(in.Refs, row.Target) {
		mark := "＋"
		if in.Includes(row.Target) {
			mark = "✓"
		}
		add(navigationview.SidebarSelection, mark, "加入/移出历史范围", "history.scope", MenuInput{Mode: "include", Target: row.Target, Enabled: cmdexec.Bool(!in.Includes(row.Target))})
		hidden := in.Excludes(row.Target)
		mark, label := "eye", "隐藏此引用"
		if hidden {
			mark, label = "eye-off", "恢复此引用"
		}
		add(navigationview.SidebarVisibility, mark, label, "history.scope", MenuInput{Mode: "hide", Target: row.Target, Enabled: cmdexec.Bool(!hidden)})
	}
	if row.Kind == "worktree" {
		args := MenuInput{Target: row.Target, Worktree: in.Worktree}
		mark := "＋"
		if row.Marker(in.Worktree, in.Branch) == "当前" {
			mark = "✓"
		}
		add(navigationview.SidebarSelection, mark, "定位此工作区的 HEAD，不切换工作区", "history.locate", args)
	} else if row.Target != "" && row.Kind != "submodule" {
		mark := "☆"
		starred := row.Starred(in.Stars)
		if starred {
			mark = "★"
		}
		label := strings.TrimPrefix(row.Label, "★ ")
		if refname.IsReference(row.Kind) {
			label = refname.Label(row.Target)
		}
		add(navigationview.SidebarFavorite, mark, "收藏 / 取消收藏", "favorite.set", MenuInput{Kind: row.Kind, Target: row.Target, Path: row.Path, Name: label, Enabled: cmdexec.Bool(!starred)})
	}
	return actions
}
