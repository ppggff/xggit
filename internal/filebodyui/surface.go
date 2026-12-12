package filebodyui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"xggit/internal/filebodyview"
	"xggit/internal/viewui"
)

func (n *native) control(c *ui.Context, control filebodyview.Control) {
	if control.Key == "" {
		return
	}
	key := struct{ Key, Document string }{control.Key, n.frame.Values().DocumentID}
	b := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled).Padding(3, 5).Radius(3).Shrink(0)
	if control.Selected {
		b.Background(c.Theme().Accent)
	} else if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		if control.Icon != "" {
			n.icon(c, control.Icon)
		} else {
			ui.Text(c, control.Label).FontSize(11).SingleLine()
		}
	})
	focus := ui.Local(b, "control-focus", func() struct{ visible bool } { return struct{ visible bool }{} })
	if b.FocusVisible() && !focus.visible {
		b.ScrollIntoView()
	}
	focus.visible = b.FocusVisible()
	if b.Clicked() {
		action := n.intent(n.frame.Values(), "", "control", "button")
		action.Key = control.Key
		n.send(n.frame.Values(), action)
	}
}
func (n *native) icon(c *ui.Context, name string) {
	for _, icon := range n.frame.Surface().Icons {
		if icon.Name == name {
			ui.Icon(c, icon.Image).Size(14, 14).TextColor(icon.Color)
			return
		}
	}
}
func (n *native) menu(m *ui.Menu, items []filebodyview.MenuItem, values filebodyview.Values) {
	for _, item := range items {
		if item.Separator {
			m.Separator()
			continue
		}
		if len(item.Children) > 0 {
			m.Submenu(item.Label, func(child *ui.Menu) { n.menu(child, item.Children, values) })
			continue
		}
		if m.Item(item.Label).Disabled(item.Disabled).Checked(item.Checked).Chosen() {
			action := n.intent(values, "", "control", "menu")
			action.Key = item.Key
			n.send(values, action)
		}
	}
}
func (n *native) menuButton(c *ui.Context, icon, label string, items []filebodyview.MenuItem) {
	if len(items) == 0 {
		return
	}
	values := n.frame.Values()
	key := struct{ Icon, Label, Document, Token string }{icon, label, values.DocumentID, values.Token}
	b := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(label).Tooltip(label).Padding(3, 5).Radius(3).Shrink(0).Menu(func(m *ui.Menu) {
		n.menu(m, items, values)
		if icon == "file" && n.kind == "diff" && n.diff != nil {
			line, ok := n.diff.SelectedLines()
			m.Separator()
			if m.Item(n.frame.Options().DiffLabels.CommentSelection).Disabled(!ok).Chosen() {
				n.commentRange(values, line)
			}
		}
	})
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		if icon != "" {
			n.icon(c, icon)
		} else {
			ui.Text(c, label+" ▾").FontSize(11).SingleLine()
		}
	})
}
func (n *native) choices(c *ui.Context, choices []filebodyview.Choice, compact bool, label string) {
	if len(choices) < 2 {
		return
	}
	if compact {
		items := []filebodyview.MenuItem{}
		for _, choice := range choices {
			items = append(items, filebodyview.MenuItem{Key: choice.Key, Label: choice.Label, Checked: choice.Selected})
			if choice.Selected {
				if label != "" {
					label += " · "
				}
				label += choice.Label
			}
		}
		n.menuButton(c, "", label, items)
		return
	}
	names := []string{}
	selected := 0
	for i, choice := range choices {
		names = append(names, choice.Label)
		if choice.Selected {
			selected = i
		}
	}
	if ui.Segmented(c, &selected, names...).Changed() {
		action := n.intent(n.frame.Values(), "", "control", "button")
		action.Key = choices[selected].Key
		n.send(n.frame.Values(), action)
	}
}

func filePathHint(s filebodyview.Surface, sources [2]filebodyview.DiffSource) string {
	lines := []string{s.Path}
	if s.FileStats != "" {
		lines = append(lines, s.FileStats)
	}
	for _, source := range sources {
		if source.Label != "" {
			lines = append(lines, source.Label, source.Tooltip)
		}
	}
	return strings.Join(lines, "\n")
}

func toolbarDivider(c *ui.Context) {
	ui.Box(c).Width(1).Height(14).Shrink(0).Margin(0, 2).Background(c.Theme().Border)
}

// Render owns the complete file surface. The two slots are same-frame native
// containers for the separately isolated Markdown component, never callbacks.
func (r *Runtime) Render(c *ui.Context, frame filebodyview.Snapshot) Report {
	values := frame.Values()
	n := r.mountedReader(frame)
	// Non-text bodies still have an exact document/scene identity for their UI
	// intents. They do not acquire a fallback reader or any execution capability.
	if failure := n.mount(frame); failure != "" {
		return n.failureReport(frame, failure)
	}
	n.commentInput.Clear()
	c = c.Key(values.Scene)
	surface := frame.Surface()
	var toolbar, content ui.Element
	var textReport Report
	area := ui.Column(c).Fill().MinWidth(0)
	compact := area.Bounds().W > 0 && area.Bounds().W < 580
	area.Children(func() {
		if surface.EmptyTitle != "" && surface.Error == "" && !surface.Loading {
			ui.Column(c).FillWidth().Padding(16, 18).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
					if surface.Panel.Selected {
						n.control(c, surface.Panel)
					}
					ui.Text(c, surface.EmptyTitle).Bold().MinWidth(0).Shrink(1)
				})
				if surface.Message != "" {
					ui.Text(c, surface.Message).TextColor(c.Theme().TextMuted).FillWidth()
				}
				if surface.EmptyAction.Key != "" {
					ui.Row(c).AlignSelf(ui.Start).Radius(4).Border(1, c.Theme().Border).Children(func() { n.control(c, surface.EmptyAction) })
				}
			})
			return
		}
		bar := ui.Row(c.Key("file-toolbar")).FillWidth().MinWidth(0).Padding(3, 5).Gap(4).AlignItems(ui.Center)
		tight := compact && area.Bounds().W < 310 && len(surface.Views) > 0
		if tight {
			bar.Wrap()
		}
		bar.Children(func() {
			n.control(c, surface.Panel)
			if surface.Path == "" && surface.HideContent && surface.Error == "" {
				return
			}
			tip := filePathHint(surface, frame.Options().DiffSources)
			// Let the visible actions determine the space available for the path.
			slot := ui.Row(c.Key("file-location")).Grow(1).Basis(0).MinWidth(0).Clip()
			if tight {
				slot.Basis(max(52, area.Bounds().W-50))
			}
			slot.Children(func() {
				label := surface.Path
				if surface.PathHint != "" {
					label = viewui.FileLabel(c, label, surface.PathHint, slot.Bounds().W, 11, "")
				} else {
					if compact {
						label = surface.BasePath
					}
					label = viewui.MiddleFit(c, label, slot.Bounds().W, 11)
				}
				path := ui.Text(c.Key(values.DocumentID+":path:"+label), label).Selectable().SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Grow(1).FontSize(11).Tooltip(tip)
				path.ContextMenu(func(m *ui.Menu) {
					m.EditItems()
					m.Separator()
					n.menu(m, surface.PathMenu, values)
				})
			})
			if len(surface.Sides) == 4 {
				n.choices(c, surface.Sides, compact, surface.SidesLabel)
			}
			if !compact && surface.FileStats != "" {
				ui.Text(c, surface.FileStats).Margin(0, 8, 0, 0).Shrink(0).Font("monospace").FontSize(10).TextColor(c.Theme().TextMuted).Tooltip(surface.Path)
			}
			n.choices(c, surface.Views, compact, "")
			if surface.TOC {
				toolbar = ui.Row(c).Shrink(0)
			}
			n.menuButton(c, "file", surface.FileMenuLabel, surface.FileMenu)
			n.control(c, surface.Ignore)
			n.control(c, surface.Full)
			n.control(c, surface.Collapse)
			options := []filebodyview.MenuItem{}
			for _, item := range surface.Options {
				if item.Key != "copy-path" {
					options = append(options, item)
				}
			}
			if !compact && surface.Columns.Key != "" {
				toolbarDivider(c)
			}
			n.control(c, surface.Columns)
			n.menuButton(c, "settings", surface.OptionsLabel, options)
			if len(surface.Sides) != 4 {
				n.choices(c, surface.Sides, true, surface.SidesLabel)
			}
			if !compact && surface.Previous.Key != "" {
				toolbarDivider(c)
			}
			n.control(c, surface.Previous)
			n.control(c, surface.Next)
		})
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border).Label(surface.SeparatorLabel)
		if surface.ArtifactSummary != "" {
			ui.Text(c, surface.ArtifactSummary).SingleLine().Ellipsis("…").MinWidth(0).FillWidth().FontSize(12).FontWeight(500).Padding(6, 10).Tooltip(surface.ArtifactSummary)
		}
		if surface.Error != "" {
			ui.Text(c, surface.Error).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(surface.ErrorTip)
		}
		if surface.Message != "" {
			ui.Text(c, surface.Message).TextColor(c.Theme().TextMuted).Padding(6)
		}
		if surface.HideContent {
			return
		}
		if surface.ModuleTitle != "" || surface.LargeNotice != "" {
			// Keep the bell's corner clear even when the detail pane is very short.
			ui.Scroll(c.Key(values.DocumentID + ":file-notice")).FillWidth().MinHeight(0).Grow(1).Children(func() {
				ui.Column(c).FillWidth().Padding(10, 46, 10, 12).Gap(6).Children(func() {
					if surface.ModuleTitle != "" {
						ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
							ui.Text(c, surface.ModuleTitle).Bold().Tooltip(surface.ModulePath)
							ui.Text(c, surface.ModuleState).FontSize(11).TextColor(c.Theme().TextMuted)
						})
						for _, row := range []struct {
							label, short, full string
							copy               filebodyview.Control
						}{
							{surface.RecordedLabel, surface.RecordedShort, surface.Recorded, surface.CopyRecorded},
							{surface.HeadLabel, surface.HeadShort, surface.Head, surface.CopyHead},
						} {
							if row.full == "" {
								continue
							}
							ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, row.label).Width(80).MinWidth(0).Shrink(1).SingleLine().Ellipsis("…").TextColor(c.Theme().TextMuted).Tooltip(row.label)
								ui.Text(c, row.short).Font("monospace").SingleLine().MinWidth(0).Shrink(1).Ellipsis("…").Tooltip(row.full).Selectable()
								n.control(c, row.copy)
							})
						}
						if surface.ModuleMissing != "" {
							ui.Text(c, surface.ModuleMissing).TextColor(c.Theme().TextMuted).FillWidth()
						}
						if surface.ModuleError != "" {
							ui.Text(c, surface.ModuleError).TextColor(c.Theme().Danger).FillWidth()
						}
					} else {
						ui.Text(c, surface.LargeNotice).Bold().FillWidth()
						if surface.SelectedSize != "" {
							ui.Text(c, surface.SelectedSize).TextColor(c.Theme().TextMuted).FillWidth()
						}
						if surface.LimitNotice != "" {
							ui.Text(c, surface.LimitNotice).TextColor(c.Theme().TextMuted).FillWidth()
						}
					}
					action := surface.OpenModule
					if action.Key == "" {
						action = surface.Load
					}
					if action.Key != "" {
						ui.Row(c).AlignSelf(ui.Start).Border(1, c.Theme().Border).Radius(4).Background(c.Theme().Surface).Children(func() { n.control(c, action) })
					}
				})
			})
			return
		}
		if values.Kind == "source" && values.TextAvailable || values.Kind == "diff" && frame.Document().Values().HasPatch {
			textReport = r.RenderText(c, frame)
			return
		}
		if surface.HasImage {
			if n.bitmap == nil {
				textReport.Error = "文件图片缺少独立像素文档"
				return
			}
			n.imagePreview(c, surface, area.Bounds().W)
			return
		}
		if surface.Markdown {
			content = ui.Column(c).Grow(1).FillWidth().MinWidth(0).MinHeight(0)
			return
		}
		if surface.EmptyText != "" {
			ui.Text(c, surface.EmptyText).Padding(10)
		}
	})
	report, _ := r.Reading(values.Scene)
	report.Comments = textReport.Comments
	report.DiffSplitPercent = textReport.DiffSplitPercent
	report.Actions = append(textReport.Actions, n.actions...)
	n.actions = nil
	report.Inputs, report.Overlays = textReport.Inputs, textReport.Overlays
	report.ReaderFocusConsumed = textReport.ReaderFocusConsumed
	report.ToolbarSlot, report.ContentSlot = toolbar, content
	report.Error = textReport.Error
	return report
}

// Image positions are component reading state. Keep the same image point
// under the viewport centre during a manual zoom, including after a fit.
func (n *native) imagePreview(c *ui.Context, s filebodyview.Surface, width float32) {
	w, h := n.bitmap.Size()
	if w <= 0 || h <= 0 {
		return
	}
	aspect := float32(h) / float32(w)
	dims := fmt.Sprintf("%d × %d px", w, h)
	ui.Row(c).Padding(3, 6).Gap(4).FillWidth().AlignItems(ui.Center).Wrap().Children(func() {
		if width >= 385 {
			ui.Text(c, s.PreviewLabel).FontSize(11).TextColor(c.Theme().TextMuted)
		}
		n.control(c, s.ZoomOut)
		reset := s.ZoomReset
		if s.ImageFit {
			reset.Label = s.ResetLabel
		}
		n.control(c, reset)
		n.control(c, s.ZoomIn)
		n.control(c, s.Fit)
		ui.Text(c, dims).FontSize(11).TextColor(c.Theme().TextMuted).Tooltip(dims)
	})
	viewport := ui.ScrollBoth(c.Key("image-canvas")).Grow(1).MinHeight(0).FillWidth()
	bounds := viewport.Bounds()
	vw, vh := bounds.W, bounds.H
	if vw <= 0 || vh <= 0 {
		c.After(0)
		return
	}
	iw := 600 * max(float32(.25), s.Zoom)
	if s.ImageFit {
		iw = max(1, min(vw-12, (vh-12)/aspect))
	}
	ih := iw * aspect
	centre := func(offset, old, next, view float32) float32 {
		if old <= 0 || old == next {
			return offset
		}
		fraction := float32(.5)
		if old > view {
			fraction = (offset + view/2) / old
		}
		return max(0, min(next-view, fraction*next-view/2))
	}
	n.imageScroll.X = centre(n.imageScroll.X, n.imageWidth, iw, vw)
	n.imageScroll.Y = centre(n.imageScroll.Y, n.imageHeight, ih, vh)
	n.imageWidth, n.imageHeight = iw, ih
	viewport.TrackScroll(&n.imageScroll).Children(func() {
		ui.Column(c).Size(max(iw, vw), max(ih, vh)).Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			base := c.Theme().Background
			tile := base.Mix(c.Theme().Text, .085)
			ui.Box(c).Size(iw, ih).Shrink(0).Background(base).Clip().Draw(func(p *ui.Painter, rect ui.Rect) {
				// Opaque pixels cover the checkerboard. Visit only tiles in the viewport.
				const step = 10
				startX := max(0, int((bounds.X-rect.X)/step))
				startY := max(0, int((bounds.Y-rect.Y)/step))
				for row := startY; row <= startY+int(vh/step)+1; row++ {
					for col := startX + (row+startX)%2; col <= startX+int(vw/step)+1; col += 2 {
						x, y := float32(col*step), float32(row*step)
						if x < rect.W && y < rect.H {
							p.Fill(ui.Rect{X: rect.X + x, Y: rect.Y + y, W: min(step, rect.W-x), H: min(step, rect.H-y)}, tile, 0)
						}
					}
				}
			}).Children(func() { ui.Image(c, n.bitmap).Size(iw, ih).Fit(ui.Contain).Label(dims) })
		})
	})
}
