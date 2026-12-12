package filebodyui

import (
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
		if surface.Error != "" {
			ui.Text(c, surface.Error).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(surface.ErrorTip)
		}
		if surface.Message != "" {
			ui.Text(c, surface.Message).TextColor(c.Theme().TextMuted).Padding(6)
		}
		if surface.HideContent {
			return
		}
		if surface.ModuleTitle != "" {
			ui.Column(c).FillWidth().Padding(12).Gap(9).Children(func() {
				ui.Text(c, surface.ModuleTitle).Bold()
				ui.Text(c, surface.ModulePath).SingleLine()
				ui.Row(c).Gap(6).Children(func() {
					ui.Text(c, surface.Recorded).Font("monospace").SingleLine().Ellipsis("…").MinWidth(0).Grow(1)
					n.control(c, surface.CopyRecorded)
				})
				if surface.Head != "" {
					ui.Row(c).Gap(6).Children(func() {
						ui.Text(c, surface.Head).Font("monospace").SingleLine().Ellipsis("…").MinWidth(0).Grow(1)
						n.control(c, surface.CopyHead)
					})
				}
				ui.Text(c, surface.ModuleState)
				if surface.ModuleMissing != "" {
					ui.Text(c, surface.ModuleMissing).TextColor(c.Theme().TextMuted)
				}
				n.control(c, surface.OpenModule)
				if surface.ModuleError != "" {
					ui.Text(c, surface.ModuleError).TextColor(c.Theme().Danger)
				}
			})
			return
		}
		if surface.LargeNotice != "" {
			ui.Column(c).Padding(12).Gap(8).Children(func() {
				ui.Text(c, surface.LargeNotice)
				if surface.SelectedSize != "" {
					ui.Text(c, surface.SelectedSize)
				}
				n.control(c, surface.Load)
				if surface.LimitNotice != "" {
					ui.Text(c, surface.LimitNotice).TextColor(c.Theme().TextMuted)
				}
			})
			return
		}
		if values.Kind == "source" && values.TextAvailable || values.Kind == "diff" && frame.Document().Values().HasPatch {
			textReport = r.RenderText(c, frame)
			return
		}
		if surface.HasImage {
			ui.Row(c).Gap(5).Children(func() { n.control(c, surface.ZoomOut); n.control(c, surface.ZoomReset); n.control(c, surface.ZoomIn) })
			if n.bitmap == nil {
				textReport.Error = "文件图片缺少独立像素文档"
				return
			}
			ui.Scroll(c).TrackScroll(&n.imageScroll).Grow(1).FillWidth().Children(func() { ui.Image(c, n.bitmap).Width(600 * surface.Zoom).Fit(ui.Contain) })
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
