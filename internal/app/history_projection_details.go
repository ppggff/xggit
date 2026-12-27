package app

// Native mount. Bind page details and repository badges to the current history frame.

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/refname"

	"github.com/egoist/mygo/ui"
)

func (a *App) historyDetails(f *historyFrame, c *ui.Context, v *historyview.Values, palette historyLanePalette) {
	s, p := f.owner, f.page
	var refs *sessionReferences
	for _, condition := range historyConditions(p, c.Locale()) {
		if condition.Key == "text" && p.timeline.Criteria().Kind == "组合" {
			f.termChips(v, p.timeline.Terms(), false)
			continue
		}
		remove := f.control(f.tr("移除筛选条件：")+condition.Label, "close", "history.condition.remove", historyMenuInput{Target: condition.Key}, false, false)
		menus := []historyview.MenuItem{f.item(f.tr("复制条件"), "clipboard.copy", historyMenuInput{Kind: "condition", Target: condition.Key}, false, false), f.item(f.tr("移除此条件"), "history.condition.remove", historyMenuInput{Target: condition.Key}, false, false)}
		if target := condition.Reference(); target != "" {
			// References are the page scope, shown by the sidebar, not a condition.
			if refs == nil {
				refs = s.referenceLookup()
			}
			kind := "commit"
			if ref, ok := refs.Lookup(target); ok {
				kind = ref.Kind
			}
			items := []historyview.MenuItem{f.item(f.tr("定位"), "history.locate", historyMenuInput{Target: target}, false, false)}
			items = append(items, historyMenuValues(a.navigationReferenceMenu(f.plan, sideRow{Kind: kind, Target: target, Label: refname.Label(target)}))...)
			items = append(append(items, historyview.MenuItem{Separator: true}), menus...)
			v.ScopeMenu = append(v.ScopeMenu, historyview.MenuItem{Label: condition.Label, Children: items})
			continue
		}
		click := f.control(condition.Label, "search", "search.input", historyMenuInput{Target: condition.Key}, false, false)
		v.Conditions = append(v.Conditions, historyview.Condition{IsPath: condition.Key == "path", Key: click.Key, Label: condition.Label, Accessible: condition.Label, Tooltip: condition.Label, Icon: "search", Remove: remove, Alternative: strings.HasPrefix(condition.Key, "filter:"), Applied: condition.Key == "text" && !v.LocateMode && !v.LocalSearch && p.timeline.Criteria().Kind == p.timeline.Draft().Kind() && p.timeline.Criteria().Text == v.Query.Value && p.timeline.Criteria().Regexp == p.timeline.Draft().Regexp(), Menu: menus})
	}
	if len(v.Conditions) > 0 {
		v.ClearConditions = f.control(f.tr("全部清除"), "", "history.filters.clear", historyMenuInput{}, false, false)
		v.ClearConditions.Tooltip = f.tr("清除全部过滤条件，保留历史范围")
	}
	for _, field := range []struct{ name, value, label string }{{"path", p.timeline.Draft().Filter().Path, "清除路径过滤"}, {"since", p.timeline.Draft().Filter().Since, "清除起始日期"}, {"until", p.timeline.Draft().Filter().Until, "清除结束日期"}, {"search-records", p.searchPanel.Filter(), "清除搜索记录过滤"}} {
		if field.value != "" {
			v.ClearFields = append(v.ClearFields, historyview.NamedControl{Name: field.name, Control: f.control(f.tr(field.label), "close", "search.input", historyMenuInput{Target: field.name, Query: cmdexec.Text("")}, false, false)})
		}
	}
	records := slices.Clone(a.prefs.Searches[recordKey(p.repo)])
	for _, starred := range []bool{true, false} {
		for _, record := range records {
			detail := record.Where(localeText([]string{c.Locale()}))
			if record.Starred != starred || !strings.Contains(strings.ToLower(f.tr(gitread.SearchKindLabel(record.Query.Kind))+" "+record.Query.Kind+" "+record.Query.SearchLabel()+" "+detail), strings.ToLower(p.searchPanel.Filter())) {
				continue
			}
			mode, label := "star", "收藏搜索"
			if record.Starred {
				mode, label = "unstar", "取消收藏搜索"
			}
			v.RecordsList = append(v.RecordsList, historyview.Record{Key: record.ID, Title: f.tr(gitread.SearchKindLabel(record.Query.Kind)) + " · " + record.Query.SearchLabel(), Detail: detail, Tooltip: detail, Replay: f.control(f.tr("执行搜索：")+record.Query.SearchLabel(), "", "search.replay", historyMenuInput{Target: record.ID}, false, false), Star: f.control(f.tr(label), "star", "search.record.manage", historyMenuInput{Target: record.ID, Mode: mode}, false, record.Starred), Delete: f.control(f.tr("删除搜索记录"), "trash", "search.record.manage", historyMenuInput{Target: record.ID, Mode: "delete"}, false, false)})
		}
	}
	count := 0
	for _, record := range records {
		if !record.Starred {
			count++
		}
	}
	v.RecordsClear = f.control(fmt.Sprintf("%s (%d)", f.tr("清除未收藏记录"), count), "", "search.record.manage", historyMenuInput{Mode: "clear-recent"}, count == 0, false)
}
func (a *App) historyBadgeValues(c *ui.Context, values []refname.Badge) []historyview.Badge {
	out := make([]historyview.Badge, 0, len(values))
	for _, badge := range values {
		kind := badge.Kind
		if badge.Upstream != "" {
			kind = "tracking"
		}
		background, color := a.colors.Badge(kind, c.Theme().Dark)
		out = append(out, historyview.Badge{Key: badge.Key(), Label: badge.Text(), Icon: map[string]string{"tag": "tag", "branch": "branch", "remote": "remote"}[kind], Tooltip: badgeDescription(badge, c.Locale()), Background: background, Color: color})
	}
	return out
}
