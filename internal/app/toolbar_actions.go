package app

import (
	"xggit/internal/titlebar"
)

// Only parameter-free panel openers are eligible. Never infer a Git operation,
// clipboard action, export, query, or command arguments from usage.
type toolbarUse = titlebar.Use
type toolbarAction struct {
	ID, Icon, Title, Panel string
	Recent                 bool
}

var toolbarPool = []toolbarAction{
	{ID: "catalog.open", Icon: "folder", Title: "仓库管理", Panel: "catalog"},
	{ID: "diagnostics.open", Icon: "diagnostics", Title: "诊断控制台", Panel: "diagnostics"},
	{ID: "settings.open", Icon: "gear", Title: "设置", Panel: "settings"},
	{ID: "operations.open", Icon: "recent", Title: "操作历史", Panel: "operations"},
	{ID: "commands.open", Icon: "toc", Title: "命令与状态", Panel: "commands"},
	{ID: "repo.ssh.dialog", Icon: "remote", Title: "打开 SSH 仓库…", Panel: "ssh"},
	{ID: "app.updates", Icon: "export", Title: "版本与更新", Panel: "updates"},
}

func toolbarCommandIDs() []string {
	ids := make([]string, 0, len(toolbarPool))
	for _, item := range toolbarPool {
		ids = append(ids, item.ID)
	}
	return ids
}
func (a *App) rankedToolbarActions() []toolbarAction {
	out := []toolbarAction{}
	for _, ranked := range titlebar.Rank(toolbarCommandIDs(), a.prefs.ToolbarUsage, a.prefs.ToolbarSlots) {
		for _, item := range toolbarPool {
			if item.ID == ranked.ID {
				item.Recent = ranked.Recent
				out = append(out, item)
				break
			}
		}
	}
	return out
}

type toolbarActionState struct {
	ID     string `json:"commandId"`
	Recent bool   `json:"recent"`
}

func (a *App) toolbarActionStates() []toolbarActionState {
	out := []toolbarActionState{}
	for _, item := range a.rankedToolbarActions() {
		out = append(out, toolbarActionState{item.ID, item.Recent})
	}
	return out
}

func (a *App) fixedToolbarActions() []toolbarAction {
	order := titlebar.FixedOrder(toolbarCommandIDs(), a.prefs.ToolbarOrder, a.prefs.ToolbarUsage, a.prefs.ToolbarSlots)
	out := []toolbarAction{}
	for _, id := range order[:min(len(order), titlebar.SlotCount(a.prefs.ToolbarSlots))] {
		for _, item := range toolbarPool {
			if item.ID == id {
				out = append(out, item)
			}
		}
	}
	return out
}
func (a *App) recentToolbarActions() []toolbarAction {
	out := []toolbarAction{}
	for _, recent := range titlebar.Recent(toolbarCommandIDs(), a.prefs.ToolbarUsage, 3) {
		for _, item := range toolbarPool {
			if item.ID == recent.ID {
				item.Recent = true
				out = append(out, item)
			}
		}
	}
	return out
}
func toolbarStates(items []toolbarAction) []toolbarActionState {
	out := []toolbarActionState{}
	for _, item := range items {
		out = append(out, toolbarActionState{item.ID, item.Recent})
	}
	return out
}
