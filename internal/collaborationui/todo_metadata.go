package collaborationui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
)

func todoColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{ID: "done", Width: 50, Align: ui.Center, Fixed: true},
		{ID: "title", MinWidth: 134, Fixed: true},
		{ID: "tag", Width: 94, Fixed: true},
		{ID: "updated", Width: 105, Fixed: true},
		{ID: "creator", Width: 84, Fixed: true},
	}
}

func todoMetadataCell(c *ui.Context, m Model, e collaboration.Entry, column int, highlighted ...ui.Span) {
	var label, tooltip string
	switch column {
	case 2:
		label = m.Text(e.Tag)
	case 3:
		var updated string
		label, updated = todoDate(e.LastActivity, m.TodayMillis)
		_, created := todoDate(e.Created, m.TodayMillis)

		tooltip = m.Text("创建时间") + " · " + created + "\n" + m.Text("最近更新") + " · " + updated
	case 4:
		label = e.CreatedBy
		tooltip = m.Text("创建者") + " · " + e.CreatedBy
		if e.LastReplyBy != "" {
			label = "↩ " + e.LastReplyBy
			tooltip += "\n" + m.Text("最后回复者") + " · " + e.LastReplyBy
		}
	}
	if label == "" {
		label = "—"
	}
	if tooltip == "" {
		tooltip = label
	}

	if len(highlighted) == 0 {
		highlighted = []ui.Span{{Text: label}}
	}
	ui.RichText(c, highlighted...).FontSize(11).TextColor(c.Theme().TextMuted).
		SingleLine().Ellipsis("…").MinWidth(0).Tooltip(tooltip).PassThrough()
}

func todoDate(unixMillis, todayMillis int64) (string, string) {
	if unixMillis == 0 {
		return "", ""
	}
	stamp := time.UnixMilli(unixMillis)
	now := time.UnixMilli(todayMillis)
	format := "2006-01-02"
	if stamp.Year() == now.Year() {
		format = "01-02 15:04"
		if stamp.YearDay() == now.YearDay() {
			format = "15:04"
		}
	}
	return stamp.Format(format), stamp.Format("2006-01-02 15:04:05 -07:00")
}

func entryNumber(c *ui.Context, m Model, e collaboration.Entry, highlighted ...ui.Span) (Action, bool) {
	if e.Kind == "comment" {
		return numberButton(c, m, e.PublicNumber, "话题", "thread-number", strings.TrimPrefix(e.ID, "thread:"), false, highlighted...)
	}
	return numberButton(c, m, e.PublicNumber, "Todo", "todo-number", e.ID, false, highlighted...)
}

// todoNumberWidth keeps every title at one start, whatever its number length.
func todoNumberWidth(c *ui.Context, rows []collaboration.Entry) float32 {
	widest := uint64(0)
	for _, row := range rows {
		widest = max(widest, row.PublicNumber)
	}
	if widest == 0 {
		return 0
	}
	width, _ := c.MeasureText(0, ui.Span{Text: "#" + strings.Repeat("0", len(fmt.Sprint(widest))), Size: 11})
	return float32(int(width)+1) + 6
}

func numberButton(c *ui.Context, m Model, number uint64, label, kind, id string, showKind bool, highlighted ...ui.Span) (Action, bool) {
	if number == 0 {
		return Action{}, false
	}
	value := fmt.Sprintf("#%d", number)
	title := fmt.Sprintf(m.Text("复制%s编号 %s"), m.Text(label), value)

	if showKind {
		value = m.Text(label) + " " + value
	}
	if len(highlighted) == 0 {
		highlighted = []ui.Span{{Text: value}}
	}
	button := ui.ButtonBase(c.Key(kind+"/"+id)).Role(ui.RoleButton).Label(title).Tooltip(title).
		Shrink(0).Height(18).Padding(0, 3).AlignItems(ui.Center).Children(func() {
		ui.RichText(c, highlighted...).SingleLine().FontSize(11).TextColor(c.Theme().Focus).PassThrough()
	})
	return Action{ID: "clipboard.copy", Input: Input{Kind: kind, Target: id}}, button.Clicked()
}

func todoSourceLink(c *ui.Context, m Model, a collaboration.Anchor) bool {
	source, lines, tooltip := todoSource(a, m)
	if source == "" {
		return false
	}
	return ui.ButtonBase(c.Key("anchor-link")).Height(18).MinWidth(0).Shrink(1).Clip().
		Role(ui.RoleButton).Label(m.Text("跳转原位置")).Tooltip(tooltip).Padding(0, 4).Gap(6).Justify(ui.Start).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "↗ "+source).FontSize(11).TextColor(c.Theme().Focus).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
		if a.Path != "" {
			ui.Text(c, a.Path).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).PassThrough()
		}
		if lines != "" {
			ui.Text(c, lines).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Shrink(0)
		}
	}).Clicked()
}

func todoSource(a collaboration.Anchor, m Model) (source, lines, tooltip string) {
	oid := a.OID
	if oid == "" {
		oid = a.New
	}
	switch {
	case a.Kind == "working" || a.Kind == "line" && (a.Worktree != "" || a.Snapshot != ""):
		source, tooltip = m.Text("工作区"), a.Worktree
	case a.Kind == "comparison":
		source = m.Text("比较") + " " + a.Old[:min(9, len(a.Old))] + " → " + a.New[:min(9, len(a.New))]
		tooltip = a.Old + " → " + a.New
	case (a.Kind == "commit" || a.Kind == "line") && oid != "":
		source, tooltip = m.Text("提交")+" "+oid[:min(9, len(oid))], oid
	default:
		return "", "", ""
	}
	if a.Line > 0 {
		side := "新"
		if a.Side == "old" {
			side = "旧"
		}
		lines = fmt.Sprintf("%s L%d", m.Text(side), a.Line)
		if a.EndLine > a.Line {
			lines += fmt.Sprintf("–L%d", a.EndLine)
		}
	}
	parts := []string{source}
	for _, part := range []string{tooltip, a.Path, lines} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return source, lines, strings.Join(parts, "\n")
}
