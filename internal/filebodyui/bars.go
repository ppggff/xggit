package filebodyui

import "xggit/internal/stdreader"

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"unicode/utf8"
	"xggit/internal/filebodyview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"
)

func (n *native) intent(values filebodyview.Values, target, mode, source string) ReaderAction {
	return ReaderAction{Scene: values.Scene, Token: values.Token, DocumentID: values.DocumentID, Target: target, Mode: mode, Source: source}
}
func (n *native) send(values filebodyview.Values, action ReaderAction) {
	if (!values.Disabled || action.Mode == "control" && !n.frame.Surface().Loading) && n.scene == values.Scene && n.document == values.DocumentID && n.frame.Values().Token == values.Token {
		n.actions = append(n.actions, action)
	}
}
func (n *native) fieldKey(values filebodyview.Values, target, kind string) string {
	key := ""
	switch target {
	case "source":
		if kind == "find" {
			key = values.SourceFindKey
		} else {
			key = values.SourceGoToKey
		}
	case "old":
		if kind == "find" {
			key = values.OldFindKey
		} else {
			key = values.OldGoToKey
		}
	case "new":
		if kind == "find" {
			key = values.NewFindKey
		} else {
			key = values.NewGoToKey
		}
	}
	if key == "" {
		key = values.Scene + "/" + values.DocumentID + "/" + target + "/" + kind
	}
	return key
}
func (n *native) field(c *ui.Context, input ui.Element, values filebodyview.Values, target, kind, value string) {
	n.inputs = append(n.inputs, Input{Key: n.fieldKey(values, target, kind), Element: input})
	composing := ui.Local(input, "filebody-reader-composing", func() bool { return false })
	if values.ReaderFocusSerial != 0 && values.ReaderFocusTarget == target && values.ReaderFocusKind == kind {
		input.Focus().SetTextSelection(0, utf8.RuneCountInString(value))
		n.readerFocusConsumed = values.ReaderFocusSerial
	}
	changed := input.Changed()
	wasComposing := *composing
	*composing = input.Composing()
	for _, key := range readerKeys() {
		mods, code := key.Mods, key.Key
		input.OnShortcut(mods, code, func() {
			if !*composing {
				n.shortcut(values, target, ui.InputEvent{Kind: ui.InputKeyDown, Mods: mods, Key: code})
			}
		})
	}
	input.HandleInput(func(event ui.InputEvent) bool {
		return *composing && event.Kind == ui.InputKeyDown && (event.Key == ui.KeyEnter || event.Key == ui.KeyEscape)
	})
	allSubmitted := input.Shortcut(ui.Alt, ui.KeyEnter)
	previousSubmitted := input.Shortcut(ui.Shift, ui.KeyEnter)
	if (input.Submitted() || allSubmitted || previousSubmitted) && !wasComposing && !input.Composing() {
		action := n.intent(values, target, "goto.apply", "shortcut")
		action.Line, action.HasLine = value, true
		if kind == "find" {
			action.Line, action.HasLine = "", false
			action.Mode = "find.move"
			action.Query, action.HasQuery = value, true
			action.Direction = "next"
			if previousSubmitted {
				action.Direction = "previous"
			}
			if allSubmitted {
				action.Mode = "find.all"
			}
		}
		n.send(values, action)
		return
	}
	if input.Shortcut(0, ui.KeyEscape) && !*composing {
		n.send(values, n.intent(values, target, kind+".close", "shortcut"))
		return
	}
	if changed {
		mode := "goto"
		if kind == "find" {
			mode = "find.edit"
		}
		action := n.intent(values, target, mode, "button")
		if kind == "find" {
			action.Query, action.HasQuery = value, true
		} else {
			action.Line, action.HasLine = value, true
		}
		n.send(values, action)
	}
}
func (n *native) barButton(c *ui.Context, values filebodyview.Values, icon, label string) bool {
	options := n.frame.Options()
	image := options.CloseIcon
	if icon == "up" {
		image = options.UpIcon
	} else if icon == "down" {
		image = options.DownIcon
	}
	b := ui.ButtonBase(c.Key(icon)).Size(20, 20).Shrink(0).Radius(3).KeepFocus().AccessDisabled(values.Disabled).Role(ui.RoleButton).Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() { ui.Icon(c, image).Size(12, 12).TextColor(c.Theme().Text) })
	return stdwidgets.GuardedClick(b, values.Token, !values.Disabled)
}
func (n *native) findPanel(c *ui.Context, bar ui.Element, f *stdreader.FindBar, values filebodyview.Values, target string) {
	labels, t := n.frame.Options().ReaderLabels, c.Theme()
	bar.Column().Gap(3).Padding(4).Background(t.Surface).Border(1, t.Border).Radius(t.Radius)
	bar.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(3).AlignItems(ui.Center).Children(func() {
			key := n.fieldKey(values, target, "find")
			edit := viewui.TextInput(c, key, values.DocumentID+":"+target+":find", *f.Query(), viewui.TextDecoration{})
			input := edit.Element.Grow(1).MinWidth(0).Padding(3, 4).Background(t.Background).Border(1, t.Border).Radius(3).FontSize(t.FontSize - 1).Disabled(values.Disabled).Placeholder(labels.FindText).Label(labels.FindText)
			n.field(c, input, values, target, "find", edit.Value)
			if n.barButton(c, values, "close", labels.CloseFind) {
				n.send(values, n.intent(values, target, "find.close", "button"))
			}
		})
		ui.Row(c).FillWidth().MinWidth(0).Gap(3).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(2).Shrink(0).Children(func() {
				for _, option := range []struct {
					on                bool
					name, text, label string
				}{{*f.CaseSensitive(), "caseSensitive", "Aa", labels.CaseSensitive}, {*f.WholeWord(), "wholeWord", "ab", labels.WholeWord}, {*f.Regexp(), "regexp", ".*", labels.Regexp}, {*f.InSelection(), "inSelection", "[ ]", labels.InSelection}} {
					on := option.on
					button := ui.ToggleBase(c.Key(option.name), &on).Size(20, 20).Shrink(0).Radius(3).KeepFocus().AccessDisabled(values.Disabled).Label(option.label).Tooltip(option.label)
					if on {
						button.Background(t.Accent.Alpha(.2)).TextColor(t.Accent)
					} else if button.Hovered() {
						button.Background(t.SurfaceHover)
					}
					button.Children(func() { ui.Text(c, option.text).FontSize(10) })
					if stdwidgets.GuardedClick(button, values.Token, !values.Disabled) && button.Changed() {
						action := n.intent(values, target, "find.edit", "button")
						action.Option, action.Enabled = option.name, on
						n.send(values, action)
					}
				}
			})
			ui.Row(c).Gap(2).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
				ui.Text(c, f.Status()).Role(ui.RoleStatus).FontSize(10).TextColor(t.TextMuted).SingleLine().MinWidth(0).MaxWidth(70).Clip()
				if n.barButton(c, values, "up", labels.Previous) {
					action := n.intent(values, target, "find.move", "button")
					action.Direction = "previous"
					n.send(values, action)
				}
				if n.barButton(c, values, "down", labels.Next) {
					action := n.intent(values, target, "find.move", "button")
					action.Direction = "next"
					n.send(values, action)
				}
			})
		})
	})
}
func (n *native) gotoPanel(c *ui.Context, bar ui.Element, g *stdreader.GoToLineBar, values filebodyview.Values, target string) {
	labels, t := n.frame.Options().ReaderLabels, c.Theme()
	bar.Column().Gap(3).Padding(4).Background(t.Surface).Border(1, t.Border).Radius(t.Radius)
	bar.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(3).AlignItems(ui.Center).Children(func() {
			key := n.fieldKey(values, target, "goto")
			edit := viewui.TextInput(c, key, values.DocumentID+":"+target+":goto", *g.Text(), viewui.TextDecoration{})
			input := edit.Element.Grow(1).MinWidth(0).Padding(3, 4).Background(t.Background).Border(1, t.Border).Radius(3).FontSize(t.FontSize - 1).Disabled(values.Disabled).Label(labels.GoToText).Placeholder(fmt.Sprintf("1–%d", g.LineCount()))
			n.field(c, input, values, target, "goto", edit.Value)
			if n.barButton(c, values, "close", labels.CloseGoTo) {
				n.send(values, n.intent(values, target, "goto.close", "button"))
			}
		})
		pos := g.Cursor()
		ui.Text(c, fmt.Sprintf("%d / %d · %d", pos.Line+1, g.LineCount(), pos.Col+1)).FontSize(10).TextColor(t.TextMuted).SingleLine().FillWidth().Clip()
	})
}
func (n *native) dockFind(c *ui.Context, anchor ui.Element, bar *stdreader.FindBar, host ui.Element, values filebodyview.Values, target string) {
	anchor.Size(0, 0).PassThrough()
	host.Children(func() {
		panel := ui.Column(c.Key(fmt.Sprintf("%s:find:%s:%d", values.DocumentID, target, anchor.ID()))).FillWidth().MinWidth(0).Role(ui.RoleToolbar)
		n.findPanel(c, panel, bar, values, target)
		n.overlays = append(n.overlays, Input{Key: target, Element: panel})
	})
}
func (n *native) dockGoTo(c *ui.Context, anchor ui.Element, bar *stdreader.GoToLineBar, host ui.Element, values filebodyview.Values, target string) {
	anchor.Size(0, 0).PassThrough()
	host.Children(func() {
		panel := ui.Column(c.Key(fmt.Sprintf("%s:goto:%s:%d", values.DocumentID, target, anchor.ID()))).FillWidth().MinWidth(0).Role(ui.RoleDialog)
		n.gotoPanel(c, panel, bar, values, target)
		n.overlays = append(n.overlays, Input{Key: target, Element: panel})
	})
}
func (n *native) codeView(c *ui.Context, values filebodyview.Values) ui.Element {
	root := ui.Column(c.Key("source")).MinWidth(0).MinHeight(0).Grow(1).FillWidth()
	root.Children(func() {
		dock := ui.Column(c).FillWidth().MinWidth(0).Shrink(0)
		n.code.RenderFindBar = func(c *ui.Context, bar ui.Element, f *stdreader.FindBar) {
			n.dockFind(c, bar, f, dock, values, "source")
		}
		n.code.RenderGoToLine = func(c *ui.Context, bar ui.Element, g *stdreader.GoToLineBar) {
			n.dockGoTo(c, bar, g, dock, values, "source")
		}
		n.code.OnInput = func(event ui.InputEvent) bool { return n.shortcut(values, "source", event) }
		n.code.Bindings = readerKeys()
		for _, key := range readerKeys() {
			mods, code := key.Mods, key.Key
			root.OnShortcut(mods, code, func() { n.shortcut(values, "source", ui.InputEvent{Kind: ui.InputKeyDown, Mods: mods, Key: code}) })
		}
		stdreader.View(c.Key(values.DocumentID), n.code).Bind(&n.viewport).Grow(1).FillWidth().MinHeight(0).DrawOver(func(p *ui.Painter, rect ui.Rect) {
			n.paintMarks(p, rect, c.Theme().Accent)
			if n.document == values.DocumentID && n.readingVersion == values.ReadingVersion && values.Delivery.Kind == "reveal" && values.Delivery.Version == values.ReadingVersion {
				n.deliveryConsumed = values.Delivery.Version
				n.motionPending = false
			}
		})
	})
	return root
}
func (n *native) diffView(c *ui.Context, values filebodyview.Values) ui.Element {
	paintedOptions := n.frame.Options()
	root := ui.Column(c.Key("diff")).MinWidth(0).MinHeight(0).Grow(1).FillWidth()
	root.Children(func() {
		if paintedOptions.DiffSources[0].Label != "" {
			percent := n.diff.SplitWidthPercent()
			if n.diff.Layout != editor.DiffSplit || percent <= 0 || percent >= 100 {
				percent = 50
			}
			ui.Row(c.Key("diff-sources")).FillWidth().MinWidth(0).Shrink(0).Padding(2, 0, 2, n.diff.IndicatorWidth()).AlignItems(ui.Center).Children(func() {
				for i, source := range paintedOptions.DiffSources {
					if i == 1 && n.diff.Layout != editor.DiffSplit {
						ui.Text(c, "→").FontSize(11).TextColor(c.Theme().TextMuted)
					}
					ui.Text(c, source.Label).Tooltip(source.Tooltip).FontSize(11).SingleLine().Ellipsis("…").Basis(0).
						Grow([2]float32{percent, 100 - percent}[i]).MinWidth(0).Shrink(1).Padding(0, 6)
				}
			})
		}
		dock := ui.Row(c).FillWidth().MinWidth(0).Shrink(0).AlignItems(ui.Start).Padding(0, 0, 0, n.diff.IndicatorWidth())
		var hosts [2]ui.Element
		dock.Children(func() {
			if n.diff.Layout == editor.DiffSplit {
				hosts[0] = ui.Column(c).Grow(1).Basis(0).MinWidth(0)
				ui.Box(c).Width(1).Shrink(0)
			}
			hosts[1] = ui.Column(c).Grow(1).Basis(0).MinWidth(0)
		})
		host := func(side editor.DiffSide) (ui.Element, string) {
			if side == editor.DiffOld {
				return hosts[0], "old"
			}
			return hosts[1], "new"
		}
		n.diff.RenderFindBar = func(c *ui.Context, bar ui.Element, f *stdreader.FindBar) {
			dock, target := host(f.Side)
			n.dockFind(c, bar, f, dock, values, target)
		}
		n.diff.RenderGoToLine = func(c *ui.Context, bar ui.Element, g *stdreader.GoToLineBar) {
			dock, target := host(g.Side)
			n.dockGoTo(c, bar, g, dock, values, target)
		}
		n.diff.RenderSeparator = func(c *ui.Context, box ui.Element, sep *stdreader.DiffSeparator) { n.separator(c, box, sep, values) }
		n.diffShortcuts(c, root, values)
		n.commentAnnotations(c, root, values)
		// The viewport and its chrome are scene-owned. The inner editor owns
		// document-specific selection, focus and in-progress gestures.
		viewport := ui.Column(c.Key("diff-viewport")).Grow(1).FillWidth().MinWidth(0).MinHeight(0)
		bounds := viewport.Bounds()
		hasViewport := bounds.W > n.diff.IndicatorWidth() && bounds.H > 0
		viewport.Draw(func(p *ui.Painter, r ui.Rect) {
			n.diffViewportScale = p.Scale()
			if !hasViewport && r.W > n.diff.IndicatorWidth() && r.H > 0 {
				c.Invalidate()
			}
		})
		if !hasViewport {
			return
		}
		n.diff.Viewport, n.diff.ViewportScale = bounds, n.diffViewportScale
		viewport.Children(func() {
			stdreader.DiffView(c.Key(values.DocumentID), n.diff).Bind(&n.viewport).Grow(1).FillWidth().MinHeight(0).DrawOver(func(p *ui.Painter, rect ui.Rect) {
				n.diff.ApplyAnchor(c)
				n.paintMarks(p, rect, c.Theme().Accent)
				if n.document == values.DocumentID && n.readingVersion == values.ReadingVersion && n.kind == "diff" {
					n.stagedExpansionVersion = 0
					n.diffPaintedDocument = values.DocumentID
					n.diffPaintedVersion = values.ReadingVersion
					n.diffPaintedOptions = paintedOptions
					if values.Delivery.Version == values.ReadingVersion {
						if values.Delivery.Kind == "expand" || values.Delivery.Kind == "reveal" && !n.motionPending {
							n.deliveryConsumed = values.Delivery.Version
						}
					}
				}
			})
		})
	})
	return root
}
