// Package pageui owns native page chrome, message and Tag components.
package pageui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/pageview"
	"xggit/internal/viewui"
)

type Action struct{ Scene, Token, Key, Source string }
type Pose struct {
	Version           uint64
	Scene, DocumentID string
	X, Y              float32
	Ready             bool
}
type Report struct {
	Scene, Token, DocumentID string
	Actions                  []Action
	Pose                     Pose
}
type nativeReading struct {
	version         uint64
	scene, document string
	scroll          ui.ScrollState
	ready           bool
}
type Runtime struct {
	message       nativeReading
	tags          map[string]*nativeReading
	headerOpening pageview.Header
	marksOpening  pageview.Header
	tabMenuToken  string
	tabMenuID     string
}

func New() *Runtime { return &Runtime{tags: map[string]*nativeReading{}} }
func (r *Runtime) MessageReading() (Pose, bool) {
	p := &r.message
	if p.scene == "" {
		return Pose{}, false
	}
	return Pose{Scene: p.scene, DocumentID: p.document, X: p.scroll.X, Y: p.scroll.Y, Ready: p.ready}, true
}
func (r *Runtime) TagReading(scene string) (Pose, bool) {
	p := r.tags[scene]
	if p == nil {
		return Pose{}, false
	}
	return Pose{Version: p.version, Scene: p.scene, DocumentID: p.document, X: p.scroll.X, Y: p.scroll.Y, Ready: p.ready}, true
}
func (r *Runtime) ReleaseMessage() { r.message = nativeReading{} }
func (r *Runtime) ReleaseTags(active []string) {
	for scene := range r.tags {
		keep := false
		for _, wanted := range active {
			keep = keep || wanted == scene
		}
		if !keep {
			delete(r.tags, scene)
		}
	}
}
func button(c *ui.Context, control pageview.Control, icon *ui.SVG) ui.Element {
	if icon == nil {
		return ui.Button(c.Key(control.Key), control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled).Selected(control.Selected)
	}
	b := ui.ButtonBase(c.Key(control.Key)).Role(ui.RoleButton).Label(control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled).Selected(control.Selected).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() { ui.Icon(c, icon).Size(14, 14).Shrink(0).TextColor(control.IconColor) })
	return b
}
func emit(report *Report, key, source string) {
	if key != "" {
		report.Actions = append(report.Actions, Action{Scene: report.Scene, Token: report.Token, Key: key, Source: source})
	}
}
func (r *Runtime) compactPageTabs(c *ui.Context, frame pageview.Header, tabs []pageview.Tab, active int, report *Report) {
	v := frame.Values()
	tip := tabs[active].Title
	if tabs[active].Tooltip != "" {
		tip += "\n" + tabs[active].Tooltip
	}
	if v.Notice != "" {
		tip += "\n" + v.Notice
	}
	menu := ui.MenuButton(c.Key(struct{ Scene, Roster string }{v.Scene, v.TabsIdentity}), tabs[active].Title, func(m *ui.Menu) {
		chosen := -1
		for i, tab := range tabs {
			if m.Item(tab.Title).Checked(tab.ID == v.ActiveID).Chosen() {
				chosen = i
			}
		}
		if chosen < 0 {
			r.headerOpening = frame
			return
		}
		opening := r.headerOpening
		r.headerOpening = pageview.Header{}
		original := opening.Tabs()
		scope := opening.Values()
		if chosen >= len(original) || scope.Scene != v.Scene || scope.TabsIdentity != v.TabsIdentity {
			return
		}
		report.Actions = append(report.Actions, Action{Scene: scope.Scene, Token: scope.Token, Key: original[chosen].ActivateKey, Source: "menu"})
	}).Height(max(24, v.FontSize+10)).Padding(2, 7).Gap(4).AlignItems(ui.Center).MaxWidth(200).MinWidth(0).Shrink(1).Clip().
		Tooltip(tip)
	viewui.Typeface(menu, v.Font, v.FontSize)
	if v.MenuDecorated {
		menu.Border(1, v.MenuBorder)
	}
	menu.ContextMenu(func(m *ui.Menu) { r.pageTabMenu(m, v.Token, tabs[active], report) })
	ui.Box(c).Grow(1).MinWidth(0)
}

func (r *Runtime) pageTabMenu(m *ui.Menu, token string, tab pageview.Tab, report *Report) {
	for _, item := range tab.CloseMenu {
		if item.Key != "" && m.Item(item.Label).Disabled(item.Disabled).Chosen() {
			if !item.Disabled && token == r.tabMenuToken && tab.ID == r.tabMenuID {
				emit(report, item.Key, "menu")
			}
			r.tabMenuToken, r.tabMenuID = "", ""
			return
		}
	}
	r.tabMenuToken, r.tabMenuID = token, tab.ID
}

func (r *Runtime) markMenu(c *ui.Context, frame pageview.Header, report *Report) {
	marks := frame.MarkMenu()
	if len(marks) == 0 {
		r.marksOpening = pageview.Header{}
		return
	}
	ui.MenuButton(c.Key("ai-marks"), frame.Values().MarksLabel, func(m *ui.Menu) {
		opening := r.marksOpening
		for i, row := range marks {
			if i != 0 {
				m.Separator()
			}
			for _, desc := range row.Descriptions {
				m.Item(desc).Disabled(true)
			}
			if m.Item(row.Clear.Label).Chosen() {
				if opening.Values().Token == report.Token {
					emit(report, row.Clear.Key, "menu")
				}
				r.marksOpening = pageview.Header{}
				return
			}
			for _, save := range row.Saves {
				m.Submenu(save.Label, func(child *ui.Menu) {
					for _, choice := range save.Choices {
						if child.Item(choice.Label).Chosen() {
							if opening.Values().Token == report.Token {
								emit(report, choice.Key, "menu")
							}
							r.marksOpening = pageview.Header{}
						}
					}
				})
			}
		}
		r.marksOpening = frame
	})
}

// Keep native tabs (and their context menus) whenever there is space for
// the titles or for a useful scrolling viewport. Reserve the fixed actions.
func needsPageMenu(c *ui.Context, width float32, frame pageview.Header, tabs []pageview.Tab) bool {
	if len(tabs) < 2 || width <= 0 || width >= viewui.WideTabBarMinWidth {
		return false
	}
	v := frame.Values()
	available := width - 10
	for _, control := range []pageview.Control{v.Back, v.Forward, v.Close, v.Task} {
		if control.Key != "" {
			available -= 30
		}
	}
	if len(frame.MarkMenu()) != 0 {
		available -= 36
	}
	if available >= 260 {
		return false
	}
	needed := -c.Theme().Space(1)
	for _, t := range tabs {
		w, _ := c.MeasureText(0, ui.Span{Text: t.Title, Font: v.Font, Size: v.FontSize, Weight: 600})
		needed += w + 2*c.Theme().Space(3) + c.Theme().Space(1)
		if needed > available {
			return true
		}
	}
	return false
}

func (r *Runtime) RenderHeader(c *ui.Context, frame pageview.Header) Report {
	v := frame.Values()
	report := Report{Scene: v.Scene, Token: v.Token}
	tabs := frame.Tabs()
	header := ui.Column(c.Key(v.TabsScene)).FillWidth()
	width := header.Bounds().W
	narrow := needsPageMenu(c, width, frame, tabs)
	header.Draw(func(_ *ui.Painter, rect ui.Rect) {
		if width != rect.W {
			c.Invalidate()
		}
	})
	header.Children(func() {
		// The search toolbars below the page header add their own 3 DIP top inset.
		ui.Row(c).FillWidth().MinWidth(0).Padding(5, 5, 2, 5).Gap(4).AlignItems(ui.Center).Children(func() {
			active := 0
			names := make([]string, len(tabs))
			for i, tab := range tabs {
				names[i] = tab.Title
				if tab.ID == v.ActiveID {
					active = i
				}
			}
			if narrow {
				r.compactPageTabs(c, frame, tabs, active, &report)
			} else if len(tabs) > 0 {
				slot := viewui.TypefaceColumn(c.Key("page-tabs-scroll"), v.Font, v.FontSize).Grow(1).Basis(0).MinWidth(0).Shrink(1)
				control, candidate, doubleClick := viewui.ScrollingTabs(c, slot, v.TabsIdentity, active, names, true, func(tab ui.Element, i int) {
					if tabs[i].Tooltip != "" {
						tab.Tooltip(tabs[i].Tooltip)
					}
					tab.ContextMenu(func(m *ui.Menu) { r.pageTabMenu(m, v.Token, tabs[i], &report) })
				})
				if doubleClick == active {
					emit(&report, tabs[active].TopKey, "button")
				}
				if control.Tooltip(v.Notice).Changed() && candidate >= 0 && candidate < len(tabs) {
					emit(&report, tabs[candidate].ActivateKey, "button")
				}
			}
			r.markMenu(c, frame, &report)
			for _, control := range []pageview.Control{v.Back, v.Forward} {
				if control.Key != "" && button(c, control, frame.Icon(control.Icon)).Clicked() {
					emit(&report, control.Key, "button")
				}
			}
			for _, control := range []pageview.Control{v.Close, v.Task} {
				if control.Key != "" && button(c, control, frame.Icon(control.Icon)).Clicked() {
					emit(&report, control.Key, "button")
				}
			}
		})
		for _, failure := range []string{v.LocateError, v.RecentError} {
			if failure != "" {
				ui.Text(c, failure).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(failure)
			}
		}
	})
	return report
}
func (r *Runtime) RenderMessage(c *ui.Context, frame pageview.Message) Report {
	v := frame.Values()
	p := &r.message
	report := Report{Scene: v.Scene, Token: v.Token}
	if !v.Open {
		r.ReleaseMessage()
		return report
	}
	if p.scene != v.Scene || p.document != v.Token {
		p.scene, p.document, p.scroll = v.Scene, v.Token, ui.ScrollState{X: v.Reading.X, Y: v.Reading.Y}
	}
	p.ready = true
	open := v.Open
	ui.Modal(c.Key(v.Scene), &open, func() {
		w, h := c.Size()
		ui.Column(c).Width(min(float32(780), max(float32(160), w-64))).Height(min(float32(650), max(float32(160), h-64))).Gap(10).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("title")).FontSize(16).Bold().Grow(1)
				for _, control := range []pageview.Control{v.CopyMessage, v.Close} {
					if button(c, control, frame.Icon(control.Icon)).Clicked() {
						emit(&report, control.Key, "button")
					}
				}
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.OID).Font("monospace").FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.OID)
				if button(c, v.CopyHash, frame.Icon(v.CopyHash.Icon)).Clicked() {
					emit(&report, v.CopyHash.Key, "button")
				}
			})
			ui.Text(c, v.People).FontSize(11).TextColor(c.Theme().TextMuted).FillWidth().MaxHeight(60).Clip().Tooltip(v.People)
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Scroll(c).Grow(1).MinHeight(0).FillWidth().Selectable().Label(frame.Text("body")).TrackScroll(&p.scroll).Children(func() { ui.Text(c, v.Message).FillWidth().FontSize(12) })
		})
	})
	if !open {
		emit(&report, v.Close.Key, "internal")
	}
	report.Pose, _ = r.MessageReading()
	return report
}
func (r *Runtime) RenderTag(c *ui.Context, frame pageview.Tag) Report {
	v := frame.Values()
	p := r.tags[v.Scene]
	if p == nil {
		p = &nativeReading{}
		r.tags[v.Scene] = p
	}
	report := Report{Scene: v.Scene, Token: v.Token, DocumentID: v.DocumentID}
	if p.scene != v.Scene || p.document != v.DocumentID || p.version != v.ReadingVersion {
		p.scene, p.document, p.scroll = v.Scene, v.DocumentID, ui.ScrollState{X: v.Reading.X, Y: v.Reading.Y}
	}
	p.version = v.ReadingVersion
	p.ready = v.Ready
	ui.Column(c.Key(struct {
		Scene, Document string
		Install         uint64
	}{v.Scene, v.DocumentID, v.ReadingVersion})).Fill().Children(func() {
		if v.Error != "" {
			ui.Text(c, v.Error).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(v.Error)
		}
		if !v.Ready {
			return
		}
		info := v.Info
		ui.Scroll(c).Fill().Padding(12).Selectable().TrackScroll(&p.scroll).Children(func() {
			ui.Column(c).FillWidth().Gap(10).Children(func() {
				ui.Text(c, info.Name).Bold().FontSize(18)
				kind := frame.Text("lightweight")
				if info.Annotated {
					kind = frame.Text("annotated")
				}
				if info.Raw {
					ui.Text(c, info.TargetType).TextColor(c.Theme().TextMuted)
				} else {
					ui.Text(c, kind+" · "+info.TargetType)
				}
				if info.Annotated {
					ui.Row(c).Gap(6).Children(func() {
						ui.Text(c, frame.Text("object")+info.OID).Font("monospace").SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(info.OID)
						if button(c, v.CopyObject, frame.Icon(v.CopyObject.Icon)).Clicked() {
							emit(&report, v.CopyObject.Key, "button")
						}
					})
				}
				ui.Row(c).Gap(6).Children(func() {
					prefix := frame.Text("target")
					if info.Raw {
						prefix = ""
					}
					ui.Text(c, prefix+info.Target).Font("monospace").SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(info.Target)
					if button(c, v.CopyTarget, frame.Icon(v.CopyTarget.Icon)).Clicked() {
						emit(&report, v.CopyTarget.Key, "button")
					}
				})
				if info.TargetType == "commit" {
					ui.Row(c).FillWidth().Children(func() {
						if button(c, v.Locate, frame.Icon(v.Locate.Icon)).Clicked() {
							emit(&report, v.Locate.Key, "button")
						}
					})
				} else {
					hint := frame.Text("not-commit")
					if info.Raw {
						hint = frame.Text("raw-object")
					}
					ui.Text(c, hint).TextColor(c.Theme().TextMuted)
				}
				if info.Tagger != "" {
					ui.Text(c, info.Tagger).FontSize(11).TextColor(c.Theme().TextMuted)
				}
				if info.Message != "" {
					ui.Text(c, info.Message).MaxWidth(900)
				}
			})
		})
	})
	report.Pose, _ = r.TagReading(v.Scene)
	return report
}

// Source exposes final primitive reading only, never native state or actions.
type Source struct {
	runtime *Runtime
	scene   string
}

func (r *Runtime) TagSource(scene string) Source { return Source{runtime: r, scene: scene} }
func (s Source) Read() (Pose, bool) {
	if s.runtime == nil {
		return Pose{}, false
	}
	return s.runtime.TagReading(s.scene)
}
