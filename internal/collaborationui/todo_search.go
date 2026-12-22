package collaborationui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/viewui"
)

func todoSearch(c *ui.Context, m Model, runtime *InputRuntime) []Action {
	var actions []Action
	emit := func(in Input) { actions = append(actions, Action{ID: "collaboration.view", Input: in}) }
	query := m.Query
	key, label, placeholder := "todo-query", m.Text("搜索 Todo 与评论"), m.Text("搜索编号、标题、内容、提交…")
	if m.LocateMode {
		query = m.LocateQuery
		key, label, placeholder = "todo-locate-query", m.Text("定位 Todo 与评论"), m.Text("在当前列表中定位…")
	}
	prefix := m.Text("搜索模式 · ")
	switch viewui.ModeSwitch(c.Key("todo-search-mode"), strings.TrimSuffix(prefix, " · "), []viewui.ModeOption{
		{Key: "filter", Icon: "filter", Tooltip: m.Text("过滤：只显示匹配项"), Accessible: prefix + m.Text("过滤"), Selected: !m.LocateMode},
		{Key: "locate", Icon: "locate", Tooltip: m.Text("定位：列表不变，跳到匹配项"), Accessible: prefix + m.Text("定位"), Selected: m.LocateMode},
	}) {
	case 0:
		emit(Input{Kind: "find-mode", Target: "filter"})
	case 1:
		emit(Input{Kind: "find-mode", Target: "locate"})
	}
	ui.Row(c.Key("search-group")).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Center).Radius(4).Border(1, c.Theme().Border).Children(func() {
		q := viewui.TextInput(c, key, m.Scene, query, viewui.TextDecoration{})
		in := q.Element.Grow(1).MinWidth(0).Label(label).Placeholder(placeholder).Border(0, c.Theme().Border).Radius(0)
		if runtime != nil {
			runtime.search = q.Observation
			runtime.searchValue = query
		}
		update := func(value string) {
			if m.LocateMode {
				emit(Input{Kind: "find-query", Title: value})
			} else {
				emit(Input{Kind: "filter", Title: value, Status: m.Filter})
			}
		}
		if in.Changed() {
			update(q.Value)
		}
		if query != "" && iconButton(c, "clear-query", m.Text("清除搜索"), "close", true).Clicked() {
			update("")
		}
		if m.LocateMode {
			if strings.TrimSpace(query) != "" {
				status := fmt.Sprintf("%d / %d", m.LocateIndex, m.LocateCount)
				if m.LocateIndex == 0 {
					status = fmt.Sprintf(m.Text("%d 处"), m.LocateCount)
				}
				if m.LocateCount == 0 {
					status = m.Text("无匹配")
				}
				ui.Text(c, status).FontSize(10).TextColor(c.Theme().TextMuted).SingleLine().Tooltip(m.Text("在当前状态、类型和分支范围内定位"))
			}
			if iconButton(c, "find-previous", m.Text("上一个命中"), "up", true).Disabled(m.LocateCount == 0).Clicked() {
				emit(Input{Kind: "find-move", Target: "previous"})
			}
			next := iconButton(c, "find-next", m.Text("下一个命中"), "down", true).Disabled(m.LocateCount == 0)
			if next.Clicked() || in.Submitted() && !in.Composing() {
				emit(Input{Kind: "find-move", Target: "next"})
			}
		} else if iconButton(c, "search", m.Text("搜索"), "search", true).Clicked() {
			update(q.Value)
		}
	})
	return actions
}

func todoNumberHighlight(m Model, entry collaboration.Entry, match collaborationview.TodoSearchMatch) []ui.Span {
	if len(match.Number) == 0 {
		return nil
	}
	return viewui.HighlightedSpans(fmt.Sprintf("#%d", entry.PublicNumber), match.Number, m.MatchBackground, m.MatchText)
}
