// Package settingsui owns form controls and native reading only. Business
// drafts/preferences, probes and persistence remain behind semantic actions.
package settingsui

import (
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"time"
	"xggit/internal/settingsview"
	"xggit/internal/viewstate"
	"xggit/internal/viewui"
)

type ActionKind uint8

const (
	Edit ActionKind = iota + 1
	Apply
	Close
	Updates
	CheckUpdates
	Diagnostics
	EditTheme
	AgentCopy
	UsageCopy
	UsageReport
	AutomationCopy
	ProbeGit
	CancelGit
	Category
	Search
	Reveal
)

type Action struct {
	Kind                              ActionKind
	Scene, Token, Name, Value, Source string
}

func (a Action) UsesReport() bool {
	return a.Kind == UsageCopy || a.Kind == UsageReport && a.Value == "clear"
}

func (a Action) Gesture(v settingsview.Values) string {
	return a.controlKey(v, "")
}

func (a Action) controlKey(v settingsview.Values, suffix string) string {
	if a.UsesReport() {
		// Only a report control needs a native key. Keep the two uint64
		// fields separate until the original frame is actually used.
		var buf [41]byte
		key := strconv.AppendUint(buf[:0], v.CLIReportVersion.Listener, 10)
		key = append(key, ':')
		key = strconv.AppendUint(key, v.CLIReportVersion.Revision, 10)
		return v.FormToken + ":report:" + string(key) + suffix
	}
	return v.FormToken + suffix
}

type Input struct {
	Key     string
	Element ui.Element
}
type NumberReading struct {
	Key     string
	Reading viewstate.InputReading
}
type Report struct {
	CloseManagement bool
	Actions         []Action
	Inputs          []Input
	Numbers         []NumberReading
	HasReading      bool
	X, Y            float32
}
type Runtime struct {
	pendingSearchKey, pendingSearchToken string
	frame                                settingsview.Snapshot
	report                               Report
	scroll                               ui.ScrollState
	mounted                              bool
	scene                                string
	version                              uint64
	revealVersion                        uint64
	revealUntil                          time.Time
	searchScene, searchQuery             string
	searchIndex                          int
}

func New() *Runtime { return &Runtime{} }
func (r *Runtime) emit(kind ActionKind, name, value, source string) {
	v := r.frame.Values()
	action := Action{Kind: kind, Scene: v.Scene, Name: name, Value: value, Source: source}
	action.Token = action.Gesture(v)
	r.report.Actions = append(r.report.Actions, action)
}
func (r *Runtime) quiet(c *ui.Context, label string) ui.Element {
	b := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Padding(3, 5).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() {
		ui.Text(c, label).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).FontSize(11).TextColor(c.Theme().TextMuted)
	})
}
func (r *Runtime) row(c *ui.Context, label string, body func()) ui.Element {
	return ui.Row(c).FillWidth().MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(widthForLabel(c)).Shrink(0).FontSize(12)
		ui.Row(c).MinWidth(0).Grow(1).Gap(6).AlignItems(ui.Center).Children(body)
	})
}
func (r *Runtime) menu(c *ui.Context, field settingsview.Field, label, accessible string) ui.Element {
	// The SDK rebuilds a chosen menu in a later frame. Bind its native identity
	// to the displayed form token so a pending choice cannot edit a new draft.
	values, choices := r.frame.Values(), field.Options
	selected := field.Value
	if field.Kind == settingsview.AutoLimit {
		selected = field.Selected
	}
	b := ui.MenuButton(c.Key(values.FormToken+":"+field.Name+":menu"), label, func(m *ui.Menu) {
		for _, choice := range choices {
			if m.Item(choice.Label).Checked(choice.Value == selected).Disabled(choice.Disabled).Chosen() {
				r.report.Actions = append(r.report.Actions, Action{Kind: Edit, Scene: values.Scene, Token: values.FormToken, Name: field.Name, Value: choice.Value, Source: "menu"})
			}
		}
	}).Label(label).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center)
	if accessible != "" {
		b.Label(accessible)
	}
	if values.Style.MenuDecorated {
		b.Border(1, values.Style.MenuBorder)
	}
	return b
}
func (r *Runtime) text(c *ui.Context, field settingsview.Field) ui.Element {
	v := r.frame.Values()
	edit := viewui.TextInput(c, field.InputKey, field.Lifetime, field.Value, viewui.TextDecoration{Border: v.Style.InputBorder, Decorated: v.Style.InputDecorated})
	r.report.Inputs = append(r.report.Inputs, Input{field.InputKey, edit.Element})
	if edit.Element.Changed() {
		r.emit(Edit, field.Name, edit.Value, "button")
	}
	if field.Invalid {
		edit.Element.Border(1, c.Theme().Danger)
	}
	return edit.Element.MinWidth(0).Grow(1).Label(field.Caption).Placeholder(field.Placeholder).Tooltip(field.Tooltip)
}
func (r *Runtime) field(c *ui.Context, field settingsview.Field) {
	c = c.Key(field.Name)
	switch field.Kind {
	case settingsview.Text:
		r.text(c, field)
	case settingsview.Number:
		edit := viewui.NumberInput(c, field.InputKey, field.Lifetime, field.NumberValue, field.Low, field.High, 1, field.NumberState)
		if edit.State.Draft != field.NumberState.Draft {
			r.emit(Edit, field.Name, edit.State.Draft, "button")
		}
		r.report.Numbers = append(r.report.Numbers, NumberReading{field.NumberKey, edit.State.InputReading})
		edit.Element.Label(field.Caption)
		if field.Invalid {
			edit.Element.Border(1, c.Theme().Danger).Radius(3).Tooltip(field.Tooltip)
		}
	case settingsview.Toggle:
		value := field.Value == "true"
		box := ui.Checkbox(c.Key(field.Value), &value, field.Caption).Disabled(field.Disabled).Tooltip(field.Tooltip)
		if box.Changed() {
			r.emit(Edit, field.Name, strconv.FormatBool(value), "button")
		}
	case settingsview.Segmented:
		selected := 0
		labels := []string{}
		for i, choice := range field.Options {
			labels = append(labels, choice.Label)
			if choice.Value == field.Value {
				selected = i
			}
		}
		if ui.Segmented(c, &selected, labels...).Changed() && selected >= 0 && selected < len(field.Options) {
			r.emit(Edit, field.Name, field.Options[selected].Value, "button")
		}
	case settingsview.Menu:
		b := r.menu(c, field, field.Caption, field.AccessibleLabel).Tooltip(field.Tooltip)
		if field.Fill {
			b.Width(144).MinWidth(0).Shrink(1)
		}
	case settingsview.Theme:
		r.menu(c, field, field.Caption, "")
		if r.quiet(c.Key(field.Value), r.frame.Text("编辑主题")).Clicked() {
			r.emit(EditTheme, field.Name, field.Value, "button")
		}
	case settingsview.AutoLimit:
		ui.Row(c).MinWidth(0).Grow(1).Gap(0).Children(func() { r.text(c, field); r.menu(c, field, "", r.frame.Text("加载上限预设")) })
	}
}
func (r *Runtime) git(c *ui.Context) {
	v := r.frame.Values()
	g := v.Git
	if g.Error != "" {
		ui.Text(c, g.Error).FillWidth().FontSize(11).TextColor(c.Theme().Danger)
	}
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		if r.quiet(c.Key(v.FormToken+":probe"), r.frame.Text("探测版本")).Disabled(g.ProbeDisabled).Clicked() {
			r.emit(ProbeGit, "", "", "button")
		}
		if g.Current != "" {
			ui.Text(c, g.Current).SingleLine().Ellipsis("…").TextColor(c.Theme().TextMuted).Grow(1).Tooltip(g.CurrentPath)
		}
	})
	if g.Probe != "" {
		ui.Text(c, g.Probe).FillWidth().FontSize(11)
	}
	if g.Busy && !g.SettingsBusy {
		r.job(c)
	} else if g.Failure != "" {
		ui.Text(c, g.Failure).FillWidth().FontSize(11).TextColor(c.Theme().Danger).Tooltip(g.FailureDetail)
	}
}
func (r *Runtime) job(c *ui.Context) {
	v := r.frame.Values()
	if v.Git.Busy {
		ui.Row(c).Padding(3, 7).Gap(8).Children(func() {
			ui.Text(c, r.frame.Text("读取中…")).TextColor(c.Theme().TextMuted)
			if v.Git.CancelKey != "" && ui.Button(c.Key(v.Git.CancelKey), r.frame.Text("取消")).Clicked() {
				r.emit(CancelGit, "", v.Git.CancelKey, "button")
			}
		})
	}
	if v.Git.JobError != "" {
		ui.Text(c, v.Git.JobError).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(v.Git.JobErrorDetail)
	}
}

// Both layouts mount each field once, using the same draft and reveal keys.
func (r *Runtime) readingFields(c *ui.Context, frame settingsview.Snapshot, wide bool) {
	v := frame.Values()
	fields := frame.Fields()
	column := func(wrap bool) {
		gap := float32(6)
		if wrap {
			gap = 10
		}
		ui.Column(c).MinWidth(0).Gap(gap).Children(func() {
			preview := func() {
				ui.Text(c, frame.Text("代码预览")).Bold().Padding(8, 0, 0, 0)
				ui.Column(c.Key("sample")).FillWidth().MinWidth(0).Clip().Padding(10).Gap(6).Radius(5).Background(c.Theme().Surface).Children(func() {
					for _, line := range []string{"−  return 41", "+  return 42"} {
						color := c.Theme().Success
						if strings.HasPrefix(line, "−") {
							color = c.Theme().Danger
						}
						ui.Text(c, line).Font(v.SampleFont).FontSize(v.SampleSize).TextColor(color).SingleLine().FillWidth().Clip()
					}
					ui.Text(c, frame.Text("func 示例() { return 42 }")).Font(v.SampleFont).FontSize(v.SampleSize).SingleLine().FillWidth().Clip()
				})
			}
			if wrap && wide {
				preview()
			}
			for i, f := range fields {
				if f.Inline || f.Hidden || f.Category != "reading" || f.WrapGroup != wrap {
					continue
				}
				if f.Header != "" {
					ui.Text(c, f.Header).Bold().Padding(8, 0, 0, 0)
				}
				var row ui.Element
				if wrap || f.Label == "" {
					row = ui.Column(c.Key(f.Name + ":row")).FillWidth().Children(func() { r.field(c, f) })
				} else {
					row = r.row(c.Key(f.Name+":row"), f.Label, func() {
						r.field(c, f)
						if i+1 < len(fields) && fields[i+1].Inline {
							r.field(c, fields[i+1])
						}
					})
				}
				r.highlight(c, row, f.Name, v)
				if i+1 < len(fields) && fields[i+1].Inline {
					r.highlight(c, row, fields[i+1].Name, v)
				}
				if f.Kind == settingsview.Number && f.Invalid {
					ui.Text(c, f.Tooltip).FontSize(11).TextColor(c.Theme().Danger).FillWidth().Padding(0, 0, 0, widthForLabel(c)+10)
				}
			}
			if wrap && !wide {
				preview()
			}
		}).FillWidth()
	}
	if wide {
		ui.Row(c).FillWidth().MinWidth(0).Gap(22).AlignItems(ui.Start).Children(func() {
			ui.Column(c.Key("reading-controls")).Grow(1).Basis(0).MinWidth(0).Children(func() { column(false) })
			ui.Column(c.Key("reading-preview")).Width(254).Shrink(0).Children(func() { column(true) })
		})
	} else {
		column(false)
		column(true)
	}
}

func (r *Runtime) Render(c *ui.Context, frame settingsview.Snapshot) Report {
	return r.render(c, frame, false, 0)
}

// Content mounts the existing settings form inside the management dialog.
func (r *Runtime) Content(c *ui.Context, frame settingsview.Snapshot, height float32) Report {
	return r.render(c, frame, true, height)
}

func (r *Runtime) render(c *ui.Context, frame settingsview.Snapshot, embedded bool, contentHeight float32) Report {
	r.frame = frame
	v := frame.Values()
	size := c.Root().Bounds()
	width, height := size.W, size.H
	if width <= 0 {
		width = 1000
	}
	if height <= 0 {
		height = 700
	}
	if !r.mounted || r.scene != v.Scene || r.version != v.Reading.Version {
		r.scroll.X, r.scroll.Y = v.Reading.X, v.Reading.Y
		if r.scene != v.Scene {
			r.revealVersion, r.revealUntil = 0, time.Time{}
		}
		r.scene, r.version, r.mounted = v.Scene, v.Reading.Version, size.W > 0 && size.H > 0
	}
	c = c.Key(v.Scene)
	open := v.Open
	searching := embedded && strings.TrimSpace(v.SearchQuery) != ""
	search := v.SearchQuery
	draw := func() {
		column := ui.Column(c).MaxHeight(height - 40).Gap(8)
		if embedded {
			column.FillWidth().Height(contentHeight).MinWidth(0)
		} else {
			column.Width(min(float32(720), width-48))
		}
		column.Children(func() {
			viewui.PanelHeading(c).Children(func() {
				viewui.PanelTitle(c, frame.Text("设置"))
				if v.Category == "diagnostics" {
					if ui.Button(c, frame.Text("诊断控制台")).Clicked() {
						r.emit(Diagnostics, "", "", "button")
					}
				} else if ui.Button(c, frame.Text("版本与更新")).Clicked() {
					r.emit(Updates, "", "", "button")
				}
			})

			if embedded {
				viewui.PanelDivider(c)
				categories := settingsview.Categories()
				labels := make([]string, len(categories))
				selected := 0
				for i, category := range categories {
					labels[i] = frame.Text(category.Label)
					if category.Value == settingsview.NormalizeCategory(v.Category) {
						selected = i
					}
				}
				// Preserve the selected tab on resize without changing its category.
				ui.Row(c.Key("category-bar")).FillWidth().MinWidth(0).Height(26).Gap(4).AlignItems(ui.Center).Disabled(v.Git.SettingsBusy).Children(func() {
					slot := ui.Column(c.Key("category-viewport")).Grow(1).Basis(0).MinWidth(0).Height(26)
					natural := float32(0)
					widths := make([]float32, len(labels))
					for i, label := range labels {
						span := ui.Span{Text: label}
						if i == selected {
							span.Weight = 600
						}
						w, _ := c.MeasureText(0, span)
						widths[i] = w + c.Theme().Space(7)
						natural += widths[i]
					}
					// Snap the free edge to a whole label when the active tab is revealed.
					room := column.Bounds().W
					overflow := room < natural+4
					if overflow && room > 50 {
						available := room - 44
						visible := widths[selected]
						start := selected
						for start > 0 && visible+widths[start-1] <= available {
							start--
							visible += widths[start]
						}
						if start == 0 {
							for i := selected + 1; i < len(labels) && visible+widths[i] <= available; i++ {
								visible += widths[i]
							}
						}
						slot.Grow(0).Basis(min(visible, available)).Width(min(visible, available))
					}
					tabs, next, _ := viewui.ScrollingTabs(c.Key(v.FormToken+":settings-tabs"), slot, strings.Join(labels, "/"), selected, labels, false)
					if tabs.Changed() && next >= 0 && next < len(categories) {
						r.emit(Category, "", categories[next].Value, "button")
					}
					if overflow {
						ui.Column(c).Grow(1)
						ui.MenuButton(c.Key(v.FormToken+":all-categories"), "…", func(menu *ui.Menu) {
							for i, cat := range categories {
								if menu.Item(labels[i]).Checked(i == selected).Chosen() {
									r.report.Actions = append(r.report.Actions, Action{Kind: Category, Scene: v.Scene, Token: v.FormToken, Value: cat.Value, Source: "menu"})
								}
							}
						}).Label(frame.Text("全部分类")).Tooltip(frame.Text("全部分类")).Height(24).Shrink(0)
					}
				})
				var key string
				search, key = r.searchBar(c)
				if searching {
					r.searchResults(c, v.SearchQuery, key)
				}
			}

			if !searching {
				r.searchQuery = ""
				body := ui.Row(c).FillWidth().MinHeight(0).AlignItems(ui.Start).Gap(18)
				if embedded {
					body.Grow(1).AlignItems(ui.Stretch)
				}
				body.Children(func() {
					if !embedded {
						ui.Column(c.Key("categories")).Width(138).Shrink(0).Gap(6).Label(frame.Text("设置分类")).Disabled(v.Git.SettingsBusy).Children(func() {
							for _, category := range settingsview.Categories() {
								button := ui.Button(c.Key(v.FormToken+":"+category.Value), frame.Text(category.Label)).FillWidth()
								if category.Value == settingsview.NormalizeCategory(v.Category) {
									button.Background(c.Theme().Selection)
								}
								if button.Clicked() {
									r.emit(Category, "", category.Value, "button")
								}
							}
						})
					}
					scroll := ui.Scroll(c.Key(v.Category)).TrackScroll(&r.scroll).Grow(1).MinWidth(0).MinHeight(0).
						Padding(0, 12, 0, 0).Label(frame.Text("阅读设置选项")).Disabled(v.Git.SettingsBusy)
					if embedded {
						scroll.FillHeight()
					} else {
						limit := float32(430)
						if v.Category == "reading" {
							limit = 600
						}
						scroll.Height(min(limit, max(float32(80), height-225)))
					}
					scroll.Children(func() {
						ui.Column(c).FillWidth().Gap(12).Children(func() {
							for _, category := range settingsview.Categories() {
								if category.Value != settingsview.NormalizeCategory(v.Category) {
									continue
								}
								if !embedded {
									ui.Text(c, frame.Text(category.Label)).Bold().FontSize(15)
								}
								if category.Tooltip != "" {
									ui.Text(c, frame.Text(category.Tooltip)).FontSize(12).TextColor(c.Theme().TextMuted).FillWidth()
								}
								break
							}
							if v.Category == "reading" {
								r.readingFields(c, frame, embedded && width >= 910)
								return
							}
							if v.Category == "typefaces" && width >= 630 {
								r.typefaces(c, frame)
								return
							}
							if v.Category == "list-hover" {
								r.hoverGroups(c, frame, width >= 735)
								return
							}
							for _, field := range frame.Fields() {
								if v.Category != "" && field.Category != v.Category {
									continue
								}
								if field.Header != "" {
									ui.Text(c, field.Header).Bold().Padding(8, 0, 0, 0)
								}
								var row ui.Element
								if field.Standalone {
									row = ui.Column(c.Key(field.Name)).FillWidth().Children(func() { r.field(c, field) })
								} else {
									row = r.row(c.Key(field.Name+":row"), field.Label, func() {
										r.field(c, field)
									})
								}
								r.highlight(c, row, field.Name, v)
								if field.Kind == settingsview.Number && field.Invalid {
									ui.Text(c, field.Tooltip).FontSize(11).TextColor(c.Theme().Danger).FillWidth().Padding(0, 0, 0, widthForLabel(c)+10)
								}
								if field.Name == "autoUpdateCheckIntervalHours" {
									ui.Row(c.Key("update-check")).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
										ui.Text(c, v.UpdateResult).FontSize(12).TextColor(c.Theme().TextMuted).Width(widthForLabel(c)).SingleLine().Ellipsis("…").Tooltip(v.UpdateResult).Shrink(0)
										if ui.Button(c.Key("check-now"), v.UpdateCheckLabel).Shrink(0).Tooltip(v.UpdateCheckReason).Disabled(v.UpdateCheckReason != "").Clicked() {
											r.emit(CheckUpdates, "", "", "button")
										}
									})
								}
								if field.Name == "automationEnabled" && v.CLIInstance != "" {
									ui.Text(c, v.CLIStatus+" · "+v.CLIHint).FontSize(12).FillWidth()
									ui.Text(c, frame.Text("实例 ID")+"  "+v.CLIInstance).FontSize(11).Selectable().FillWidth()
									ui.Text(c, v.CLIPath).FontSize(11).Selectable().FillWidth()
									ui.Row(c.Key("cli-agent")).Gap(8).FillWidth().AlignItems(ui.Center).Children(func() {
										if r.quiet(c.Key(v.FormToken+":cli-agent-copy"), frame.Text("复制给 AI")).Disabled(v.CLIPath == "").Clicked() {
											r.emit(AgentCopy, "", "", "button")
										}
										if r.quiet(c.Key(v.FormToken+":cli-copy"), frame.Text("复制状态命令")).Disabled(v.CLIPath == "").Clicked() {
											r.emit(AutomationCopy, "", "", "button")
										}
									})
									ui.Text(c, frame.Text("可在本机或通过 SSH 连接当前实例。")).FontSize(11).FillWidth()
								}
								if field.Name == "cliFeedback" {
									ui.Text(c, frame.Text("本机内存保留最近 200 次调用摘要，主动反馈不限条数。分享前请检查反馈文字。关闭对应开关即清除，停用连接或退出全部清空。")).FontSize(11).FillWidth()
									if v.CLIUsageStatus != "" {
										ui.Row(c.Key("cli-report-summary")).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
											ui.Text(c, v.CLIUsageStatus).FontSize(11).FillWidth()
											if v.CLIReport != "" {
												if r.quiet(c.Key((Action{Kind: UsageReport, Value: "clear"}).controlKey(v, ":cli-report-clear")), frame.Text("清空记录")).Clicked() {
													r.emit(UsageReport, "", "clear", "button")
												}
											}
										})
										ui.Row(c.Key("cli-report")).Gap(6).FillWidth().AlignItems(ui.Center).Children(func() {
											label, kind := "查看报告", "show"
											if v.CLIReport != "" {
												label, kind = "收起报告", "hide"
											}
											if r.quiet(c.Key(v.FormToken+":cli-report-"+kind), frame.Text(label)).Clicked() {
												r.emit(UsageReport, "", kind, "button")
											}
											if r.quiet(c.Key((Action{Kind: UsageCopy}).controlKey(v, ":cli-usage-copy")), frame.Text("复制使用报告")).Clicked() {
												r.emit(UsageCopy, "", "", "button")
											}
										})
										if v.CLIReport != "" {
											ui.Text(c, v.CLIReport).Selectable().FontSize(11).FillWidth()
										}
									}
								}
								if field.Name == "gitExecutable" {
									r.git(c)
								}
							}
							if v.Category == "diagnostics" {
								ui.Text(c, frame.Text("关闭保存不会立即删除旧日志；可在控制台清空。详细内容默认关闭，导出前请检查。")).FontSize(11).FillWidth()

							}
						})
					})
				})
			}
			if v.ValidationMessage != "" {
				link := ui.ButtonBase(c.Key(v.FormToken+":invalid:"+v.InvalidField)).Role(ui.RoleButton).Label(v.ValidationMessage).Tooltip(v.ValidationMessage).Disabled(v.Git.SettingsBusy).FillWidth().Justify(ui.Start).Padding(2, 0)
				link.Children(func() {
					ui.Text(c, v.ValidationMessage+"  ›").FontSize(11).TextColor(c.Theme().Danger).SingleLine().Ellipsis("…").MinWidth(0)
				})
				if link.Clicked() && v.InvalidField != "" {
					r.emit(Reveal, "", v.InvalidField, "button")
				}
			}

			if v.Git.SettingsBusy {
				r.job(c)
			}
			ui.Row(c).FillWidth().Shrink(0).Gap(8).AlignItems(ui.Center).Justify(ui.End).Children(func() {
				ui.Text(c, frame.Text("切换分类不会保存或丢弃修改")).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Grow(1)

				if !embedded && ui.Button(c, frame.Text("取消")).Clicked() {
					r.emit(Close, "", "", "button")
				}
				save := ui.PrimaryButton(c.Key(v.FormToken+":apply"), frame.Text("保存")).MinWidth(56).Height(24).Disabled(v.SaveDisabled)
				if v.Style.PrimaryDecorated {
					color := v.Style.Primary
					if save.Hovered() {
						color = v.Style.PrimaryHover
					}
					if save.Pressed() {
						color = v.Style.PrimaryPressed
					}
					save.Background(color).TextColor(v.Style.PrimaryText)
				}
				if !v.AutoLimitValid {
					save.Tooltip(frame.Text("上限可填写 1–1000000000，或选择关闭/无限"))
				}
				if save.Clicked() {
					r.emit(Apply, "", "", "button")
				}
			})
		})
	}
	if embedded {
		draw()
	} else {
		ui.Modal(c, &open, draw)
	}
	if v.Open && !open {
		r.emit(Close, "", "", "internal")
	}
	// Native draft changes emitted while drawing the form precede search.
	if search != v.SearchQuery {
		r.emit(Search, "", search, "button")
	}
	r.report.HasReading = v.Open && !searching
	r.report.X, r.report.Y = r.scroll.X, r.scroll.Y
	report := r.report
	r.report = Report{}
	return report
}
func (r *Runtime) Reading() (string, settingsview.Reading, bool) {
	if r == nil || !r.mounted {
		return "", settingsview.Reading{}, false
	}
	return r.scene, settingsview.Reading{X: r.scroll.X, Y: r.scroll.Y, Version: r.version}, true
}

func (r *Runtime) typefaces(c *ui.Context, frame settingsview.Snapshot) {
	fields := frame.Fields()
	for i, field := range fields {
		if field.Region == "" || i+1 >= len(fields) {
			continue
		}
		size := fields[i+1]
		row := r.row(c.Key(field.Name+":row"), field.Region, func() { r.field(c, field); r.field(c, size) })
		v := frame.Values()
		if v.RevealedField == size.Name {
			r.highlight(c, row, size.Name, v)
		} else {
			r.highlight(c, row, field.Name, v)
		}
	}
}

func (r *Runtime) hoverGroups(c *ui.Context, frame settingsview.Snapshot, wide bool) {
	groups := [3][]settingsview.Field{}
	for _, field := range frame.Fields() {
		if field.Category != "list-hover" {
			continue
		}
		i := 0
		switch field.HoverGroup {
		case "navigation":
			i = 1
		case "management":
			i = 2
		}
		groups[i] = append(groups[i], field)
	}
	section := func(i int) {
		ui.Column(c.Key("hover-group" + strconv.Itoa(i))).FillWidth().Gap(9).Children(func() {
			ui.Text(c, frame.Text([3]string{"阅读列表", "导航与查找", "管理面板"}[i])).Bold()
			for _, field := range groups[i] {
				row := ui.Row(c.Key(field.Name + ":row")).FillWidth().Children(func() { r.field(c, field) })
				r.highlight(c, row, field.Name, frame.Values())
			}
		})
	}
	if !wide {
		section(0)
		section(1)
		section(2)
		return
	}
	ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Basis(0).Grow(1).MinWidth(0).Gap(16).Children(func() { section(0); section(1) })
		ui.Column(c).Basis(0).Grow(1).MinWidth(0).Children(func() { section(2) })
	})
}

func widthForLabel(c *ui.Context) float32 {
	return min(float32(155), max(float32(75), (c.Root().Bounds().W-230)*0.38))
}
