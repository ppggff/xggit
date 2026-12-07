package collaborationui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
)

func renderWorkingCommentHistory(c *ui.Context, m Model) []Action {
	r := commentRenderer{model: m}
	ui.Scroll(c.Key("working-history-list")).FillWidth().MaxHeight(224).MinHeight(0).Padding(4, 0).Children(func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, m.Text("此工作区 · 所有范围")).FontSize(11).TextColor(c.Theme().TextMuted)
			if m.HistoryPending > 0 {
				ui.Text(c, fmt.Sprintf(m.Text("%d 个话题待核对"), m.HistoryPending)).FontSize(11).TextColor(c.Theme().TextMuted)
			}
			if m.HistoryCount == 0 && m.HistoryPending == 0 {
				ui.Text(c, m.Text("暂无历史评论")).FontSize(11).TextColor(c.Theme().TextMuted)
			}
			for _, thread := range m.History {
				item := c.Key(thread.ID)
				ui.Column(item).FillWidth().MinWidth(0).Padding(5, 8).Border(1, c.Theme().Border).Radius(3).Gap(3).Children(func() {
					ui.Row(item).FillWidth().MinWidth(0).Gap(4).Children(func() {
						if ui.ButtonBase(item.Key("open")).Role(ui.RoleButton).Label(thread.Title).Grow(1).MinWidth(0).Children(func() {
							ui.Text(item, thread.Title).SingleLine().Ellipsis("…").FillWidth()
						}).Clicked() {
							r.emit("collaboration.view", Input{Kind: "history-thread", Target: thread.ID})
						}
						if !thread.Confirm {
							iconButton(item, "history-actions", m.Text("历史话题操作"), "more", true).Menu(func(menu *ui.Menu) {
								if menu.Item(m.Text("删除历史话题")).Disabled(!thread.DeleteAllowed).Chosen() {
									r.emit("collaboration.view", Input{Kind: "history-confirm", Target: thread.ID})
								}
							})
						}
					})
					ui.Text(item, thread.Location).FillWidth().FontSize(11).TextColor(c.Theme().TextMuted)
					ui.Text(item, thread.Reason+" · "+fmt.Sprintf(m.Text("%d 条回复"), thread.Replies)).FillWidth().FontSize(11).TextColor(c.Theme().TextMuted)
					if thread.Open {
						renderHistoricalReplies(item, m, thread.Comments)
					}
					if !thread.DeleteAllowed {
						ui.Text(item, m.Text("存在未提交草稿")).FontSize(11).TextColor(c.Theme().TextMuted)
					}
					if thread.Confirm {
						ui.Text(item, fmt.Sprintf(m.Text("删除这条话题和 %d 条回复？"), thread.Replies)).FillWidth()
						ui.Row(item).Gap(6).Children(func() {
							if ui.Button(item.Key("cancel"), m.Text("取消")).Clicked() {
								r.emit("collaboration.view", Input{Kind: "history-cancel"})
							}
							if ui.Button(item.Key("confirm"), m.Text("确认删除")).Disabled(!thread.DeleteAllowed).Clicked() {
								r.emit("thread.delete", Input{Target: thread.ID, ExpectedRevision: thread.Revision})
							}
						})
					}
				})
			}
		})
	})
	return r.actions
}

func renderHistoricalReplies(c *ui.Context, m Model, comments []collaboration.Comment) {
	byID, children := commentTree(comments)
	visited := map[string]bool{}
	var draw func(collaboration.Comment, int)
	draw = func(co collaboration.Comment, depth int) {
		if visited[co.ID] {
			return
		}
		visited[co.ID] = true
		body := co.Body
		if co.Retracted {
			body = m.Text("评论已撤回")
		}
		ui.Row(c.Key(co.ID)).FillWidth().Padding(0, 0, 0, float32(min(depth, 4)*12)).Children(func() {
			ui.Text(c, m.CommentAuthor(co)+" · "+body).FillWidth().Selectable()
		})
		for _, id := range children[co.ID] {
			draw(byID[id], depth+1)
		}
	}
	for _, co := range comments {
		if _, ok := byID[co.Parent]; !ok {
			draw(co, 0)
		}
	}
	for _, co := range comments {
		draw(co, 0)
	}
}
