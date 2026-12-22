// Package detailui owns workspace layout, split previews and commit metadata UI.
package detailui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/detailview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"
)

type Action struct {
	Scene, Token, Key, Source, Panel string
	Size                             float32
}
type Pose struct {
	Version           uint64
	Scene, DocumentID string
	X, Y              float32
	Ready             bool
}
type Report struct {
	Scene, Token string
	Actions      []Action
}

// Slots are native elements of this frame only. The host attaches already
// isolated renderers through immediate Element.Children, never a UI callback.
type Slots struct{ Header, Content, History, Detail, Files, Body, Comments ui.Element }

const (
	headerAvatarSize float32 = 18
	infoAvatarSize   float32 = 30
	// Below this width the version line moves under the people.
	infoWideMinWidth float32 = 760
)

type nativeInfo struct {
	scene, document string
	version         uint64
	scroll          ui.ScrollState
	ready           bool
}
type splitDraft struct {
	value, applied float32
	pending        bool
	token          string
}
type Runtime struct {
	info    map[string]*nativeInfo
	opening map[string]detailview.Snapshot
}

func New() *Runtime {
	return &Runtime{info: map[string]*nativeInfo{}, opening: map[string]detailview.Snapshot{}}
}
func Begin(c *ui.Context) Slots {
	s := Slots{}
	ui.Column(c).Fill().Children(func() {
		s.Header = ui.Column(c).FillWidth().Shrink(0)
		s.Content = ui.Column(c).Grow(1).FillWidth().MinWidth(0).MinHeight(0)
	})
	return s
}
func (r *Runtime) Release(active []string) {
	for scene := range r.info {
		keep := false
		for _, wanted := range active {
			keep = keep || wanted == scene
		}
		if !keep {
			delete(r.info, scene)
		}
	}
	// Menus keep only their original immutable frame until selection or unmount.
	for key, frame := range r.opening {
		keep := false
		for _, wanted := range active {
			keep = keep || wanted == frame.Values().Scene
		}
		if !keep {
			delete(r.opening, key)
		}
	}
}
func (r *Runtime) Reading(scene string) (Pose, bool) {
	p := r.info[scene]
	if p == nil {
		return Pose{}, false
	}
	return Pose{Version: p.version, Scene: p.scene, DocumentID: p.document, X: p.scroll.X, Y: p.scroll.Y, Ready: p.ready}, true
}

type Source struct {
	runtime *Runtime
	scene   string
}

func (r *Runtime) Source(scene string) Source { return Source{runtime: r, scene: scene} }
func (s Source) Read() (Pose, bool) {
	if s.runtime == nil {
		return Pose{}, false
	}
	return s.runtime.Reading(s.scene)
}
func emit(report *Report, key, source string) {
	if key != "" {
		report.Actions = append(report.Actions, Action{Scene: report.Scene, Token: report.Token, Key: key, Source: source})
	}
}
func button(c *ui.Context, control detailview.Control, icon *ui.SVG, scope string, readingVersion uint64) ui.Element {
	key := struct {
		Scope, Key     string
		ReadingVersion uint64
	}{scope, control.Key, readingVersion}
	if icon == nil {
		return ui.Button(c.Key(key), control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled).Selected(control.Selected)
	}
	b := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled).Selected(control.Selected).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	} else if control.Marker.A != 0 {
		b.Background(control.Marker)
	}
	b.Children(func() { ui.Icon(c, icon).Size(14, 14).Shrink(0).TextColor(control.IconColor) })
	return b
}
func split(c *ui.Context, panel, scene, token string, shown, applied float32, vertical bool, report *Report) (ui.Element, ui.Element) {
	root := ui.Column(c.Key(struct{ Scene, Panel string }{scene, panel})).Grow(1).FillWidth().MinWidth(0).MinHeight(0)
	draft := ui.Local(root, "split", func() splitDraft { return splitDraft{value: shown, applied: applied, token: token} })
	if draft.applied != applied || draft.token != token {
		draft.value, draft.applied, draft.pending, draft.token = shown, applied, false, token
	}
	var first, second ui.Element
	root.Children(func() {
		// These closures assemble native slots only; no host callback enters UI.
		a := func() { first = ui.Column(c).Fill().MinWidth(0).MinHeight(0) }
		b := func() { second = ui.Column(c).Fill().MinWidth(0).MinHeight(0) }
		var element ui.Element
		if vertical {
			element = ui.SplitVertical(c, &draft.value, a, b)
		} else {
			element = ui.Split(c, &draft.value, a, b)
		}
		element.Fill().Label("layout-resize/" + panel)
		if panel == "commit-info" {
			element.SplitLimits(ui.SplitLimits{FirstMin: 100, SecondMin: 80})
		}
		if element.Changed() {
			draft.pending = true
		}
		if !stdwidgets.PointerHeld(c) && draft.pending {
			report.Actions = append(report.Actions, Action{Scene: scene, Token: token, Key: "resize", Source: "button", Panel: panel, Size: max(float32(100), draft.value)})
			draft.pending = false
			draft.value = applied
		} else if !draft.pending {
			draft.value = shown
		}
	})
	return first, second
}
func RenderWorkspace(c *ui.Context, v detailview.Workspace) (Slots, Report) {
	s := Slots{}
	report := Report{Scene: v.Scene, Token: v.Token}
	root := ui.Column(c.Key(v.Scene)).Fill()
	root.Children(func() {
		if v.Restoring {
			if v.RestoreError != "" {
				ui.Text(c, v.RestoreError).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(v.RestoreError)
			}
			ui.Text(c, v.RestorePath).Padding(8)
			return
		}
		if v.Notice != "" {
			ui.Text(c, v.Notice).SingleLine().FillWidth().Tooltip(v.Notice).TextColor(c.Theme().TextMuted).Padding(3, 6)
		}
		if v.HasHistory && v.DetailsHidden {
			s.History = ui.Column(c).Fill()
			return
		}
		if v.HasHistory && !v.DetailFocus && v.CompactHistory {
			// This page-local presentation never publishes a global splitter size.
			s.History = ui.Column(c).FillWidth().Height(116).Shrink(0)
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border).Shrink(0)
			s.Detail = ui.Column(c).Fill().MinHeight(0)
		} else if v.HasHistory && !v.DetailFocus {
			height := v.History
			if h := root.Bounds().H; h > 0 && h < 520 {
				height = min(height, max(float32(100), (h-32)/2))
			}
			// An open discussion needs its editor, the detail header and room
			// for Diff navigation above the bell. Only cap the displayed split.
			if h := root.Bounds().H; v.CommentsOpen && h > 0 {
				height = min(height, max(float32(100), h-286))
			}
			s.History, s.Detail = split(c, "history", v.Scene, v.Token, height, v.History, true, &report)
		} else {
			s.Detail = ui.Column(c).Fill()
		}
		if len(v.MarkLayers) > 0 {
			s.Detail.DrawOver(func(p *ui.Painter, bounds ui.Rect) {
				for _, layer := range v.MarkLayers {
					viewui.PaintOutline(p, bounds, layer, c.Theme().Accent)
				}
			})
		}
	})
	return s, report
}

func (r *Runtime) menu(c *ui.Context, m *ui.Menu, frame detailview.Snapshot, name string, report *Report) {
	chosen := -1
	for i, item := range frame.Menu(name) {
		if item.Separator {
			m.Separator()
			continue
		}
		if m.Item(item.Control.Label).Disabled(item.Control.Disabled).Checked(item.Control.Selected).Chosen() {
			chosen = i
		}
	}
	v := frame.Values()
	key := v.Scene + ":" + name
	if chosen < 0 {
		r.opening[key] = frame
		return
	}
	original, ok := r.opening[key]
	delete(r.opening, key)
	items := original.Menu(name)
	scope := original.Values()
	if !ok || chosen >= len(items) || scope.Scene != v.Scene {
		return
	}
	item := items[chosen]
	if item.Separator || item.Control.Disabled {
		return
	}
	report.Actions = append(report.Actions, Action{Scene: scope.Scene, Token: scope.Token, Key: item.Control.Key, Source: "menu"})
}
func choices(c *ui.Context, frame detailview.Snapshot, group string, segmented bool, report *Report) {
	items := frame.Choices(group)
	if len(items) == 0 {
		return
	}
	names := make([]string, len(items))
	selected := 0
	for i, item := range items {
		names[i] = item.Label
		if item.Selected {
			selected = i
		}
	}
	v := frame.Values()
	key := struct {
		Scene, Document, Group string
		ReadingVersion         uint64
	}{v.Scene, v.DocumentID, group, v.ReadingVersion}
	var e ui.Element
	if segmented {
		e = ui.Segmented(c.Key(key), &selected, names...)
	} else {
		e = ui.Tabs(c.Key(key), &selected, names...)
	}
	if !v.Disabled && e.Changed() && selected >= 0 && selected < len(items) && !items[selected].Disabled {
		emit(report, items[selected].Key, "button")
	}
}

func comparisonSwapButton(c *ui.Context, v detailview.Values, report *Report) {
	// This control belongs to the ordered pair of commits. File reads and
	// metadata updates only change whether a gesture may publish a command.
	key := struct{ Action, Old, New string }{v.Swap.Key, v.Compared[0].OID, v.Compared[1].OID}
	button := ui.Button(c.Key(key), v.Swap.Label).Label(v.Swap.Tooltip).Tooltip(v.Swap.Tooltip).AccessDisabled(v.Swap.Disabled)
	if stdwidgets.GuardedClick(button, v.Swap.Key, !v.Swap.Disabled) {
		emit(report, v.Swap.Key, "button")
	}
}

// identity shows one person of the open commit on two lines beside the avatar.
// A combined identity names both roles, each with its own context menu.
func (r *Runtime) identity(c *ui.Context, frame detailview.Snapshot, index int, report *Report) {
	v := frame.Values()
	info := v.CommitInfo
	line, role := info.Compact[index], []string{"author", "committer"}[index]
	ui.Row(c.Key(struct{ Token, Role string }{v.Token, role})).MinWidth(0).Gap(9).AlignItems(ui.Center).Children(func() {
		v.Avatars.Draw(c, line.Name, line.Email, infoAvatarSize)
		ui.Column(c).MinWidth(0).Gap(2).Children(func() {
			viewui.Typeface(ui.RichText(c, line.Text...).FontSize(13), v.Font, v.FontSize).SingleLine().Ellipsis("…").MinWidth(0).Tooltip(line.Full).ContextMenu(func(m *ui.Menu) {
				r.menu(c, m, frame, role, report)
				if info.Combined {
					m.Submenu(info.Compact[1].Role, func(sub *ui.Menu) { r.menu(c, sub, frame, "committer", report) })
				}
			})
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				for i, person := range info.Compact {
					if i != index && !info.Combined {
						continue
					}
					if i == 1 && info.Combined {
						ui.Text(c, "/").FontSize(11).TextColor(c.Theme().TextMuted)
					}
					key := []string{"author", "committer"}[i]
					ui.Text(c, person.Role).FontSize(11).TextColor(c.Theme().TextMuted).Tooltip(person.Full).ContextMenu(func(m *ui.Menu) { r.menu(c, m, frame, key, report) })
				}
				ui.RichText(c, line.Date...).FontSize(11).TextColor(c.Theme().TextMuted).Margin(0, 0, 0, 4).SingleLine().Tooltip(line.Full)
			})
		})
	})
}

func (r *Runtime) parentLinks(c *ui.Context, frame detailview.Snapshot, report *Report) {
	v := frame.Values()
	for _, parent := range frame.Parents() {
		link := ui.ButtonBase(c.Key(struct{ Token, Key string }{v.Token, parent.Key})).Role(ui.RoleLink).Label(parent.Label).Gap(5).Cursor(ui.CursorPointer).Tooltip(parent.Tooltip).Disabled(v.Disabled).ContextMenu(func(m *ui.Menu) { r.menu(c, m, frame, parent.MenuKey, report) })
		link.Children(func() {
			text := ui.Text(c, parent.Display).Font("monospace").FontSize(11).TextColor(viewui.CommitLinkColor(c.Theme().Dark, false))
			if link.Hovered() || link.FocusVisible() {
				text.Underline()
			}
			if parent.Current != "" {
				ui.Text(c, parent.Current).FontSize(11).TextColor(c.Theme().TextMuted)
			}
		})
		if link.Clicked() {
			emit(report, parent.Key, "button")
		}
	}
}

func (r *Runtime) RenderDetail(c *ui.Context, frame detailview.Snapshot) (Slots, Report) {
	v := frame.Values()
	s := Slots{}
	report := Report{Scene: v.Scene, Token: v.Token}
	p := r.info[v.Scene]
	if p == nil {
		p = &nativeInfo{}
		r.info[v.Scene] = p
	}
	if p.scene != v.Scene || p.document != v.DocumentID || p.version != v.ReadingVersion {
		p.scene, p.document, p.version, p.scroll = v.Scene, v.DocumentID, v.ReadingVersion, ui.ScrollState{X: v.Reading.X, Y: v.Reading.Y}
	}
	if v.Empty {
		if text := frame.Text("empty"); text != "" {
			ui.Text(c, text).TextColor(c.Theme().TextMuted).Padding(8)
		}
		return s, report
	}
	p.ready = true
	area := ui.Column(c.Key(v.Scene)).Fill().Background(v.Background)
	measuredWidth := area.Bounds().W
	if v.Working || len(frame.Choices("stash")) > 0 {
		area.Draw(func(_ *ui.Painter, rect ui.Rect) {
			if rect.W != measuredWidth {
				c.Invalidate()
			}
		})
	}
	area.Children(func() {
		viewui.ToolbarRow(c.Key("detail-toolbar")).Children(func() {
			if v.Working {
				r.workingToolbar(c, frame, area.Bounds().W, &report)
				return
			}
			stash := frame.Choices("stash")
			compactStash := len(stash) > 0 && measuredWidth > 0 && measuredWidth < 620
			leading := func() {
				choices(c, frame, "mode", true, &report)
				label := v.Comparison
				if label == "" || compactStash {
					label = frame.Text("commit")
				}
				if v.Swap.Key != "" {
					for i, row := range v.Compared {
						if i == 1 {
							ui.Text(c, "→").TextColor(c.Theme().TextMuted).Shrink(0)
						}
						viewui.Typeface(ui.Text(c, row.Side+" "+row.Hash).Label(row.Side+" "+row.Hash).Font("monospace").FontSize(11), v.Font, v.FontSize).SingleLine().Ellipsis("…").MaxWidth(102).Tooltip(row.Side + " · " + row.Subject + "\n" + row.OID)
					}
					comparisonSwapButton(c, v, &report)
					label = frame.Text("commit")
				}
				ui.ButtonBase(c.Key("commit-menu")).Label(frame.Text("commit")).Tooltip(v.ComparisonTooltip).Padding(3, 5).Shrink(0).Menu(func(m *ui.Menu) { r.menu(c, m, frame, "commit", &report) }).Children(func() {
					viewui.Typeface(ui.Text(c, label+" ▾").Font("monospace").FontSize(11), v.Font, v.FontSize).SingleLine().MaxWidth(210).Ellipsis("…")
				})
				if compactStash {
					current := stash[0].Label
					for _, item := range stash {
						if item.Selected {
							current = item.Label
						}
					}
					ui.MenuButton(c.Key("stash-scope:"+v.Token), current, func(m *ui.Menu) {
						for _, item := range stash {
							if m.Item(item.Label).Checked(item.Selected).Disabled(item.Disabled || v.Disabled).Chosen() && !item.Disabled && !v.Disabled && !item.Selected {
								report.Actions = append(report.Actions, Action{Scene: v.Scene, Token: v.Token, Key: item.Key, Source: "menu"})
							}
						}
					}).Height(24).Shrink(0).Label(current)
				} else {
					choices(c, frame, "stash", false, &report)
				}
				if v.ParentMenu.Key != "" {
					b := ui.MenuButton(c.Key(struct{ Scene, Name string }{v.Scene, "parent"}), v.ParentMenu.Label, func(m *ui.Menu) { r.menu(c, m, frame, "parent", &report) }).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center)
					if v.MenuDecorated {
						b.Border(1, v.MenuBorder)
					}
				}
			}
			if compactStash && measuredWidth < 385 {
				ui.ScrollHorizontal(c.Key("stash-actions")).Grow(1).MinWidth(0).Height(24).Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(leading)
				})
			} else {
				leading()
			}
			if v.PendingLabel != "" {
				ui.Text(c, v.PendingLabel).FontSize(11).TextColor(c.Theme().TextMuted).Tooltip(v.PendingLabel).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).Shrink(1)
			} else if v.OID != "" && v.Swap.Key == "" && !(compactStash && measuredWidth < 385) {
				summary := ui.Row(c.Key("commit-summary")).Grow(1).MinWidth(0).Height(24).Gap(5).AlignItems(ui.Center).Clip()
				_, _, over := summary.PointerPosition()
				summary.Children(func() {
					viewui.Typeface(ui.Text(c.Key("subject"), v.Subject).Selectable().Bold(), v.Font, v.FontSize).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.Message)
					if over && summary.Bounds().W >= 120 && v.Info.Key != "" && !v.Info.Disabled {
						inline := v.Info
						inline.Tooltip = ""
						if button(c.Key("inline-info"), inline, frame.Icon(inline.Icon), v.DocumentID, v.ReadingVersion).Clicked() {
							emit(&report, v.Info.Key, "button")
						}
					}
				})
				// The open information below already shows the author and time.
				if area.Bounds().W >= 850 && !v.InfoOpen {
					v.Avatars.Draw(c, v.Author, v.AuthorEmail, headerAvatarSize)
					viewui.Typeface(ui.Text(c.Key("author-compact"), v.Author).FontSize(11), v.Font, v.FontSize).Selectable().ContextMenu(func(m *ui.Menu) { m.EditItems(); m.Separator(); r.menu(c, m, frame, "author", &report) }).SingleLine().Ellipsis("…").MaxWidth(120).TextColor(c.Theme().TextMuted).Tooltip(v.AuthorTooltip)
				}
				if area.Bounds().W >= 620 && !v.InfoOpen {
					viewui.Typeface(ui.Text(c.Key("date"), v.Date).Selectable().FontSize(11), v.Font, v.FontSize).Margin(0, 6, 0, 4).TextColor(c.Theme().TextMuted).Tooltip(v.DateTooltip)
				}
			} else if !compactStash {
				ui.Box(c).Grow(1)
			}
			for _, control := range []detailview.Control{v.Comments, v.Info} {
				if control.Key != "" {
					control.Disabled = control.Disabled && !v.Frozen
					icon := frame.Icon(control.Icon)
					if compactStash && control.Key == v.Comments.Key {
						icon = frame.Icon("discussion")
					}
					if button(c, control, icon, v.DocumentID, v.ReadingVersion).Clicked() {
						emit(&report, control.Key, "button")
					}
				}
			}

			if expand := v.Expand; expand.Key != "" {
				expand.Disabled = expand.Disabled && !v.Frozen
				if button(c, expand, frame.Icon(expand.Icon), v.DocumentID, v.ReadingVersion).Clicked() {
					emit(&report, expand.Key, "button")
				}
			}
		})
		if v.CommentsOpen {
			height := min(float32(300), max(float32(170), area.Bounds().H*.45))
			if v.CommentsHeaderOnly {
				height = 36
			}
			s.Comments = ui.Column(c).FillWidth().Shrink(0)
			if v.CommentsFit && !v.CommentsHeaderOnly {
				s.Comments.MaxHeight(height)
			} else {
				s.Comments.Height(height)
			}
		}
		body := func() {
			if v.Error != "" {
				ui.Text(c, v.Error).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(v.Error)
			}
			if v.EmptyChanges != "" {
				ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
					ui.Text(c, v.EmptyChanges).TextColor(c.Theme().TextMuted)
					ui.Row(c).Gap(8).Children(func() {
						if v.Info.Key != "" && !v.InfoOpen && ui.Button(c.Key("empty-info"), v.Info.Label).Disabled(v.Info.Disabled).Clicked() {
							emit(&report, v.Info.Key, "button")
						}
						for _, item := range frame.Choices("mode") {
							if !item.Selected && ui.Button(c.Key("empty-tree"), item.Label).Disabled(item.Disabled).Clicked() {
								emit(&report, item.Key, "button")
							}
						}
					})
				})
				return
			}
			if v.ListOnly {
				s.Files = ui.Column(c.Key("files-only")).Fill()
				return
			}
			if v.FilesHidden {
				s.Body = ui.Column(c).Fill()
				return
			}
			width := v.Files
			if w := area.Bounds().W; w > 0 && w < 900 {
				width = min(width, max(float32(100), w*.28))
			}
			s.Files, s.Body = split(c, "files", v.Scene, v.Token, width, v.Files, false, &report)
		}
		if !v.InfoOpen || v.OID == "" {
			ui.Box(c).FillWidth().Height(1).Shrink(0).Background(c.Theme().Border).Label(frame.Text("separator"))
			body()
			return
		}
		height := v.CommitInfoHeight
		if height == 0 {
			height = min(float32(220), max(float32(100), area.Bounds().H*.35))
		}
		var infoSlot, bodySlot ui.Element
		if v.Metadata.Key != "" && !v.Metadata.Selected {
			infoSlot = ui.Column(c).FillWidth().Height(88).Shrink(0)
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border).Shrink(0)
			bodySlot = ui.Column(c).Fill().MinHeight(0)
		} else {
			infoSlot, bodySlot = split(c, "commit-info", v.Scene, v.Token, height, v.CommitInfoHeight, true, &report)
		}
		infoSlot.Children(func() {
			ui.Scroll(c.Key(v.DocumentID)).Label(frame.Text("info-body")).TrackScroll(&p.scroll).Fill().MinHeight(0).Padding(8, 10).Selectable().Children(func() {
				if v.Swap.Key != "" {
					// Keep both summaries together before the selectable, unabridged records.
					for i, item := range v.ComparedInfo {
						ui.Row(c).FillWidth().Height(22).Gap(7).AlignItems(ui.Center).Children(func() {
							ui.Text(c, v.Compared[i].Side).FontSize(10).Border(1, c.Theme().Border).Padding(1, 4).Radius(3).Shrink(0)
							ui.Text(c, v.Compared[i].Hash).Font("monospace").FontSize(11).TextColor(c.Theme().TextMuted).Tooltip(v.Compared[i].OID).Shrink(0)
							ui.Text(c, v.Compared[i].Subject).Bold().SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1).Tooltip(item.Title)
							if v.Compared[i].Subject != "" && len(item.Info.Author) > 0 {
								ui.Text(c, item.Author).MaxWidth(100).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").Tooltip(item.Author)
								if measuredWidth >= 460 {
									ui.Text(c, item.Date).FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
								}
							}
						})
					}
					if v.Metadata.Key != "" {
						ui.Row(c).AlignItems(ui.Center).Margin(4, 0).Children(func() {
							arrow := "▸ "
							if v.Metadata.Selected {
								arrow = "▾ "
							}
							button := ui.ButtonBase(c.Key("comparison-metadata")).Role(ui.RoleButton).Label(v.Metadata.Label).Disabled(v.Metadata.Disabled).Padding(3, 4).Radius(3)
							if button.Hovered() || button.FocusVisible() {
								button.Background(c.Theme().SurfaceHover)
							}
							button.Children(func() { ui.Text(c, arrow+v.Metadata.Label).FontSize(11).TextColor(c.Theme().TextMuted) })
							if button.Clicked() {
								emit(&report, v.Metadata.Key, "button")
							}
						})
						if !v.Metadata.Selected {
							return
						}
					}
					ui.Box(c).FillWidth().Height(1).Margin(5, 0).Background(c.Theme().Border)
					for i, item := range v.ComparedInfo {
						if i > 0 {
							ui.Box(c).FillWidth().Height(1).Margin(8, 0).Background(c.Theme().Border)
						}
						ui.Text(c, v.Compared[i].Side).Bold().FontSize(11).TextColor(c.Theme().TextMuted)
						for _, line := range [][]ui.Span{item.Info.OID, item.Info.Author, item.Info.Committer} {
							if len(line) == 0 {
								continue
							}
							ui.RichText(c, line...).Font(item.Info.Font).FontSize(item.Info.FontSize).FillWidth()
						}
						for _, parent := range item.Parents {
							ui.Text(c, frame.Text("parent-prefix")+parent).Font(item.Info.Font).FontSize(item.Info.FontSize).FillWidth()
						}
						ui.RichText(c, item.Info.Message...).Font(item.Info.Font).FontSize(item.Info.FontSize).Margin(5, 0, 0, 0).FillWidth()
					}
					return
				}
				info := v.CommitInfo
				versions := func(align ui.Align) {
					ui.Column(c.Key("versions")).Shrink(0).MaxWidth(measuredWidth).Gap(3).AlignItems(align).Children(func() {
						ui.RichText(c, info.OID...).Font("monospace").FontSize(11).TextColor(c.Theme().TextMuted)
						ui.Row(c).Gap(12).Wrap().Children(func() { r.parentLinks(c, frame, &report) })
					})
				}
				wide := area.Bounds().W >= infoWideMinWidth
				ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).Gap(20).Wrap().AlignItems(ui.Center).Children(func() {
						r.identity(c, frame, 0, &report)
						if !info.Combined {
							r.identity(c, frame, 1, &report)
						}
					})
					if wide {
						versions(ui.End)
					}
				})
				if !wide {
					ui.Box(c).Height(6)
					versions(ui.Start)
				}
				ui.Box(c).Height(1).FillWidth().Margin(8, 0).Background(c.Theme().Border)
				ui.RichText(c, info.Message...).Font(info.Font).FontSize(info.FontSize).FillWidth()
			})
		})
		bodySlot.Children(body)
	})
	if v.BodyPlaceholder != "" {
		s.Body.Children(func() { ui.Text(c, v.BodyPlaceholder).TextColor(c.Theme().TextMuted).Padding(12) })
	}

	if v.Disabled {
		report.Actions = nil
	}

	return s, report
}
