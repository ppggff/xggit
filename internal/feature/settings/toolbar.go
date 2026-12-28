package settings

import (
	"slices"
	"xggit/internal/feature"

	"xggit/internal/cmdkernel"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"
)

// Opener is a command that the title bar can offer. It opens a window and needs
// no arguments; what changes a repository, copies or writes never gets there.
type Opener struct {
	ID, Icon, Title, Panel string
	Recent                 bool
}

var openers = []Opener{
	{ID: "catalog.open", Icon: "folder", Title: "仓库管理", Panel: "catalog"},
	{ID: "diagnostics.open", Icon: "diagnostics", Title: "诊断控制台", Panel: "diagnostics"},
	{ID: "settings.open", Icon: "gear", Title: "设置", Panel: "settings"},
	{ID: "operations.open", Icon: "recent", Title: "操作历史", Panel: "operations"},
	{ID: "commands.open", Icon: "toc", Title: "命令与状态", Panel: "commands"},
	{ID: "repo.ssh.dialog", Icon: "remote", Title: "打开 SSH 仓库…", Panel: "ssh"},
	{ID: "app.updates", Icon: "export", Title: "版本与更新", Panel: "updates"},
}

// Openers are all that can be offered, in the order of a new installation.
func Openers() []Opener { return slices.Clone(openers) }

func OpenerIDs() []string {
	ids := make([]string, 0, len(openers))
	for _, o := range openers {
		ids = append(ids, o.ID)
	}
	return ids
}

// OpenerOf is the opener with an ID, or nil.
func OpenerOf(id string) *Opener {
	for _, o := range openers {
		if o.ID == id {
			return &o
		}
	}
	return nil
}

func offered(actions []titlebar.Action) []Opener {
	out := []Opener{}
	for _, action := range actions {
		if o := OpenerOf(action.ID); o != nil {
			o.Recent = action.Recent
			out = append(out, *o)
		}
	}
	return out
}

// Ranked are the openers by how often they have been used, with the last one at
// the end.
func Ranked(v preferences.Values) []Opener {
	return offered(titlebar.Rank(OpenerIDs(), v.ToolbarUsage, v.ToolbarSlots))
}

// Fixed are the openers that the title bar shows.
func Fixed(v preferences.Values) []Opener {
	order := titlebar.FixedOrder(OpenerIDs(), v.ToolbarOrder, v.ToolbarUsage, v.ToolbarSlots)
	var shown []titlebar.Action
	for _, id := range order[:min(len(order), titlebar.SlotCount(v.ToolbarSlots))] {
		shown = append(shown, titlebar.Action{ID: id})
	}
	return offered(shown)
}

// Latest are the openers that were used last.
func Latest(v preferences.Values) []Opener {
	return offered(titlebar.Recent(OpenerIDs(), v.ToolbarUsage, 3))
}

// Shown is an opener in ui.state.
type Shown struct {
	ID     string `json:"commandId"`
	Recent bool   `json:"recent"`
}

func Summary(list []Opener) []Shown {
	out := []Shown{}
	for _, o := range list {
		out = append(out, Shown{o.ID, o.Recent})
	}
	return out
}

// UseSummary is how often an opener has been used, in receipts.
type UseSummary struct {
	CommandID string `json:"commandId"`
	Count     uint32 `json:"count"`
	Last      uint64 `json:"last"`
	Key       string `json:"key"`
}

var ToolbarUseFact = cmdkernel.NewFact[UseSummary](90, "toolbarUse")

// Learn counts one more use of an opener.
func Learn(v preferences.Values, id string) (next preferences.Values, effect cmdkernel.Effect, ok bool) {
	uses, ok := titlebar.Learn(OpenerIDs(), v.ToolbarUsage, id)
	if !ok {
		return v, cmdkernel.Effect{}, false
	}
	target := func(uses map[string]titlebar.Use) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{ToolbarUseFact.Of(&UseSummary{CommandID: id, Count: uses[id].Count, Last: uses[id].Last, Key: cmdkernel.Key(uses)})}}
	}
	effect = cmdkernel.Effect{Kind: "titlebar.usage.saved", Before: target(v.ToolbarUsage), After: target(uses)}
	v.ToolbarUsage = uses
	return v, effect, true
}

// Only an actual eligible opening/refresh publication may request learning.
// A handler call, acceptance, query, close or restoration is not a use fact.
func UseEffect(id string, effect cmdkernel.Effect, consoleOpen bool) bool {
	opener := OpenerOf(id)
	if opener == nil {
		return false
	}
	if opener.Panel == "diagnostics" {
		return (effect.Kind == "log.console.opened" || effect.Kind == "log.console.refreshed") && consoleOpen
	}
	panel := feature.PanelFact.In(effect.After)
	return (effect.Kind == "panel.opened" || effect.Kind == "panel.refreshed" || effect.Kind == "catalog.panel.changed") && panel != nil && panel.Panel == opener.Panel && panel.Visible
}
