// Package shellui owns native root layout, repository tabs and toolbar posture.
package shellui

import (
	"github.com/egoist/mygo/ui"
	"runtime"
	"strings"
	"time"
	"xggit/internal/shellview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"
)

type Action struct {
	Scene, Token, Key, Source string
	Size                      float32
}
type Report struct {
	Scene, Token string
	Actions      []Action
}
type Slots struct {
	Header, Status, Content, Sidebar, Workspace, Activity ui.Element
	Width, ActivityWidth                                  float32
	KeepActivityName                                      bool
}
type Runtime struct {
	previewScene                 string
	previewApplied, previewWidth float32
	previewPending               bool
	order                        []shellview.Order
	opening                      map[string]shellview.Header
}
type splitDraft struct {
	value, applied float32
	pending        bool
	token          string
}

func New() *Runtime { return &Runtime{opening: map[string]shellview.Header{}} }
func Begin(c *ui.Context) Slots {
	s := Slots{}
	root := ui.Column(c).Fill()
	s.Width = root.Bounds().W
	width, _ := c.Size()
	root.Children(func() {
		s.Header = ui.Column(c).FillWidth().Shrink(0)
		ui.Box(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border)
		s.Content = ui.Column(c).Grow(1).FillWidth().MinWidth(0).MinHeight(0)
		s.Status = ui.Column(c).Absolute().Right(12).Bottom(12).MaxWidth(min(360, max(180, width-24))).AlignItems(ui.End)
	})
	return s
}
func TitleHeight(bar ui.TitleBar) float32 {
	minimum := float32(38)
	if runtime.GOOS == "darwin" {
		minimum = 32
	}
	return max(minimum, bar.Height)
}
func emit(report *Report, key, source string) {
	if key != "" {
		report.Actions = append(report.Actions, Action{Scene: report.Scene, Token: report.Token, Key: key, Source: source})
	}
}
func button(c *ui.Context, control shellview.Control, icon *ui.SVG, slot string) ui.Element {
	b := ui.ButtonBase(c.Key(slot)).Role(ui.RoleButton).Label(control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	if icon != nil {
		b.Children(func() { ui.Icon(c, icon).Size(14, 14).Shrink(0).TextColor(control.Color) })
	} else {
		b.Children(func() { ui.Text(c, control.Label) })
	}
	return b
}
func headerClick(c *ui.Context, frame shellview.Header, control shellview.Control, slot string, width float32) bool {
	b := button(c, control, frame.Icon(control.Icon), slot).Width(width)
	return stdwidgets.GuardedClick(b, frame.Values().Token+":"+control.Key, !control.Disabled)
}
func compact(c *ui.Context, repos []shellview.Repository, width float32, bar ui.TitleBar, font string, size float32) bool {
	if len(repos) < 2 || width <= 0 {
		return false
	}
	needed := bar.Left + bar.Right + 112
	for _, repo := range repos {
		w, _ := c.MeasureText(0, ui.Span{Text: repo.Title, Weight: 600, Font: font, Size: size})
		needed += w + 2*c.Theme().Space(3) + c.Theme().Space(1)
	}
	return needed > width
}
func toggleWidth(left, inset float32) float32 {
	if left < inset+120 {
		return 18
	}
	return 26
}
func activityWidth(left, inset float32, toggle bool) float32 {
	space := left - inset - 22
	if toggle {
		space -= toggleWidth(left, inset) + 5
	}
	return max(float32(0), space)
}
func (r *Runtime) menu(m *ui.Menu, frame shellview.Header, name string, report *Report) {
	v := frame.Values()
	chosen := -1
	switch name {
	case "repos":
		for i, repo := range frame.Repositories() {
			if m.Item(repo.Title).Checked(repo.Key == v.Active).Chosen() {
				chosen = i
			}
		}
	case "close":
		if m.Item(v.Close.Label).Disabled(v.Close.Disabled).Chosen() {
			chosen = 0
		}
	case "app", "open":
		items := headerMenuItems(frame, name)
		for i := 0; i < len(items); {
			item := items[i]
			if item.Submenu != "" {
				start := i
				for i < len(items) && items[i].Submenu == item.Submenu {
					i++
				}
				end := i
				m.Submenu(item.Submenu, func(child *ui.Menu) {
					for j := start; j < end; j++ {
						entry := items[j]
						if child.Item(entry.Control.Label).Disabled(entry.Control.Disabled).Checked(entry.Checked).Chosen() {
							chosen = j
						}
					}
				})
				continue
			}
			if item.Separator {
				m.Separator()
			} else if m.Item(item.Control.Label).Disabled(item.Control.Disabled).Checked(item.Checked).Chosen() {
				chosen = i
			}
			i++
		}
	}
	if chosen < 0 {
		r.opening[name] = frame
		return
	}
	original, ok := r.opening[name]
	delete(r.opening, name)
	if !ok {
		return
	}
	scope := original.Values()
	key := ""
	switch name {
	case "repos":
		repos := original.Repositories()
		if chosen < len(repos) {
			key = repos[chosen].Activate
		}
	case "close":
		if !scope.Close.Disabled {
			key = scope.Close.Key
		}
	case "app", "open":
		items := headerMenuItems(original, name)
		if chosen < len(items) && !items[chosen].Control.Disabled {
			key = items[chosen].Control.Key
		}
	}
	if key != "" {
		report.Actions = append(report.Actions, Action{Scene: scope.Scene, Token: scope.Token, Key: key, Source: "menu"})
	}
}

func headerMenuItems(frame shellview.Header, name string) []shellview.MenuItem {
	if name == "open" {
		return frame.OpenMenu()
	}
	return frame.Menu()
}

// repositoryClose appears with the pointer in the space after the title. It is
// always mounted, so it never changes a tab's width or identity.
func (r *Runtime) repositoryClose(c *ui.Context, frame shellview.Header, repo shellview.Repository, tab ui.Element, textRight float32, report *Report) {
	b := ui.ButtonBase(c.Key("close-repository")).Role(ui.RoleButton).Label(repo.Close.Label).Tooltip(repo.Close.Label + " · " + repo.Title).Disabled(repo.Close.Disabled).
		Absolute().Left(textRight).Top(0).Bottom(0).Width(repositoryCloseWidth).AlignItems(ui.Center).Justify(ui.Center)
	b.Hidden(!tab.Hovered() && !b.Hovered() && !b.Pressed())
	ink := c.Theme().TextMuted
	if b.Hovered() {
		ink = c.Theme().Text
	}
	b.Children(func() { ui.Icon(c, frame.Icon(repo.Close.Icon)).Size(11, 11).Shrink(0).TextColor(ink) })
	if stdwidgets.GuardedClick(b, frame.Values().Token+":"+repo.Close.Key, !repo.Close.Disabled) {
		emit(report, repo.Close.Key, "button")
	}
}

const repositoryCloseWidth float32 = 14

func (r *Runtime) RenderHeader(c *ui.Context, frame shellview.Header) (Slots, Report) {
	v := frame.Values()
	report := Report{Scene: v.Scene, Token: v.Token}
	slots := Slots{}
	bar := c.TitleBar()
	sidebar := v.HasRepository && !v.SidebarHidden
	left := v.Sidebar
	if r.previewPending && r.previewScene == v.Scene && r.previewApplied == v.Sidebar {
		left = r.previewWidth
	}
	if v.Width > 0 {
		left = min(left, max(float32(140), v.Width-320))
	}
	if !sidebar {
		left = bar.Left + 94
	}
	title := ui.Row(c.Key(v.Scene)).FillWidth().MinWidth(0).Height(max(TitleHeight(bar), v.FontSize+16)).Shrink(0).Background(v.Background).DragWindow().Label(frame.Text("title"))
	title.Children(func() {
		leading := ui.Row(c).Width(left).Shrink(0).FillHeight().MinWidth(0).Padding(0, 8, 0, bar.Left+14).Gap(5).AlignItems(ui.Center)
		if sidebar {
			leading.Background(v.SidebarBackground)
		}
		leading.Children(func() {
			toggle := v.HasRepository && activityWidth(left, bar.Left, true) >= 16
			if space := activityWidth(left, bar.Left, toggle); space >= 16 {
				slots.Activity = ui.Row(c).Width(space).Height(max(24, v.FontSize+8)).Shrink(0).AlignItems(ui.Center)
				slots.ActivityWidth, slots.KeepActivityName = space, !sidebar
			}
			if toggle && headerClick(c, frame, v.Toggle, "sidebar", toggleWidth(left, bar.Left)) {
				emit(&report, v.Toggle.Key, "button")
			}
		})
		if sidebar {
			ui.Box(c).Width(1).FillHeight().Shrink(0).Background(c.Theme().Border).Label(frame.Text("seam"))
		}
		available := v.Width - left - 1
		padding, gap, actionWidth, menuPadding := float32(8), float32(4), float32(26), float32(7)
		if len(frame.Repositories()) > 1 && available-bar.Right < 200 {
			// Keep the active repository readable alongside the fixed actions.
			padding, gap, actionWidth, menuPadding = 3, 2, 20, 2
		}
		ui.Row(c).Grow(1).Basis(0).MinWidth(0).FillHeight().Padding(0, bar.Right+padding, 0, padding).Gap(gap).AlignItems(ui.Center).Children(func() {
			ranked := frame.Order()
			extra := float32(min(len(ranked), max(0, int((available-320)/30)))) * 30
			repos := frame.Repositories()
			if len(repos) > 0 {
				names := make([]string, len(repos))
				locations := ""
				selected := 0
				for i, repo := range repos {
					names[i] = repo.Title
					if locations != "" {
						locations += "\n"
					}
					locations += repo.Title + "\n" + repo.Location
					if repo.Key == v.Active {
						selected = i
					}
				}
				var tabs ui.Element
				key := struct{ Scene, Roster string }{v.Scene, v.Roster}
				if available < viewui.WideTabBarMinWidth && compact(c, repos, available-extra-60, ui.TitleBar{Right: bar.Right}, v.Font, v.FontSize) {
					tabs = ui.MenuButton(c.Key(key), names[selected], func(m *ui.Menu) { r.menu(m, frame, "repos", &report) }).Label(names[selected]).Height(max(24, v.FontSize+10)).Padding(2, menuPadding).Gap(gap).AlignItems(ui.Center).MaxWidth(min(float32(200), max(float32(40), available-extra-bar.Right-2*padding-5*actionWidth-6*gap))).MinWidth(0).Shrink(1).Clip()
					viewui.Typeface(tabs, v.Font, v.FontSize)
					if v.MenuDecorated {
						tabs.Border(1, v.MenuBorder)
					}
					ui.Box(c).Grow(1).MinWidth(0)
				} else {
					slot := viewui.TypefaceColumn(c.Key("repo-tabs-scroll"), v.Font, v.FontSize).Grow(1).Basis(0).FillHeight().MinWidth(0).Shrink(1)
					control, candidate, _ := viewui.ScrollingTabs(c, slot, v.Roster, selected, names, false, func(tab ui.Element, i int) {
						textRight := viewui.TabTextRight(c, names[i], i == selected)
						tab.Children(func() { r.repositoryClose(c, frame, repos[i], tab, textRight, &report) })
					})
					tabs = control.FillHeight().MinHeight(0)
					if tabs.Changed() && candidate >= 0 && candidate < len(repos) {
						emit(&report, repos[candidate].Activate, "button")
					}
				}
				tabs.Tooltip(locations)
				tabs.ContextMenu(func(m *ui.Menu) { r.menu(m, frame, "close", &report) })
			}
			button(c, v.Open, frame.Icon(v.Open.Icon), "open").Width(actionWidth).Menu(func(m *ui.Menu) { r.menu(m, frame, "open", &report) })
			if !v.HasRepository {
				ui.Box(c).Grow(1).MinWidth(0)
			}
			r.order = frame.Order()
			count := min(len(r.order), max(0, int((available-320)/30)))
			visible := r.order[:count]
			if count > 0 {
				ui.Box(c).Width(1).Height(12).Shrink(0).Background(c.Theme().Border)
			}
			for _, item := range visible {
				control := frame.Toolbar(item.ID)
				if control.Key == "" {
					continue
				}

				if headerClick(c, frame, control, item.ID, 26) {
					emit(&report, control.Key, "button")
				}
			}
			if headerClick(c, frame, v.Navigate, "navigate", actionWidth) {
				emit(&report, v.Navigate.Key, "button")
			}
			if v.Details.Key != "" && headerClick(c, frame, v.Details, "details", actionWidth) {
				emit(&report, v.Details.Key, "button")
			}
			button(c, v.Menu, frame.Icon(v.Menu.Icon), "menu").Width(actionWidth).Menu(func(m *ui.Menu) { r.menu(m, frame, "app", &report) })
		})
	})
	return slots, report
}
func RenderStatus(c *ui.Context, v shellview.Status) Report {
	report := Report{Scene: v.Scene, Token: v.Token}
	root := ui.Column(c.Key("notifications")).MinWidth(0).AlignItems(ui.End).Gap(6)
	const automatic, expanded, collapsed = "automatic", "expanded", "collapsed"
	display := ui.Local(root, "display", func() string { return automatic })
	lastUpdate := ui.Local(root, "last-update", func() string { return "" })
	root.Children(func() {
		if *display == expanded && root.PressedOutside() {
			*display = collapsed
		}
		if v.Active.Action.Key != "" && v.Active.ID != *lastUpdate {
			*lastUpdate = v.Active.ID
			if *display == collapsed {
				*display = automatic
			}
		}
		action := func(control shellview.Control) {
			if control.Key != "" && ui.Button(c.Key(control.Key), control.Label).Shrink(0).Height(23).Clicked() {
				emit(&report, control.Key, "button")
				*display = collapsed
			}
		}
		showActive := *display != collapsed && v.Active.ID != ""
		showHistory := *display == expanded
		// Keep the idle corner hit area as small as the bell. A copy acknowledgement
		// doesn't need to cover the same width as an expanded notification history.
		width, _ := c.Size()
		switch {
		case showHistory || v.ProgressLabel != "" || showActive && (v.Active.Failure || v.Active.Copy.Key != "" || v.Active.Action.Key != ""):
			root.Width(min(360, max(180, width-24)))
		case showActive:
			root.Width(128)
		default:
			root.Width(28)
		}
		if showActive && v.Seconds > 0 {
			c.After(time.Duration(float64(v.Seconds) * float64(time.Second)))
		}
		if showActive || showHistory {
			ui.Column(c).FillWidth().MinWidth(0).Padding(8).Gap(6).Radius(7).Background(c.Theme().Surface).Border(1, c.Theme().Border).Children(func() {
				if showHistory {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Text(c, v.Title).Bold().Grow(1)
						if v.ClearRead.Key != "" && ui.Button(c.Key(v.ClearRead.Key), v.ClearRead.Label).Height(23).Clicked() {
							emit(&report, v.ClearRead.Key, "button")
						}
					})

					if len(v.History) == 0 {
						ui.Text(c, v.EmptyLabel).TextColor(c.Theme().TextMuted)
					}
				}
				if showActive {
					ui.Row(c.Key(v.Active.ID)).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
						color := c.Theme().Text
						if v.Active.Failure {
							color = c.Theme().Danger
						}
						ui.Text(c, v.Active.Message).Selectable().Grow(1).MinWidth(0).MaxHeight(44).Clip().TextColor(color).Tooltip(v.Active.Message)
						action(v.Active.Action)
						if v.Active.Copy.Key != "" && button(c, v.Active.Copy, v.CopyIcon, v.Token+":"+v.Active.Copy.Key).Clicked() {
							emit(&report, v.Active.Copy.Key, "button")
						}
						if button(c, v.Close, v.CloseIcon, v.Token+":"+v.Close.Key).Clicked() {
							emit(&report, v.Close.Key, "button")
						}
					})
				}
				if showHistory && len(v.History) > 0 {
					if showActive && (len(v.History) > 1 || v.History[0].ID != v.Active.ID) {
						ui.Text(c, v.HistoryLabel).FontSize(10).TextColor(c.Theme().TextMuted)
					}
					_, height := c.Size()
					ui.Scroll(c.Key("notification-history")).Label(v.HistoryLabel).FillWidth().MaxHeight(min(240, max(64, height/2))).Children(func() {
						ui.Column(c).FillWidth().Gap(8).Children(func() {
							for i := len(v.History) - 1; i >= 0; i-- {
								entry := v.History[i]
								if showActive && entry.ID == v.Active.ID {
									continue
								}
								ui.Row(c.Key(entry.ID)).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Start).Children(func() {
									ui.Text(c, entry.Date).Padding(4, 0, 0, 0).FontSize(10).TextColor(c.Theme().TextMuted).Shrink(0)
									details := ui.Column(c).Grow(1).MinWidth(0).Padding(3, 0, 0, 0)
									details.Children(func() {
										if entry.Summary == "" {
											body, path, hasPath := strings.Cut(entry.Message, "\n")
											if hasPath && !strings.Contains(path, "\n") && strings.Contains(path, "/") && !strings.Contains(path, "://") {
												ui.Text(c, body).FillWidth().Selectable()
												viewui.MiddleText(c, path, 11).TextColor(c.Theme().TextMuted).Tooltip(entry.Message)
											} else {
												ui.Text(c, entry.Message).FillWidth().Selectable()
											}
											return
										}
										open := ui.Local(details, "details", func() bool { return false })
										ui.Row(c).FillWidth().MinWidth(0).Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
											ui.Text(c, entry.Summary).Grow(1).MinWidth(0)
											label, icon := v.DetailsLabel, v.DetailsClosedIcon
											if *open {
												label, icon = v.HideDetailsLabel, v.DetailsOpenIcon
											}
											toggle := ui.ButtonBase(c.Key("details-toggle")).Role(ui.RoleButton).Label(label).Tooltip(label).Shrink(0).Padding(2, 3).Gap(3).Radius(3).AlignItems(ui.Center)
											if toggle.Hovered() || toggle.FocusVisible() {
												toggle.Background(c.Theme().SurfaceHover)
											}
											toggle.Children(func() {
												ui.Icon(c, icon).Size(12, 12).TextColor(c.Theme().TextMuted)
												ui.Text(c, v.DetailsText).FontSize(10).TextColor(c.Theme().TextMuted)
											})
											if toggle.Clicked() {
												*open = !*open
											}
										})
										if *open {
											ui.Row(c).FillWidth().MinWidth(0).Padding(3, 5).Gap(8).Children(func() {
												ui.Box(c).Width(2).Height(16).Shrink(0).Background(c.Theme().Border)
												ui.Text(c, entry.Message).Selectable().Grow(1).MinWidth(0).FontSize(11).TextColor(c.Theme().TextMuted)
											})
										}
									})
									action(entry.Action)
									if entry.Copy.Key != "" && button(c, entry.Copy, v.CopyIcon, v.Token+":"+entry.Copy.Key).Clicked() {
										emit(&report, entry.Copy.Key, "button")
									}
								})
							}
						})
					})
				}
			})
		}
		label, next := v.Summary, expanded
		if showActive || showHistory {
			label, next = v.Collapse, collapsed
		}
		ui.Row(c).FillWidth().MinWidth(0).Gap(6).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			if v.ProgressLabel != "" {
				ui.Row(c.Key("task-progress")).MinWidth(0).Shrink(1).Height(26).Padding(0, 7).Gap(6).Radius(6).AlignItems(ui.Center).Background(c.Theme().Surface).Border(1, c.Theme().Border).Children(func() {
					ui.Text(c, v.ProgressLabel).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.ProgressLabel)
					for _, action := range []shellview.Control{v.Background, v.HideProgress} {
						if action.Key != "" && ui.Button(c.Key(action.Key), action.Label).Tooltip(action.Tooltip).Height(22).Shrink(0).Clicked() {
							emit(&report, action.Key, "button")
						}
					}
					if v.Cancel.Key != "" && ui.Button(c.Key(v.Cancel.Key), v.Cancel.Label).Tooltip(v.Cancel.Tooltip).Height(22).Shrink(0).Clicked() {
						emit(&report, v.Cancel.Key, "button")
					}
				})
			}
			bell := ui.ButtonBase(c.Key("notification-toggle")).Role(ui.RoleButton).Label(label).Tooltip(v.Summary).Size(28, 26).Shrink(0).Radius(4)
			if bell.Hovered() || bell.FocusVisible() {
				bell.Background(c.Theme().SurfaceHover)
			}
			bell.Children(func() {
				ui.Icon(c, v.BellIcon).Size(18, 18).TextColor(c.Theme().Text)
				if v.UnreadError {
					ui.Text(c, "!").FontSize(10).Bold().TextColor(c.Theme().AccentText).Background(c.Theme().Danger).Radius(6).Size(12, 12).Absolute().Right(0).Top(0)
				} else if v.Unread {
					ui.Box(c).Background(c.Theme().Accent).Radius(4).Size(7, 7).Absolute().Right(1).Top(1)
				}
			})
			if bell.Clicked() {
				*display = next
				if next == expanded && v.ReadHistory.Key != "" {
					emit(&report, v.ReadHistory.Key, "button")
				}
			}
		})
	})
	return report
}
func (r *Runtime) RenderLayout(c *ui.Context, v shellview.Layout) (Slots, Report) {
	s := Slots{}
	report := Report{Scene: v.Scene, Token: v.Token}
	r.previewPending = false
	if v.Unavailable {
		ui.Column(c.Key(v.Scene)).Fill().Padding(16).Gap(10).Children(func() {
			ui.Text(c, v.UnavailableTitle).Bold().FontSize(18)
			ui.Text(c, v.Hint).FillWidth()
			ui.Text(c, v.Path).FontSize(11).FillWidth().TextColor(c.Theme().TextMuted).Tooltip(v.Path)
			ui.Text(c, v.Error).TextColor(c.Theme().Danger).FillWidth().Selectable()
			ui.Row(c).FillWidth().Children(func() {
				if ui.Button(c.Key(struct{ Token, Key string }{v.Token, v.Retry.Key}), v.Retry.Label).Disabled(v.Retry.Disabled).Clicked() {
					emit(&report, v.Retry.Key, "button")
				}
			})
		})
		return s, report
	}
	if !v.HasRepository || v.SidebarHidden {
		s.Workspace = ui.Column(c).Fill()
		return s, report
	}
	root := ui.Column(c.Key(v.Scene)).Fill()
	draft := ui.Local(root, "sidebar", func() splitDraft { return splitDraft{value: v.Sidebar, applied: v.Sidebar, token: v.Token} })
	shown := v.Sidebar
	if w := root.Bounds().W; w > 0 {
		shown = min(shown, max(float32(140), w-320))
	}
	if draft.applied != v.Sidebar || draft.token != v.Token {
		draft.value, draft.applied, draft.pending, draft.token = shown, v.Sidebar, false, v.Token
	}
	root.Children(func() {
		element := ui.Split(c, &draft.value, func() { s.Sidebar = ui.Column(c).Fill() }, func() { s.Workspace = ui.Column(c).Fill() }).Grow(1).FillWidth().Label("layout-resize/sidebar")
		if element.Changed() {
			draft.pending = true
		}
		if !stdwidgets.PointerHeld(c) && draft.pending {
			report.Actions = append(report.Actions, Action{Scene: v.Scene, Token: v.Token, Key: "resize", Source: "button", Size: max(float32(100), draft.value)})
			draft.pending = false
			draft.value = v.Sidebar
		} else if !draft.pending {
			draft.value = shown
		}
		r.previewScene, r.previewApplied = v.Scene, v.Sidebar
		r.previewWidth, r.previewPending = draft.value, draft.pending
	})
	return s, report
}
