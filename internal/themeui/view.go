// Package themeui owns the theme editor's native controls. Drafts, applied
// palettes, import/export jobs and persistence remain behind finite reports.
package themeui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"xggit/internal/themeview"
	"xggit/internal/viewui"
)

type Action struct {
	Kind                                    themeview.ActionKind
	Scene, Token, Name, Value, Role, Source string
	Enabled                                 bool
}
type Input struct {
	Key     string
	Element ui.Element
}
type Report struct {
	Actions []Action
	Inputs  []Input
	Reading themeview.Reading
}
type Runtime struct {
	frame             themeview.Snapshot
	report            Report
	scroll            ui.ScrollState
	scene             string
	version, focusHex uint64
	mounted           bool
	lastRole          string
	lastHeight        float32
}

func New() *Runtime { return &Runtime{} }
func (r *Runtime) emit(kind themeview.ActionKind, name, value, role, source string, enabled bool) {
	v := r.frame.Values()
	r.report.Actions = append(r.report.Actions, Action{Kind: kind, Scene: v.Scene, Token: v.Token, Name: name, Value: value, Role: role, Source: source, Enabled: enabled})
}
func (r *Runtime) quiet(c *ui.Context, label, key string) ui.Element {
	v := r.frame.Values()
	b := ui.ButtonBase(c.Key(v.Token+":"+key)).Role(ui.RoleButton).Padding(3, 5).Radius(3).Label(label).TextColor(c.Theme().TextMuted)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() {
		ui.Text(c, label).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).FontSize(11)
	})
}
func (r *Runtime) menu(c *ui.Context, key, label string, kind themeview.ActionKind, choices []themeview.Choice) ui.Element {
	v := r.frame.Values()
	b := ui.MenuButton(c.Key(v.Token+":"+key), label, func(m *ui.Menu) {
		for _, choice := range choices {
			if m.Item(choice.Label).Checked(choice.Selected).Chosen() {
				selected := kind
				if kind == themeview.Duplicate && choice.Saved {
					selected = themeview.OpenSaved
				}
				r.report.Actions = append(r.report.Actions, Action{Kind: selected, Scene: v.Scene, Token: v.Token, Value: choice.ID, Source: "menu"})
			}
		}
	}).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center)
	if v.MenuDecorated {
		b.Border(1, v.MenuBorder)
	}
	return b
}
func (r *Runtime) more(c *ui.Context) {
	v := r.frame.Values()
	ui.MenuButton(c.Key(v.Token+":more"), r.frame.Text("更多"), func(m *ui.Menu) {
		for _, item := range []struct {
			Label    string
			Kind     themeview.ActionKind
			Disabled bool
		}{{"复制主题", themeview.Duplicate, false}, {"导入", themeview.Import, v.TransferBusy}, {"导出", themeview.Export, v.TransferBusy}, {"删除主题", themeview.Delete, v.DraftID == ""}} {
			if item.Kind == themeview.Delete && item.Disabled {
				continue
			}
			if m.Item(r.frame.Text(item.Label)).Disabled(item.Disabled).Chosen() {
				value := ""
				if item.Kind == themeview.Delete {
					value = v.DraftID
				}
				r.report.Actions = append(r.report.Actions, Action{Kind: item.Kind, Scene: v.Scene, Token: v.Token, Value: value, Source: "menu"})
			}
		}
	}).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center)
}
func (r *Runtime) Render(c *ui.Context, frame themeview.Snapshot) Report {
	r.frame = frame
	v := frame.Values()
	if !r.mounted || r.scene != v.Scene {
		r.focusHex = 0
		r.lastRole = ""
	}
	if !r.mounted || r.scene != v.Scene || r.version != v.Reading.Version {
		r.scroll.X, r.scroll.Y = v.Reading.X, v.Reading.Y
		r.scene, r.version, r.mounted = v.Scene, v.Reading.Version, true
	}
	c = c.Key(v.Scene)
	active := c.Theme()
	safe := ui.LightTheme()
	if v.Safe.Dark {
		safe = ui.DarkTheme()
	}
	safe.Background = v.Safe.Background
	safe.Surface = v.Safe.Surface
	safe.SurfaceHover = v.Safe.SurfaceHover
	safe.SurfacePressed = v.Safe.SurfacePressed
	safe.Border = v.Safe.Border
	safe.Text = v.Safe.Text
	safe.TextMuted = v.Safe.TextMuted
	safe.Accent = v.Safe.Accent
	safe.AccentHover = v.Safe.AccentHover
	safe.AccentPressed = v.Safe.AccentPressed
	safe.AccentText = v.Safe.AccentText
	safe.Focus = v.Safe.Focus
	safe.Selection = v.Safe.Selection
	safe.Radius = v.Safe.Radius
	safe.Spacing = v.Safe.Spacing
	safe.FontSize = v.Safe.FontSize
	c.SetTheme(safe)
	defer c.SetTheme(active)
	open := v.Open
	ui.Modal(c, &open, func() {
		w, h := c.Size()
		height := min(float32(720), max(float32(220), h-64))
		reveal := r.lastRole != "" && (v.Role != r.lastRole || r.lastHeight != height)
		r.lastRole, r.lastHeight = v.Role, height
		ui.Column(c).Width(min(float32(680), max(float32(240), w-64))).MaxHeight(height).Gap(8).Background(safe.Background).TextColor(safe.Text).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("主题编辑器")).Bold().FontSize(18).Grow(1)
				r.menu(c, "themes", frame.Text("主题"), themeview.Duplicate, frame.Themes())
				r.more(c)
			})
			nameEdit := viewui.TextInput(c, "theme/name", v.NameLifetime, v.Name, viewui.TextDecoration{Decorated: v.InputDecorated, Border: v.InputBorder})
			name := nameEdit.Element.Label(frame.Text("主题名称")).FillWidth().Disabled(v.Busy)
			r.report.Inputs = append(r.report.Inputs, Input{"theme/name", name})
			if name.Changed() {
				r.emit(themeview.Edit, "name", nameEdit.Value, "", "button", false)
			}
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, frame.Text("基于")+" "+v.BaseLabel).TextColor(safe.TextMuted).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
				on := v.Preview
				if ui.Checkbox(c.Key(v.Token+":preview"), &on, frame.Text("实时预览")).Changed() {
					r.emit(themeview.Preview, "", "", "", "button", on)
				}
			})
			var search ui.Element
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				r.menu(c, "groups", v.GroupLabel, themeview.Group, frame.Groups()).Label(frame.Text("颜色分组")).Shrink(0)
				searchEdit := viewui.TextInput(c, "theme/query", v.QueryLifetime, v.Query, viewui.TextDecoration{Decorated: v.InputDecorated, Border: v.InputBorder})
				search = searchEdit.Element.Grow(1).Basis(0).Shrink(1).MinWidth(0).Placeholder(frame.Text("搜索颜色")).Label(frame.Text("搜索颜色"))
				r.report.Inputs = append(r.report.Inputs, Input{"theme/query", search})
				if search.Changed() {
					r.emit(themeview.Filter, "query", searchEdit.Value, "", "button", false)
				}
				composing := search.Composing()
				search.HandleInput(func(ev ui.InputEvent) bool {
					return composing && ev.Kind == ui.InputKeyDown && ev.Mods == 0 && (ev.Key == ui.KeyEnter || ev.Key == ui.KeyUp || ev.Key == ui.KeyDown || ev.Key == ui.KeyEscape)
				})
				if search.Submitted() && !composing {
					r.emit(themeview.SearchSubmit, "", "", "", "button", false)
				}
				if !composing {
					if search.Shortcut(0, ui.KeyDown) {
						r.emit(themeview.MoveRole, "", "next", "", "button", false)
					}
					if search.Shortcut(0, ui.KeyUp) {
						r.emit(themeview.MoveRole, "", "previous", "", "button", false)
					}
				}
				if v.Query != "" && r.quiet(c, "×", "clear").Label(frame.Text("清除")).Clicked() {
					r.emit(themeview.Filter, "query", "", "", "button", false)
					search.Focus()
				}
				only := v.ModifiedOnly
				if ui.Checkbox(c.Key(v.Token+":modified"), &only, frame.Text("仅已修改")).Tooltip(frame.Text("相对基础主题已修改")).Changed() {
					r.emit(themeview.Filter, "modifiedOnly", "", "", "button", only)
				}
			})
			c.OnShortcut(ui.Cmd, ui.KeyF, func() { search.Focus() })
			listHeight := height - 255
			if v.Job.Busy || v.Job.Error != "" {
				listHeight -= 32
			}
			ui.Scroll(c).TrackScroll(&r.scroll).Height(max(float32(40), listHeight)).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(0, 12, 0, 0).Gap(2).Children(func() {
					rows := frame.Rows()
					if len(rows) == 0 {
						ui.Text(c, frame.Text("没有匹配的颜色")).TextColor(safe.TextMuted)
					}
					for _, row := range rows {
						entry := ui.Row(c.Key(row.ID)).FillWidth().Gap(6).PaddingEnd(5).Radius(3).AlignItems(ui.Center)
						muted := safe.TextMuted
						if row.Selected {
							muted = safe.AccentText
							entry.Background(safe.Accent)
						}
						if row.Selected && reveal {
							entry.ScrollIntoView()
						}
						entry.Children(func() {
							mark := " "
							if row.Modified {
								mark = "•"
							}
							ui.Text(c, mark).Width(8).TextColor(safe.Accent).Tooltip(frame.Text("相对基础主题已修改"))
							col := row.Color
							// ColorWell sizes its fixed swatch plus the theme padding and border.
							if ui.ColorWell(c.Key(v.Scene+":"+row.ID+":color"), &col).Label(row.ID + " color").Disabled(v.Busy).Changed() {
								hex := fmt.Sprintf("#%02x%02x%02x%02x", col.R, col.G, col.B, col.A)
								if col.A == 255 {
									hex = hex[:7]
								}
								r.emit(themeview.Edit, "hex", hex, row.ID, "button", false)
							}
							if r.quiet(c, row.Label, "role:"+row.ID).Grow(1).MinWidth(0).Justify(ui.Start).TextColor(muted).Selected(row.Selected).Label(row.ID).Tooltip(row.ID).Clicked() {
								r.emit(themeview.SelectRole, "", "", row.ID, "button", false)
							}
							ui.Text(c, row.Hex).Font("monospace").TextColor(muted)
						})
					}
				})
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				visible := false
				for _, row := range frame.Rows() {
					if row.Selected {
						visible = true
						break
					}
				}
				if !visible && v.Role != "" {
					ui.Text(c, frame.Text("筛选外")).TextColor(safe.Warning).FontSize(11).Shrink(0)
				}
				ui.Text(c, v.RoleLabel).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(v.Role)
				if !visible && v.Role != "" && r.quiet(c, frame.Text("显示此项"), "show-role").Tooltip(frame.Text("显示当前颜色")).Clicked() {
					r.emit(themeview.Filter, "current", v.Role, "", "button", false)
				}
				if v.Error == "" && v.Warning != "" && w > 520 {
					ui.Text(c, "Aa").FontSize(12).Padding(3, 7).Radius(3).TextColor(v.SampleText).Background(v.SampleBackground).Border(1, safe.Border).Tooltip(v.Warning).Shrink(0)
				}
				hexEdit := viewui.TextInput(c, "theme/hex", v.HexLifetime, v.Hex, viewui.TextDecoration{Decorated: v.InputDecorated, Border: v.InputBorder})
				hex := hexEdit.Element.Width(112).MinWidth(0).Label(frame.Text("颜色值")).Disabled(v.Busy)
				r.report.Inputs = append(r.report.Inputs, Input{"theme/hex", hex})
				if hex.Changed() {
					r.emit(themeview.Edit, "hex", hexEdit.Value, "", "button", false)
				}
				if v.FocusHex != 0 && r.focusHex != v.FocusHex {
					hex.Focus()
					r.focusHex = v.FocusHex
				}
				if r.quiet(c, "↶", "reset-role").Label(frame.Text("还原颜色")).Tooltip(frame.Text("还原颜色")).Clicked() {
					r.emit(themeview.Reset, "", "", v.Role, "button", false)
				}
			})
			ui.Row(c).Height(17).Shrink(0).FillWidth().MinWidth(0).AlignItems(ui.Center).Children(func() {
				if v.Error != "" {
					ui.Text(c, v.Error).FontSize(11).TextColor(safe.Danger).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.Error)
				} else if v.Warning != "" {
					ui.Text(c, v.Warning).FontSize(11).TextColor(safe.Warning).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.Warning)
				}
			})
			if v.Job.Busy {
				ui.Row(c).Padding(3, 7).Gap(8).Children(func() {
					ui.Text(c, v.Job.Label).TextColor(safe.TextMuted)
					if v.Job.CanCancel && ui.Button(c.Key(v.Token+":job:"+v.Job.Identity), frame.Text("取消")).Clicked() {
						r.emit(themeview.CancelJob, "", v.Job.Identity, "", "button", false)
					}
				})
			}
			if v.Job.Error != "" {
				ui.Text(c, v.Job.Error).SingleLine().Ellipsis("…").FillWidth().TextColor(safe.Danger).Padding(5).Tooltip(v.Job.Detail)
			}
			ui.Row(c).FillWidth().Gap(8).Children(func() {
				if r.quiet(c, frame.Text("全部还原"), "reset-all").Clicked() {
					r.emit(themeview.Reset, "", "", "", "button", false)
				}
				ui.Box(c).Grow(1)
				if r.quiet(c, frame.Text("取消"), "cancel").Clicked() {
					r.emit(themeview.Cancel, "", "", "", "button", false)
				}
				if ui.PrimaryButton(c.Key(v.Token+":save"), frame.Text("保存并应用")).Disabled(!v.CanSave || v.Busy).Clicked() {
					r.emit(themeview.Save, "", "", "", "button", false)
				}
			})
		})
	})
	if v.Open && !open {
		r.emit(themeview.Cancel, "", "", "", "internal", false)
	}
	r.report.Reading = themeview.Reading{X: r.scroll.X, Y: r.scroll.Y, Version: r.version}
	report := r.report
	r.report = Report{}
	return report
}
func (r *Runtime) Reading() (string, themeview.Reading, bool) {
	if r == nil || !r.mounted {
		return "", themeview.Reading{}, false
	}
	return r.scene, themeview.Reading{X: r.scroll.X, Y: r.scroll.Y, Version: r.version}, true
}
