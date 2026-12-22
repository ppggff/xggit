package historyui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"

	"time"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

type hoverState struct {
	identity        string
	since, away     time.Time
	open, dismissed bool
	x, y            float32
}

func (p *pane) hover(c *ui.Context, anchor ui.Element, row historyview.Row, badges []historyview.Badge) {
	message := len(badges) == 0
	identity := row.Key + row.MessageTooltip
	for _, badge := range badges {
		identity += badge.Key + badge.Tooltip
	}
	state := ui.Local(anchor, "history-hover", func() hoverState { return hoverState{} })
	if !p.values.HoverAllowed {
		state.identity = identity
		state.since, state.away = time.Time{}, time.Time{}
		state.open, state.dismissed = false, false
		state.x, state.y = 0, 0
		return
	}
	if state.identity != identity {
		state.identity = identity
		state.since, state.away = time.Time{}, time.Time{}
		state.open, state.dismissed = false, false
		state.x, state.y = 0, 0
	}
	now := c.Now()
	px, py, over := anchor.PointerPosition()
	if !message {
		over = anchor.Hovered()
	}
	if over {
		state.away = time.Time{}
		if state.since.IsZero() {
			state.since = now
		}
		if !state.open && !state.dismissed {
			state.x, state.y = anchor.LocalToWindow(px, py)
			delay := 600 * time.Millisecond
			if now.Sub(p.hoverSeen) < 400*time.Millisecond {
				delay = 150 * time.Millisecond
			}
			if wait := delay - now.Sub(state.since); wait > 0 {
				c.After(wait)
			} else {
				state.open = true
				p.hoverOwner = identity
			}
		}
	} else if !state.open {
		state.since = time.Time{}
		state.dismissed = false
	}
	if state.open && p.hoverOwner != identity {
		// Another row took over within the grace period.
		state.open, state.since = false, time.Time{}
	}
	if !state.open {
		return
	}
	p.hoverSeen = now
	w, h := c.Size()
	width := min(float32(460), max(float32(120), w-24))
	height := float32(460)
	label := p.frame.Text("提交信息浮层")
	if !message {
		label = p.frame.Text("引用详情浮层")
		width = min(float32(960), max(float32(120), w-24))
		height = 100
		for _, badge := range badges {
			_, n := c.MeasureText(width-28, ui.Span{Text: badge.Tooltip, Size: 11})
			height += n + 5
		}
	} else {
		subject, body := splitMessage(row.MessageTooltip)
		_, title := c.MeasureText(width-24, ui.Span{Text: subject, Size: 13, Weight: 600})
		height = title + cardFooterHeight + 22
		if row.Committer != "" && row.Committer != row.Author {
			height += 20
		}
		if body != "" {
			_, n := c.MeasureText(width-24, ui.Span{Text: body, Size: 12})
			height += n + 6
		}
		height = min(height, 460)
	}
	height = min(height, max(float32(80), h-24))
	x, y := state.x+12, state.y+12
	above := state.y - height - 12
	if message {
		// Stay below the row and in line with its title.
		left, top := anchor.LocalToWindow(0, 0)
		x, y = left, top+anchor.Bounds().H+4
		above = top - height - 4
	}
	x = max(float32(12), min(x, w-width-12))
	if y+height > h-12 {
		y = above
	}
	y = max(float32(12), min(y, h-height-12))
	ui.Overlay(c, func() {
		panel := ui.Column(c).Absolute().Left(x).Top(y).Size(width, height).Padding(10, 14).Gap(8).Role(ui.RolePopup).Label(label).OnClick(func() {}).Radius(6).Background(c.Theme().Surface).TextColor(c.Theme().Text).Border(1, c.Theme().Border).Shadow(0, 3, 12, 0, ui.RGBA(0, 0, 0, .25))
		keyboard := false
		panel.Children(func() {
			if message {
				panel.Padding(0).Gap(0)
				keyboard = p.messageCard(c, row)
			} else {
				ui.Text(c, p.frame.Text("此提交的引用")).Bold()
				paired := false
				ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Selectable().Label(p.frame.Text("引用列表")).Children(func() {
					ui.Column(c).FillWidth().AlignSelf(ui.Start).Shrink(0).Gap(5).Children(func() {
						for _, badge := range badges {
							paired = paired || strings.Contains(badge.Label, "⇄")
							for _, line := range strings.Split(badge.Tooltip, "\n") {
								ui.Text(c, line).FontSize(11).FillWidth()
							}
						}
					})
				})
				if paired {
					ui.Text(c, p.frame.Text("⇄ 本地分支与上游指向同一提交，已合并显示")).FontSize(10).FillWidth().TextColor(c.Theme().TextMuted)
				}
			}
		})
		if over || panel.Hovered() || keyboard {
			state.away = time.Time{}
		} else {
			if state.away.IsZero() {
				state.away = now
			}
			if wait := 300*time.Millisecond - now.Sub(state.away); wait > 0 {
				c.After(wait)
			} else {
				state.open = false
			}
		}
		if panel.OverlayShortcut(0, ui.KeyEscape) || panel.PressedOutside() {
			state.open = false
			state.dismissed = true
		}
		if !state.open {
			state.since = time.Time{}
			c.After(0)
		}
	})
}

const cardFooterHeight float32 = 31

func splitMessage(message string) (subject, body string) {
	subject, body, _ = strings.Cut(strings.TrimSpace(message), "\n")
	return strings.TrimSpace(subject), strings.TrimSpace(body)
}

// messageCard draws the title and body first, then one line about the commit.
func (p *pane) messageCard(c *ui.Context, row historyview.Row) (keyboard bool) {
	t := p.frame.Text
	copyButton := func(kind, icon, label string) {
		button := ui.ButtonBase(c.Key(kind)).Role(ui.RoleButton).Label(t(label)).Size(26, 24).Shrink(0).Radius(3).Tooltip(t(label))
		if button.Hovered() || button.FocusVisible() {
			button.Background(c.Theme().SurfaceHover)
		}
		button.Children(func() { p.icon(c, icon).Size(14, 14) })
		if button.Clicked() {
			p.action(p.values, historyview.Copy, "", kind, "", row.OID, "button", false)
		}
		keyboard = keyboard || button.FocusVisible()
	}
	subject, body := splitMessage(row.MessageTooltip)
	ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Selectable().Label(t("提交信息正文")).Children(func() {
		ui.Column(c).FillWidth().Padding(10, 12).Gap(6).Children(func() {
			ui.Text(c, subject).Bold().FontSize(13).FillWidth()
			if body != "" {
				ui.Text(c, body).FillWidth().FontSize(12)
			}
			if row.Committer != "" && row.Committer != row.Author {
				ui.Text(c, t("提交者")+" "+row.Committer).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").FillWidth().Tooltip(row.AuthorTooltip)
			}
		})
	})
	ui.Box(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border)
	ui.Row(c).FillWidth().Height(cardFooterHeight-1).Shrink(0).Padding(0, 8, 0, 12).Gap(7).AlignItems(ui.Center).Children(func() {
		p.frame.Style().Avatars.Draw(c, row.Author, row.AuthorEmail, cardAvatarSize)
		ui.Text(c, row.Author).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(row.AuthorTooltip)
		ui.Text(c, row.CardDate).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(row.DateTooltip)
		ui.Box(c).Grow(1)
		ui.Text(c, row.Hash).Font("monospace").FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0).Tooltip(row.OID)
		copyButton("hash", "hash", "复制提交号")
		copyButton("message", "copy", "复制提交信息")
	})
	return keyboard
}
func (p *pane) badges(c *ui.Context, row historyview.Row, title string, width float32) {
	if len(row.Badges) == 0 {
		return
	}
	subject, _ := c.MeasureText(0, ui.Span{Text: title, Size: c.Theme().FontSize})
	budget := max(float32(0), width-min(subject+12, width*.63))
	used := float32(0)
	shown := []int{}
	widths := map[int]float32{}
	// Keep HEAD and the first branch in place. Give tags a turn before
	// spending the remaining width on additional branch aliases.
	order := make([]int, 0, len(row.Badges))
	branch := -1
	for i, b := range row.Badges {
		if strings.HasPrefix(b.Label, "HEAD") || b.Icon == "tag" {
			order = append(order, i)
		} else if branch < 0 {
			branch = i
			order = append(order, i)
		}
	}
	for i, b := range row.Badges {
		if i != branch && b.Icon != "tag" && !strings.HasPrefix(b.Label, "HEAD") {
			order = append(order, i)
		}
	}
	for _, i := range order {
		badge := row.Badges[i]
		label := badge.Label
		if badge.Icon == "tag" {
			label = strings.TrimPrefix(label, "tag: ")
		}
		w, _ := c.MeasureText(0, ui.Span{Text: label, Size: 10})
		w += 10
		if badge.Icon != "" {
			w += 14
		}
		gap := float32(0)
		if len(shown) > 0 {
			gap = 5
		}
		reserve := float32(0)
		remaining := len(row.Badges) - len(shown) - 1
		if remaining > 0 {
			n, _ := c.MeasureText(0, ui.Span{Text: fmt.Sprintf("+%d", remaining), Size: 10})
			reserve = 11 + n
		}
		if row.Head && strings.HasPrefix(badge.Label, "HEAD") {
			w = min(w, max(float32(42), budget-reserve))
		}
		if used+gap+w+reserve <= budget || row.Head && strings.HasPrefix(badge.Label, "HEAD") {
			widths[i] = w
			shown = append(shown, i)
			used += gap + w
		}
	}
	for _, index := range shown {
		badge := row.Badges[index]
		if badge.Matched {
			badge.Color = p.frame.Style().Highlight
			badge.Background = p.frame.Style().HighlightBackground
		}
		anchor := ui.Row(c.Key(row.Key+":"+badge.Key)).Label(badge.Label).Width(widths[index]).Shrink(0).Padding(1, 4).Gap(3).AlignItems(ui.Center).Radius(2).Background(badge.Background).Border(1, badge.Background).Description(badge.Tooltip).Menu(func(m *ui.Menu) { p.referenceMenu(m, row.OID, badge.Key) })
		anchor.Children(func() {
			label := badge.Label
			if badge.Icon != "" {
				p.icon(c, badge.Icon).Size(11, 11).TextColor(badge.Color).PassThrough()
				if badge.Icon == "tag" {
					label = strings.TrimPrefix(label, "tag: ")
				}
			}
			ui.Text(c, label).FontSize(10).SingleLine().MinWidth(0).Shrink(1).Ellipsis("…").TextColor(badge.Color).PassThrough()
		})
		p.hover(c, anchor, row, []historyview.Badge{badge})
	}
	if hidden := len(row.Badges) - len(shown); hidden > 0 {
		anchor := ui.Text(c.Key(row.Key+":refs"), fmt.Sprintf("+%d", hidden)).FontSize(10).Padding(1, 3).Shrink(0).TextColor(c.Theme().TextMuted).Description(p.frame.Text("查看此提交的全部引用")).Menu(func(m *ui.Menu) { p.referenceMenu(m, row.OID, "") })
		p.hover(c, anchor, row, row.Badges)
	}
}
func (p *pane) referenceMenu(menu *ui.Menu, row, reference string) {
	p.nativeMenu(menu, historycommand.MenuRequest{Row: row, Column: "reference", Reference: reference}, false)
}
