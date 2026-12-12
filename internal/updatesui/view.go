// Package updatesui owns native update widgets and reports finite semantic
// intents. It never receives an updater, candidate or executable request.
package updatesui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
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
func (r *Runtime) link(c *ui.Context, link updatesview.Link) {
	if link.Key != "" && ui.Link(c.Key(link.Key), link.Label, "").TextColor(r.frame.Values().LinkText).Underline().Clicked() {
		r.emit(link.Kind, link.Key, "link")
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
		width, title := v.Width, v.Title
		if width == 0 {
			width = 670
		}
		if title == "" {
			title = frame.Text("版本与更新")
		}
		ui.Column(c).Width(min(width, max(float32(260), w-40))).MaxHeight(max(float32(200), h-40)).Gap(12).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, title).FontSize(18).Bold().Grow(1)
				if ui.Button(c.Key(v.Scene+":close"), "×").Size(26, 24).Label(frame.Text("关闭")).Tooltip(frame.Text("关闭")).Clicked() {
					r.emit(updatesview.Close, "", "button")
				}
			})
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, v.Version).FontSize(14).Bold()
				if v.BuildLabel != "" {
					ui.Text(c, v.BuildLabel).FontSize(12).TextColor(c.Theme().TextMuted)
				}
			})
			if v.Project.Key != "" || v.Releases.Key != "" {
				ui.Row(c).FillWidth().Gap(16).Wrap().Children(func() { r.link(c, v.Project); r.link(c, v.Releases) })
			}
			if v.Feed != "" {
				ui.Text(c, v.Feed).FillWidth().SingleLine().Ellipsis("…").FontSize(11).TextColor(c.Theme().TextMuted)
			}
			r.lines(c, updatesview.Status)
			if strings.TrimSpace(v.Notes) != "" || v.NotesNotice != "" {
				if v.NotesTitle != "" {
					ui.Text(c, v.NotesTitle).Bold()
				}
				ui.Scroll(c.Key(v.NotesRevision)).Label(frame.Text("更新说明")).FillWidth().
					MaxHeight(min(float32(220), max(float32(80), h/3))).KeepScrollbars(true).
					Border(1, c.Theme().Border).Radius(c.Theme().Radius).Padding(10, 14, 10, 12).Children(func() {
					// Notes are read-only feed data. Use the native renderer without
					// loading images, executing HTML, or launching link destinations.
					markdown.View(c, v.Notes, &markdown.Options{WrapCode: true, OnLink: func(string) {}}).FillWidth()
					if v.NotesNotice != "" {
						ui.Text(c, v.NotesNotice).FillWidth().FontSize(11).TextColor(c.Theme().TextMuted)
					}
				})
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
			if v.Check.Key != "" || v.Primary.Key != "" {
				ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() { r.button(c, v.Check); r.button(c, v.Primary) })
			}
		})
	})
	if v.Open && !open {
		r.emit(updatesview.Close, "", "internal")
	}
	actions := r.actions
	r.actions = nil
	return actions
}
