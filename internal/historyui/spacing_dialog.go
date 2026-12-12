package historyui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

func (p *pane) spacingDialog(c *ui.Context) {
	if p.spacingScope == "" {
		return
	}
	c = c.Key(p.spacingScope)
	open := true
	ui.Modal(c, &open, func() {
		width, _ := c.Size()
		ui.Column(c).Width(min(float32(320), max(float32(180), width-40))).Gap(8).Children(func() {
			ui.Text(c, p.frame.Text("自定义间距")).FontSize(15).Bold()
			input := ui.TextInput(c.Key("spacing"), &p.spacingText).FillWidth().Label(p.frame.Text("间距（点）"))
			if p.spacingFocus {
				input.Focus()
				p.spacingFocus = false
			}
			if input.Changed() {
				p.spacingError = ""
			}
			hint := p.frame.Text("请输入 16–48 点的整数")
			color := c.Theme().TextMuted
			if p.spacingError != "" {
				hint, color = p.spacingError, c.Theme().Danger
				input.Border(1, color)
			}
			ui.Text(c, hint).FillWidth().SingleLine().Ellipsis("…").Tooltip(hint).TextColor(color)
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c.Key("cancel"), p.frame.Text("取消")).Clicked() {
					open = false
				}
				if ui.PrimaryButton(c.Key("apply"), p.frame.Text("应用")).MinWidth(56).Clicked() || input.Submitted() {
					result := p.spacingCommands.Choose(historycommand.MenuChoice{Scope: p.spacingScope, Key: historyview.GraphSpacingInputKey, Value: p.spacingText, Reading: p.reading(), GraphViewport: p.graphViewport})
					if result.RequestID == "" {
						p.spacingError = result.Error
					} else {
						p.report.MenuExecuted, p.report.MenuResult = true, result
						open = false
					}
				}
			})
		})
	})
	if !open {
		p.spacingScope, p.spacingText, p.spacingError, p.spacingFocus = "", "", "", false
		p.spacingCommands = historycommand.Client{}
	}
}
