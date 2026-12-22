// Package activityui owns activity painting, layout and finite UI intents.
package activityui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"time"
	"xggit/internal/activityview"
	"xggit/internal/viewui"
)

type ActionKind uint8

const (
	PanelVisibility ActionKind = iota + 1
	OpenDiagnostics
	CancelJob
	OpenRecent
	ActivateUpdate
)

type Action struct {
	Kind    ActionKind
	Key     string
	Visible bool
}
type Metrics struct {
	NameVisible bool
	Width       float32
	Phase       float64
	Canvas      ui.Rect
	HasClock    bool
}
type Runtime struct {
	frame                       activityview.Snapshot
	actions                     []Action
	nameVisible                 bool
	width                       float32
	last                        time.Time
	phase, workBlend, goldBlend float64
	canvas                      ui.Rect
	particles                   []activityParticle
}

func New() *Runtime { return &Runtime{} }
func (r *Runtime) Metrics() Metrics {
	if r == nil {
		return Metrics{}
	}
	return Metrics{r.nameVisible, r.width, r.phase, r.canvas, !r.last.IsZero()}
}
func (r *Runtime) drain() []Action { v := r.actions; r.actions = nil; return v }
func (r *Runtime) Panel(c *ui.Context, frame activityview.Snapshot) []Action {
	r.frame = frame
	c = c.Key(struct{ Identity, Part string }{frame.Values().Identity, "panel"})
	r.panel(c, frame.Jobs())
	return r.drain()
}
func (r *Runtime) icon(c *ui.Context, name string) ui.Element {
	v := r.frame.Icon(name)
	return ui.Icon(c, v.Image).Size(14, 14).Shrink(0).TextColor(v.Color)
}
func (r *Runtime) iconButton(c *ui.Context, name, label, tip string) ui.Element {
	b := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Tooltip(tip).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() { r.icon(c, "button:"+name) })
	return b
}
func (r *Runtime) Button(c *ui.Context, frame activityview.Snapshot, width float32, keepName bool) []Action {
	r.frame = frame
	c = c.Key(struct{ Identity, Part string }{frame.Values().Identity, "strip"})
	const nameInset = 4
	font, size := frame.Values().Font, frame.Values().FontSize
	if font == "" {
		font = c.Theme().Font
	}
	if size == 0 {
		size = 11
	}
	nameWidth, _ := c.MeasureText(0, ui.Span{Text: "xggit", Font: font, Size: size, Weight: 700})
	nameWidth = float32(math.Ceil(float64(nameWidth))) + 1
	// Name visibility and the particle canvas use the original button width.
	showName := keepName || width >= nameWidth+2*nameInset
	r.nameVisible, r.width = showName, width
	jobs := r.frame.Jobs()
	active, gold := len(jobs) > 0 || r.frame.Values().Update.Busy, r.frame.Values().HasUpdate
	status := r.frame.Text("后台空闲")
	if active {
		status = r.frame.Text("后台任务")
	}
	mark, description := "", ""
	if gold {
		mark, description = "update-arrow", r.frame.Text("有可用更新")
		if r.frame.Values().Update.RestartReady {
			mark, description = "refresh", r.frame.Text("待重启")
		}
		status += " · " + description
	}
	badge := r.frame.Icon(mark)
	b := ui.ButtonBase(c).Role(ui.RoleButton).Label(r.frame.Text("活动与最近浏览")).Description(description).Width(width).MinWidth(0).Shrink(0).Height(max(24, size+8)).Radius(4).Clip().Tooltip(status)
	if b.Hovered() || b.FocusVisible() || r.frame.Values().Open {
		b.Background(c.Theme().SurfaceHover)
	}
	if b.Clicked() {
		r.actions = append(r.actions, Action{Kind: PanelVisibility, Visible: !r.frame.Values().Open})
	}
	motion := r.frame.Values().Motion && !c.Preferences().ReduceMotion
	neutral := c.Theme().TextMuted
	task, update := ui.Hex("#287a73"), ui.Hex("#b77d22")
	if c.Theme().Background.R < 128 {
		task, update = ui.Hex("#8bd7cb"), ui.Hex("#efc56f")
	}
	badgeSurface := c.Theme().Surface.Mix(update, .16)
	if showName {
		b.Children(func() {
			ui.Row(c).Fill().MinWidth(0).Padding(0, nameInset).AlignItems(ui.Center).Children(func() { ui.Text(c, "xggit").Width(nameWidth).Font(font).FontSize(size).Bold().SingleLine().Shrink(0) })
		})
	}
	b.Draw(func(p *ui.Painter, bounds ui.Rect) {
		if bounds.W < 16 {
			return
		}
		r.paint(p, bounds, active, gold, motion, neutral, task, update)
		if gold && badge.Image != nil {
			paintUpdateBadge(p, bounds, showName, nameInset+nameWidth, badge, badgeSurface, update)
		}
	})
	open := r.frame.Values().Open
	ui.Popover(c, b, &open, func() { r.panel(c, jobs) }).Label(r.frame.Text("活动与最近浏览"))
	if !open && r.frame.Values().Open {
		r.actions = append(r.actions, Action{Kind: PanelVisibility, Visible: false})
	}
	return r.drain()
}

// Draw after the full particle field. The badge is part of the existing
// activity button's paint, with no separate layout box or hit target.
func paintUpdateBadge(p *ui.Painter, bounds ui.Rect, showName bool, nameEnd float32, icon activityview.Icon, surface, ink ui.Color) {
	const size = 14
	x := bounds.X + (bounds.W-size)/2
	if showName {
		x = bounds.X + nameEnd + 4
		if x+size+1 > bounds.X+bounds.W {
			p.Fill(ui.Rect{X: bounds.X + bounds.W - 4, Y: bounds.Y + 1, W: 3, H: 3}, ink, 1.5)
			return
		}
	}
	y := bounds.Y + (bounds.H-size)/2
	p.Fill(ui.Rect{X: x, Y: y, W: size, H: size}, surface, 3)
	p.Icon(icon.Image, ui.Rect{X: x + 1, Y: y + 1, W: size - 2, H: size - 2}, ink)
}

func (r *Runtime) panel(c *ui.Context, jobs []activityview.Job) {
	w, h := c.Size()
	ui.Column(c).Width(min(float32(348), max(float32(200), w-24))).MaxHeight(max(float32(120), h-64)).Padding(8).Gap(6).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, r.frame.Text("当前事项")).FontSize(11).TextColor(c.Theme().TextMuted).Grow(1)
			if r.iconButton(c, "diagnostics", r.frame.Text("诊断控制台"), r.frame.Text("诊断控制台")).Clicked() {
				r.actions = append(r.actions, Action{Kind: OpenDiagnostics})
			}
			if r.iconButton(c, "close", r.frame.Text("关闭活动面板"), r.frame.Text("关闭")).Clicked() {
				r.actions = append(r.actions, Action{Kind: PanelVisibility, Visible: false})
			}
		})
		ui.Scroll(c).FillWidth().MaxHeight(max(float32(100), h-120)).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				if len(jobs) == 0 && !r.frame.Values().Update.Busy {
					ui.Row(c).FillWidth().Padding(3, 6).Gap(8).AlignItems(ui.Center).Children(func() {
						r.icon(c, "check").TextColor(c.Theme().TextMuted)
						ui.Text(c, r.frame.Text("后台空闲")).FontSize(12).TextColor(c.Theme().TextMuted)
					})
				}
				for i, j := range jobs {
					if i == 24 {
						ui.Text(c, fmt.Sprintf(r.frame.Text("另有 %d 项任务"), len(jobs)-24)).FontSize(11)
						break
					}
					ui.Row(c.Key(j.Key)).FillWidth().MinWidth(0).Padding(3, 6).Gap(8).AlignItems(ui.Center).Children(func() {
						r.icon(c, j.Icon).Label(r.frame.Text("任务图标") + " · " + j.Title)
						ui.Column(c).Grow(1).MinWidth(0).Children(func() {
							ui.Text(c, j.Title).FontSize(12).FillWidth().SingleLine().Ellipsis("…")
							if j.Context != "" {
								slot := ui.Row(c).FillWidth().MinWidth(0)
								slot.Children(func() {
									ui.Text(c, viewui.MiddleFit(c, j.Context, slot.Bounds().W, 11)).FontSize(11).TextColor(c.Theme().TextMuted).FillWidth().SingleLine().Ellipsis("…").Tooltip(j.Context)
								})
							}
						})
						if j.Action != "" && ui.Button(c.Key("history-action"), j.Action).Height(22).Clicked() {
							r.actions = append(r.actions, Action{Kind: CancelJob, Key: j.Key})
						} else if j.Action == "" && j.Cancel && r.iconButton(c, "stop", r.frame.Text("取消")+" · "+j.Title, r.frame.Text("取消")+" · "+j.Title+"\n"+j.Context).Clicked() {
							r.actions = append(r.actions, Action{Kind: CancelJob, Key: j.Key})
						}
					})
				}
				r.updateRow(c)
				ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
				recents := r.frame.Recents()
				if len(recents) > 0 {
					ui.Text(c, r.frame.Text("最近浏览")).FontSize(11).TextColor(c.Theme().TextMuted)
				} else {
					ui.Row(c).FillWidth().Padding(3, 6).Gap(8).AlignItems(ui.Center).Children(func() {
						r.icon(c, "recent").TextColor(c.Theme().TextMuted)
						ui.Text(c, r.frame.Text("暂无最近浏览")).FontSize(12).TextColor(c.Theme().TextMuted)
					})
				}
				for _, recent := range recents {
					b := ui.ButtonBase(c.Key(recent.ID)).Role(ui.RoleButton).Label(recent.Title).FillWidth().MinWidth(0).Padding(5, 6).Radius(4).Disabled(recent.Disabled != "").Tooltip(recent.Detail + "\n" + recent.Disabled)
					if b.FocusVisible() || !r.frame.Values().NoRecentHover && b.Hovered() {
						b.Background(c.Theme().SurfaceHover)
					}
					b.Children(func() {
						ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
							r.icon(c, recent.Icon).Label(r.frame.Text("浏览类型图标") + " · " + recent.PageKind)
							ui.Column(c).Grow(1).MinWidth(0).Children(func() {
								ui.Text(c, recent.Title).FontSize(12).SingleLine().Ellipsis("…").FillWidth()
								if recent.Summary != "" {
									ui.Text(c, recent.Summary).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").FillWidth()
								}
							})
						})
					})
					if b.Clicked() {
						r.actions = append(r.actions, Action{Kind: OpenRecent, Key: recent.ID})
					}
				}
			})
		})
	})
	if r.frame.Values().Update.Busy {
		c.After(150 * time.Millisecond)
	}
}

func (r *Runtime) updateRow(c *ui.Context) {
	v := r.frame.Values().Update
	ui.Row(c).FillWidth().MinWidth(0).Padding(3, 6).Gap(8).AlignItems(ui.Center).Children(func() {
		r.icon(c, "update").Label(r.frame.Text("应用更新"))
		ui.Text(c, v.Text).FontSize(12).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		b := ui.ButtonBase(c.Key(v.Key)).Role(ui.RoleButton).Label(v.Label).Padding(3, 5).Radius(3).Tooltip(v.Disabled).Disabled(v.Disabled != "")
		if b.Hovered() || b.FocusVisible() {
			b.Background(c.Theme().SurfaceHover)
		}
		b.Children(func() {
			ui.Text(c, v.Label).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).FontSize(11).TextColor(c.Theme().TextMuted)
		})
		if b.Clicked() {
			r.actions = append(r.actions, Action{Kind: ActivateUpdate})
		}
	})
	if v.ShowProgress {
		ui.Progress(c, v.Progress).FillWidth()
	}
	if v.Error != "" {
		ui.Text(c, v.Error).FontSize(11).TextColor(c.Theme().Danger).FillWidth()
	}
}
