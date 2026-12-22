package historyui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"xggit/internal/historyview"
	"xggit/internal/viewui"
)

const (
	authorAvatarSize float32 = 14
	cardAvatarSize   float32 = 18
	// A subject column narrower than this keeps only the match label.
	matchExcerptMinWidth float32 = 400
	matchTitleShare      float32 = .4
	matchTitleMinWidth   float32 = 200
)

// matchDetail explains a match outside the visible title.
type matchDetail struct {
	label, text, tooltip string
	matches              []historyview.TextRange
	message              bool
}

func (p *pane) matchDetails(v historyview.Values, row historyview.Row, width float32) []matchDetail {
	t := p.frame.Text
	var details []matchDetail
	if row.BodyMatch && row.FindPreview != "" {
		details = append(details, matchDetail{label: t("正文"), text: row.FindPreview, matches: row.FindPreviewMatches, message: true})
	}
	if len(row.CommitterMatches) > 0 {
		details = append(details, matchDetail{label: t("提交者"), text: row.Committer, tooltip: row.AuthorTooltip, matches: row.CommitterMatches})
	}
	if width < 700 && len(row.AuthorMatches) > 0 {
		details = append(details, matchDetail{label: t("作者"), text: row.Author, tooltip: row.AuthorTooltip, matches: row.AuthorMatches})
	}
	if width < 900 && len(row.HashMatches) > 0 {
		details = append(details, matchDetail{label: "ID", text: row.Hash, tooltip: row.OID, matches: row.HashMatches})
	}
	if row.IndirectMatch {
		details = append(details, matchDetail{label: v.LocateHint, tooltip: row.AuthorTooltip})
	}
	return details
}

func (p *pane) subjectCell(c *ui.Context, v historyview.Values, row historyview.Row, width, opacity float32, meta ui.Color) {
	style := p.frame.Style()
	line := ui.Row(c).Height(max(18, style.FontSize+4)).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center)
	cellWidth := line.Bounds().W
	if cellWidth <= 0 {
		cellWidth = max(100, width-350)
	}
	details := p.matchDetails(v, row, width)
	excerpt := len(details) > 0 && details[0].text != "" && cellWidth >= matchExcerptMinWidth
	line.Children(func() {
		if row.OID == v.FindTarget {
			// The mark uses the cell inset, so the title never moves.
			ui.Box(c.Key("current-match")).Absolute().Left(-6).Top((line.Bounds().H - 14) / 2).Width(3).Height(14).Radius(1).Background(c.Theme().Focus).PassThrough()
		}
		title := ui.Row(c.Key("title")).Opacity(opacity).MinWidth(0).Gap(5).AlignItems(ui.Center)
		titleWidth := cellWidth
		if excerpt {
			titleWidth = max(matchTitleMinWidth, cellWidth*matchTitleShare)
			title.Width(titleWidth).Shrink(0)
		} else {
			for _, detail := range details {
				w, _ := c.MeasureText(0, ui.Span{Text: detail.label, Size: 10})
				titleWidth -= w + 16
			}
			title.Grow(1).Shrink(1)
		}
		title.Children(func() { p.subjectTitle(c, v, row, titleWidth, meta) })
		for i, detail := range details {
			p.matchLabel(c, row, detail)
			if i == 0 && excerpt {
				text := ui.RichText(c.Key("match-text"), historySpans(detail.text, detail.matches, style.HighlightBackground, style.Highlight)...).FontSize(11).TextColor(meta).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1)
				if detail.message {
					text.Description(p.frame.Text("正文命中")).PassThrough()
				} else {
					text.Tooltip(detail.tooltip)
				}
			}
		}
	})
}

func (p *pane) subjectTitle(c *ui.Context, v historyview.Values, row historyview.Row, width float32, meta ui.Color) {
	style := p.frame.Style()
	side := ""
	if row.OID != "" && row.OID == v.ComparisonOld {
		side = v.OldLabel
	} else if row.OID != "" && row.OID == v.ComparisonNew {
		side = v.NewLabel
	}
	if row.OID != "" && row.OID == v.HiddenOwner {
		side = p.frame.Text("含当前选择")
	}
	if side == "" && row.ComparisonSide != "" {
		ui.Text(c, row.ComparisonSide).FontSize(10).TextColor(meta).Width(40).SingleLine().Shrink(0).PassThrough()
		width -= 45
	}
	if side != "" {
		tag := ui.Text(c, side).Bold().FontSize(10).Padding(1, 4).Radius(3).Border(1, c.Theme().Border).Shrink(0).PassThrough()
		w, _ := c.MeasureText(0, ui.Span{Text: side, Size: 10, Weight: 600})
		if v.ComparisonOpen {
			pad := max(0, 30-w)
			tag.Margin(0, pad, 0, 0)
			width -= pad
		}
		width -= w + 15
	}
	title, matches := row.Subject, row.SubjectMatches
	if len(matches) > 0 && matches[0].Start > 0 {
		m := matches[0]
		if w, _ := c.MeasureText(0, ui.Span{Text: title[:m.End], Size: style.FontSize}); w > width-24 {
			title = "…" + title[m.Start:]
			matches = []historyview.TextRange{{Start: len("…"), End: len("…") + m.End - m.Start}}
		}
	}
	anchor := ui.RichText(c, historySpans(title, matches, style.HighlightBackground, style.Highlight)...).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Description(row.MessageTooltip + "\n" + row.Author + " · " + row.OID)
	anchor.PassThrough()
	p.hover(c, anchor, row, nil)
	p.badges(c, row, title, width)
	ui.Box(c).Grow(1)
}

func (p *pane) matchLabel(c *ui.Context, row historyview.Row, detail matchDetail) {
	style := p.frame.Style()
	if !detail.message {
		ui.Text(c.Key("match:"+detail.label), detail.label).FontSize(10).TextColor(style.Highlight).Background(style.HighlightBackground).Padding(1, 4).Radius(3).SingleLine().Shrink(0).Tooltip(detail.tooltip)
		return
	}
	button := ui.ButtonBase(c.Key("match-message")).Role(ui.RoleButton).Label(p.frame.Text("查看正文命中")).Tooltip(p.frame.Text("查看正文命中")).Padding(1, 4).Radius(3).Shrink(0).Background(style.HighlightBackground)
	type popup struct {
		oid  string
		open bool
	}
	state := ui.Local(button, "match-popup", func() popup { return popup{} })
	if state.oid != row.OID {
		*state = popup{oid: row.OID}
	}
	if button.Clicked() {
		state.open = !state.open
	}
	if state.open || button.FocusVisible() {
		button.Border(1, style.Highlight)
	} else {
		button.Border(1, style.HighlightBackground)
	}
	button.Children(func() {
		ui.Text(c, detail.label).FontSize(10).TextColor(style.Highlight).SingleLine().PassThrough()
	})
	if !state.open {
		return
	}
	w, h := c.Size()
	ui.Popover(c, button, &state.open, func() {
		matches := p.frame.MessageMatches(row)
		ui.Column(c).Width(min(float32(500), max(float32(120), w-24))).Padding(4, 4, 8, 10).Gap(4).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprintf(p.frame.Text("提交正文 · 命中 %d 处"), len(matches))).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().MinWidth(0).Grow(1)
				close := ui.ButtonBase(c.Key("close")).Role(ui.RoleButton).Label(p.frame.Text("关闭")).Tooltip(p.frame.Text("关闭")).Size(26, 24).Radius(3)
				if close.Hovered() || close.FocusVisible() {
					close.Background(c.Theme().SurfaceHover)
				}
				close.Children(func() { p.icon(c, "close").Size(13, 13) })
				if close.Clicked() {
					state.open = false
				}
			})
			ui.Scroll(c).FillWidth().MaxHeight(min(float32(320), h/2)).Selectable().Label(p.frame.Text("正文命中内容")).Children(func() {
				p.messageText(c, row, matches)
			})
		})
	}).Label(p.frame.Text("正文命中"))
}

func (p *pane) messageText(c *ui.Context, row historyview.Row, matches []historyview.TextRange) ui.Element {
	style := p.frame.Style()
	ranges := make([]viewui.TextRange, len(matches))
	for i, match := range matches {
		ranges[i] = viewui.TextRange(match)
	}
	return ui.RichText(c, viewui.HighlightedSpans(row.MessageTooltip, ranges, style.HighlightBackground, style.Highlight)...).FillWidth().FontSize(12)
}
