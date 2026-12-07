// Package updatesui owns native update widgets and reports finite semantic
// intents. It never receives an updater, candidate or executable request.
package updatesui

import (
	"github.com/egoist/mygo/ui"
	"time"
	"xggit/internal/updatesview"
)

type Action struct {
	Kind                      updatesview.ActionKind
	Scene, Token, Key, Source string
}
type Runtime struct {
	frame   updatesview.Snapshot
	actions []Action
}

func New() *Runtime { return &Runtime{} }
func (r *Runtime) emit(kind updatesview.ActionKind, key, source string) {
	v := r.frame.Values()
	r.actions = append(r.actions, Action{Kind: kind, Scene: v.Scene, Token: v.Token, Key: key, Source: source})
}
func (r *Runtime) lines(c *ui.Context, section updatesview.Section) {
	for _, line := range r.frame.Lines() {
		if line.Section != section {
			continue
		}
		text := ui.Text(c, line.Text).FillWidth()
		if line.Danger {
			text.TextColor(c.Theme().Danger)
		} else if line.Muted {
			text.TextColor(c.Theme().TextMuted)
		}
		if line.Bold {
			text.Bold()
		}
		if line.Small {
			text.FontSize(11)
		}
	}
}
func (r *Runtime) button(c *ui.Context, button updatesview.Button) {
	if button.Key == "" {
		return
	}
	v := r.frame.Values()
	key := c.Key(button.Key)
	var b ui.Element
	if button.Primary {
		b = ui.PrimaryButton(key, button.Label)
		if v.PrimaryDecorated {
			color := v.PrimaryBackground
			if b.Hovered() {
				color = v.PrimaryHover
			}
			if b.Pressed() {
				color = v.PrimaryPressed
			}
			b.Background(color).TextColor(v.PrimaryText)
		}
	} else {
		b = ui.Button(key, button.Label)
	}
	if b.Disabled(button.Reason != "").Tooltip(button.Reason).Clicked() {
		r.emit(button.Kind, button.Key, "button")
	}
}
func (r *Runtime) Render(c *ui.Context, frame updatesview.Snapshot) []Action {
	r.frame = frame
	v := frame.Values()
	c = c.Key(v.Scene)
	if v.Busy {
		c.After(100 * time.Millisecond)
	}
	open := v.Open
	ui.Modal(c, &open, func() {
		w, h := c.Size()
		ui.Column(c).Width(min(float32(670), max(float32(260), w-40))).MaxHeight(max(float32(200), h-40)).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, frame.Text("版本与更新")).Bold().Grow(1)
				if ui.Button(c.Key(v.Scene+":close"), frame.Text("关闭")).Clicked() {
					r.emit(updatesview.Close, "", "button")
				}
			})
			ui.Text(c, v.Version).FontSize(13)
			if v.Feed != "" {
				ui.Text(c, v.Feed).FillWidth().SingleLine().Ellipsis("…").FontSize(11).TextColor(c.Theme().TextMuted)
			}
			r.lines(c, updatesview.Status)
			if v.Notes != "" {
				ui.Scroll(c).FillWidth().MaxHeight(220).Children(func() { ui.Text(c, v.Notes).FillWidth().Selectable() })
			}
			if v.ProgressText != "" {
				ui.Text(c, v.ProgressText).FillWidth()
			}
			if v.ShowProgress {
				ui.Progress(c, v.Progress).FillWidth()
			}
			r.button(c, v.Cancel)
			r.lines(c, updatesview.Errors)
			r.lines(c, updatesview.Recovery)
			r.button(c, v.Reveal)
			if v.Reveal.Key != "" {
				ui.Text(c, frame.Text("需要回退时，先退出应用，再运行恢复工具；当前会话会另行保留。")).FontSize(11).FillWidth().TextColor(c.Theme().TextMuted)
			}
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() { r.button(c, v.Check); r.button(c, v.Primary) })
		})
	})
	if v.Open && !open {
		r.emit(updatesview.Close, "", "internal")
	}
	actions := r.actions
	r.actions = nil
	return actions
}
