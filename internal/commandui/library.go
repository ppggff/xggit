package commandui

import (
	"github.com/egoist/mygo/ui"
	"strconv"
	"xggit/internal/commandview"
	"xggit/internal/viewui"
)

func (r *Runtime) Library(c *ui.Context, frame commandview.Snapshot) Report {
	p := &r.library
	p.frame = frame
	v := frame.Values()
	library := v.Library
	p.retainBodies(library.Scene, v.LiveBodies)
	p.focus.Begin(c, library.Scene)
	defer p.focus.End()
	if p.scene != library.Scene || p.listVersion != library.List.Version {
		p.list.X, p.list.Y = library.List.X, library.List.Y
		p.listVersion = library.List.Version
	}
	if p.scene != library.Scene || p.detailVersion != library.Details.Version {
		p.details.X, p.details.Y = library.Details.X, library.Details.Y
		p.detailVersion = library.Details.Version
	}
	if p.scene != library.Scene {
		p.visibleSelection = ""
		p.keepSelection = ""
		p.revealed = 0
	}
	p.scene = library.Scene
	c = c.Key(library.Scene)
	base := Action{Scene: library.Scene, Token: library.Token, DraftToken: v.Definition.Token}
	open := library.Open
	ui.Modal(c, &open, func() {
		w, h := c.Size()
		width := min(float32(1000), max(float32(240), w-40))
		ui.Column(c).Width(width).Height(min(float32(680), max(float32(240), h-40))).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("命令库")).FontSize(15).Bold().Shrink(0)
				if library.CanInsert {
					ui.Text(c, frame.Text("插入模板")+" → "+library.InsertTarget).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).TextColor(c.Theme().TextMuted).Tooltip(library.InsertTarget)
				} else {
					ui.Spacer(c).Grow(1)
				}
				if ui.Button(c.Key(library.Token+":new"), "＋ "+frame.Text("新建")).Label(frame.Text("新建用户命令")).Tooltip(frame.Text("新建用户命令")).Clicked() {
					p.action(base, commandview.NewDefinition, "", "", "", "preset", "button", false)
				}
				if p.iconButton(c, library.Scene+":close", "close", frame.Text("关闭命令库")).Clicked() {
					p.action(base, commandview.CloseLibrary, "", "", "", "", "button", false)
				}
			})
			ui.Row(c).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				edit := viewui.TextInput(c, "command-library/query", library.QueryLifetime, library.Query, viewui.TextDecoration{Decorated: v.Style.InputDecorated, Border: v.Style.InputBorder})
				input := edit.Element.Grow(1).MinWidth(0).Placeholder(frame.Text("搜索命令名称或 ID…")).Label(frame.Text("搜索命令"))
				p.report.Inputs = append(p.report.Inputs, Input{"command-library/query", input})
				if input.Changed() {
					p.action(base, commandview.LibraryFilter, "query", edit.Value, "", "", "button", false)
				}
				if library.Query != "" && p.iconButton(c, library.Token+":clear", "close", frame.Text("清除命令搜索")).Clicked() {
					p.action(base, commandview.LibraryFilter, "query", "", "", "", "button", false)
				}
				choice := base
				choice.Kind, choice.Name = commandview.LibraryFilter, "kind"
				p.menu(c, library.Token+":kind", choiceLabel(library.Kinds, library.Kind), frame.Text("命令类型"), library.Kind, library.Kinds, choice).Width(80)
				choice.Name = "source"
				p.menu(c, library.Token+":source", choiceLabel(library.Sources, library.Source), frame.Text("命令来源"), library.Source, library.Sources, choice).Width(86)
			})
			// A layout change may shorten the list. Only preserve a selection
			// that was actually in view, never undo an intentional scroll.
			wide := width >= 600
			if wide != p.wide && library.Selected == p.visibleSelection {
				p.keepSelection = library.Selected
			}
			p.wide = wide
			p.visibleSelection = ""
			if p.keepSelection != library.Selected {
				p.keepSelection = ""
			}
			list := func() {
				viewport := ui.Scroll(c).TrackScroll(&p.list).Fill()
				viewport.Children(func() {
					ui.Column(c).FillWidth().MinWidth(0).Gap(1).Children(func() {
						if len(library.Rows) == 0 {
							ui.Text(c, frame.Text("没有匹配的命令")).TextColor(c.Theme().TextMuted).Padding(12)
						}
						for _, row := range library.Rows {
							b := ui.ButtonBase(c.Key(library.Token+":"+row.ID)).Role(ui.RoleButton).Label(row.Label).FillWidth().MinWidth(0).Padding(5, 7).Radius(4)
							b = p.focus.Bind(c, b, "row:"+row.ID, true)
							if b.Clicked() {
								p.action(base, commandview.LibrarySelect, "", "", row.ID, "", "button", false)
							}
							if library.Selected == row.ID {
								b.Background(c.Theme().Selection)
								rowBox, visible := b.Bounds(), viewport.Bounds()
								if rowBox.H > 0 && rowBox.Y < visible.Y+visible.H && rowBox.Y+rowBox.H > visible.Y {
									p.visibleSelection = row.ID
								}
								if ((library.RevealSerial != 0 && p.revealed != library.RevealSerial) || p.keepSelection == row.ID) && rowBox.H > 0 {
									p.keepSelection = ""
									b.ScrollIntoView()
									p.revealed = library.RevealSerial
								}
							} else if !library.NoRowHover && b.Hovered() {
								b.Background(c.Theme().SurfaceHover)
							}
							b.Children(func() {
								ui.Column(c).FillWidth().MinWidth(0).Gap(2).Children(func() {
									ui.Text(c, row.Title).FontSize(12).FillWidth().SingleLine().Ellipsis("…")
									ui.Text(c, row.ID).Font("monospace").FontSize(10).TextColor(c.Theme().TextMuted).FillWidth().SingleLine().Ellipsis("…")
								})
							})
						}
					})
				})
			}
			detail := func() {
				if v.Definition.Visible {
					p.definition(c, v, base)
				} else {
					p.libraryDetail(c, v, base)
				}
			}
			if wide {
				ui.Row(c).FillWidth().Grow(1).MinHeight(0).Gap(10).Children(func() {
					ui.Box(c).Width(min(float32(330), width*.38)).FillHeight().MinWidth(0).Children(list)
					ui.Box(c).Width(1).FillHeight().Background(c.Theme().Border)
					ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(detail)
				})
			} else {
				ui.Column(c).FillWidth().Grow(1).MinHeight(0).Gap(8).Children(func() {
					ui.Box(c).FillWidth().Height(min(float32(84), max(float32(42), float32(len(library.Rows))*40))).Shrink(0).Children(list)
					ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
					ui.Column(c).FillWidth().Grow(1).MinHeight(0).Children(detail)
				})
			}
		})
	})
	if library.Open && !open {
		p.action(base, commandview.CloseLibrary, "", "", "", "", "internal", false)
	}
	p.report.ListReading = commandview.Reading{X: p.list.X, Y: p.list.Y, Version: p.listVersion}
	p.report.DetailReading = commandview.Reading{X: p.details.X, Y: p.details.Y, Version: p.detailVersion}
	return p.drain()
}
func (p *pane) libraryDetail(c *ui.Context, v commandview.Values, base Action) {
	lib := v.Library
	ui.Column(c).Fill().MinWidth(0).Gap(8).Children(func() {
		if lib.Missing {
			ui.Text(c, lib.Selected).Font("monospace").FillWidth()
			ui.Text(c, p.frame.Text("所选命令已不可用")).TextColor(c.Theme().Warning).FillWidth()
			return
		}
		ui.Text(c, lib.Title).FontSize(14).Bold().FillWidth()
		visible := false
		for _, item := range lib.Rows {
			if item.ID == lib.Selected {
				visible = true
				break
			}
		}
		if lib.Selected != "" && !visible {
			ui.Text(c, p.frame.Text("当前命令不在筛选结果中")).FontSize(11).TextColor(c.Theme().Warning)
		}
		subtitle := ui.Text(c, lib.Subtitle).FontSize(11).TextColor(c.Theme().TextMuted).FillWidth()
		if !lib.User {
			subtitle.Font("monospace")
		}
		if lib.Shortcut != "" {
			ui.Text(c, lib.Shortcut).FontSize(11).TextColor(c.Theme().TextMuted)
		}
		if !lib.User {
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, lib.Metadata).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
				ui.Spacer(c).Grow(1)
				if lib.CanInsert && p.primary(c, lib.Token+":"+v.Definition.Token+":insert", p.frame.Text("插入"), v.Style).Label(p.frame.Text("插入到当前定义")).Tooltip(p.frame.Text("插入到当前定义")).Clicked() {
					p.action(base, commandview.EditorAction, "", "", lib.Selected, "insert", "button", false)
				}
				if p.iconButton(c, lib.Token+":copy", "copy", p.frame.Text("复制为用户预设")).Clicked() {
					p.action(base, commandview.EditDefinition, "", "", lib.Selected, "copy", "button", false)
				}
			})
		}
		ui.Scroll(c).TrackScroll(&p.details).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Gap(6).Children(func() { p.information(c, lib.Information) })
		})
		if lib.User {
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				if lib.CanRestore {
					if ui.Button(c.Key(lib.Token+":restore"), p.frame.Text("恢复定义")).Clicked() {
						p.action(base, commandview.ArchiveDefinition, "", "", lib.Selected, "restore", "button", false)
					}
				} else if ui.Button(c.Key(lib.Token+":edit"), p.frame.Text("编辑")).Disabled(!lib.CanEdit).Clicked() {
					p.action(base, commandview.EditDefinition, "", "", lib.Selected, "edit", "button", false)
				}
				if p.iconButton(c, lib.Token+":copy", "copy", p.frame.Text("复制定义")).Disabled(!lib.CanCopy).Clicked() {
					p.action(base, commandview.EditDefinition, "", "", lib.Selected, "copy", "button", false)
				}
				ui.Spacer(c).Grow(1)
				if lib.CanArchive && p.iconButton(c, lib.Token+":archive", "close", p.frame.Text("归档定义")).Disabled(lib.ArchiveDisabled).Clicked() {
					p.action(base, commandview.ArchiveDefinition, "", "", lib.Selected, "archive", "button", false)
				}
			})
		}
		ui.Row(c).FillWidth().Children(func() {
			ui.Spacer(c).Grow(1)
			if ui.Button(c.Key(lib.Token+":form"), p.frame.Text("打开参数表单")).Disabled(!lib.CanOpen).Clicked() {
				p.action(base, commandview.OpenForm, "", "", lib.Selected, "", "button", false)
			}
		})
	})
}
func (p *pane) definition(c *ui.Context, v commandview.Values, base Action) {
	d := v.Definition
	ui.Column(c).Fill().MinWidth(0).Gap(5).Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(4).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "JSON").Font("monospace").FontSize(11).TextColor(c.Theme().TextMuted).Grow(1)
			if d.Shortcut != "" {
				ui.Text(c, d.Shortcut).FontSize(11).TextColor(c.Theme().TextMuted)
			}
			if p.iconButton(c, d.Token+":find", "search", p.frame.Text("在定义中查找")).Clicked() {
				p.action(base, commandview.EditorAction, "", "", d.ID, "find", "button", false)
			}
			if p.iconButton(c, d.Token+":format", "code", p.frame.Text("格式化 JSON")).Clicked() {
				p.action(base, commandview.EditorAction, "", "", d.ID, "format", "button", false)
			}
			mode, icon, label := "fold-all", "collapse", "折叠定义"
			if d.Folded {
				mode, icon, label = "unfold-all", "expand", "展开定义"
			}
			if p.iconButton(c, d.Token+":fold", icon, p.frame.Text(label)).Clicked() {
				p.action(base, commandview.EditorAction, "", "", d.ID, mode, "button", false)
			}
			if ui.Button(c.Key(d.Token+":templates"), p.frame.Text("插入模板")+" ▾").Label(p.frame.Text("插入命令模板")).Tooltip(p.frame.Text("插入命令模板")).Clicked() {
				p.action(base, commandview.OpenTemplates, "", "", d.ID, "", "button", false)
			}
		})
		ui.Box(c).FillWidth().Grow(1).MinHeight(35).Border(1, c.Theme().Border).Radius(4).Clip().Children(func() { p.bodyView(c, v.Source, v.Library.Scene, v.Library.Token, v.Style).Fill() })
		if d.Issue != "" {
			b := ui.ButtonBase(c.Key(d.Token+":issue")).Role(ui.RoleButton).Label(d.Issue).FillWidth().MinWidth(0).Padding(2, 0)
			if b.Clicked() {
				p.action(base, commandview.EditorAction, "line", strconv.Itoa(d.IssueLine), d.ID, "reveal", "button", false)
			}
			b.Children(func() {
				ui.Text(c, p.frame.Text("定位")+" › "+d.Issue).Tooltip(d.Issue).FontSize(11).TextColor(c.Theme().Warning).FillWidth().SingleLine().Ellipsis("…")
			})
		}
		if d.RunDisabled != "" && d.Issue == "" {
			ui.Text(c, d.RunDisabled).FillWidth().SingleLine().Ellipsis("…").FontSize(11).TextColor(c.Theme().Warning)
		}
		ui.Row(c).FillWidth().MinWidth(0).Gap(5).AlignItems(ui.Center).Children(func() {
			if p.primary(c, d.Token+":save", p.frame.Text("保存定义"), v.Style).Disabled(!d.CanSave).Clicked() {
				p.action(base, commandview.SaveDefinition, "", "", d.ID, "", "button", false)
			}

			if p.iconButton(c, d.Token+":run", "run", p.frame.Text("运行已保存定义")).Disabled(d.RunDisabled != "").Clicked() {
				p.action(base, commandview.OpenForm, "", "", d.ID, "", "button", false)
			}
			ui.Spacer(c).Grow(1)
			if ui.Button(c.Key(d.Token+":discard"), p.frame.Text("丢弃草稿")).Clicked() {
				p.action(base, commandview.DiscardDefinition, "", "", d.ID, "", "button", false)
			}
			if p.iconButton(c, d.Token+":copy", "copy", p.frame.Text("复制定义")).Clicked() {
				p.action(base, commandview.EditDefinition, "", "", d.ID, "copy", "button", false)
			}
		})
	})
}
