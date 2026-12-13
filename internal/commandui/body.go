package commandui

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/commandview"
)

func (r *pane) bodyView(c *ui.Context, body commandview.Body, scene, token string, style commandview.Style) ui.Element {
	if !body.Loaded {
		return ui.Spacer(c).Grow(1)
	}
	if r.readers == nil {
		r.readers = map[string]*nativeReader{}
	}
	native := r.readers[body.Lifetime]
	if native == nil {
		buffer := editor.NewBuffer(body.Text)
		buffer.SetLanguage(editor.LanguageFor("command.json"))
		ed := &stdreader.State{State: editor.State{Buffer: buffer, ReadOnly: body.ReadOnly, NoScrollPastEnd: true, Indent: editor.IndentSpaces}}
		ed.RestoreReading(body.Reading)
		native = &nativeReader{editor: ed, mount: body.Identity, acceptedText: body.Text, readingVersion: body.ReadingVersion, resetSerial: body.ResetSerial}
		r.readers[body.Lifetime] = native
	} else {
		if native.identity != body.Identity {
			native.foundVisible = false
			// An own edit was already acknowledged by SourceOutcome. An
			// unacknowledged identity instead replaces the external document:
			// discard its old candidate even when accepted text returned to A.
			// Keep the native buffer's undo journal, but give its input nodes a
			// new mount so old native events cannot acquire this generation.
			focused := native.editor.Focused()
			if native.editor.Buffer.String() != body.Text {
				native.editor.Buffer.Set(body.Text)
			}
			native.editor.RestoreReading(body.Reading)
			native.mount = body.Identity
			native.acceptedText = body.Text
			native.readingVersion, native.resetSerial = body.ReadingVersion, body.ResetSerial
			if focused {
				native.editor.RequestFocus()
			}
		}
		if native.acceptedText != body.Text || native.resetSerial != body.ResetSerial {
			if native.editor.Buffer.String() != body.Text {
				native.editor.Buffer.Set(body.Text)
			}
			native.acceptedText = body.Text
			native.resetSerial = body.ResetSerial
		}
		if native.readingVersion != body.ReadingVersion {
			native.editor.RestoreReading(body.Reading)
			if body.Reveal {
				native.editor.SetSelections(body.Reading.Selections...)
			}
			native.readingVersion = body.ReadingVersion
		}
	}
	ed := native.editor
	ed.SoftWrap = !body.ReadOnly || body.WrapOutput
	native.identity = body.Identity
	ed.Label = body.Label
	ed.Font = ui.Font{Family: body.FontFamily, Size: body.FontSize}
	ed.TabSize = body.TabSize
	theme := body.Theme
	ed.Theme = &theme
	diagnostics := []editor.Diagnostic{}
	for _, note := range body.Notes {
		diagnostics = append(diagnostics, editor.Diagnostic{Start: note.Start, End: note.End, Message: note.Message, Source: note.Source, Severity: editor.SeverityError})
	}
	ed.SetDiagnostics(ed.Buffer.Version(), diagnostics)
	if body.BodyFocusSerial != 0 && native.focusSerial != body.BodyFocusSerial {
		ed.RequestFocus()
		native.focusSerial = body.BodyFocusSerial
	}
	draftToken := ""
	if !body.ReadOnly {
		draftToken = r.frame.Values().Definition.Token
	}
	frame := readerFrame{scene: scene, token: token, draftToken: draftToken, body: body, style: style}
	ed.Bindings = []editor.Binding{{Mods: ui.Cmd, Key: ui.KeyK, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyK, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Alt, Key: ui.KeyF, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyH, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyE, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Alt, Key: ui.KeyL, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyF, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyG, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyG, Command: editor.NoCommand}, {Mods: ui.Ctrl, Key: ui.KeyG, Command: editor.NoCommand}}
	native.binding = frame
	ed.OnInput = func(event ui.InputEvent) bool {
		current := native.binding
		if event.Kind == ui.InputCompose {
			native.composing = event.Text != ""
			return false
		}
		if event.Kind == ui.InputText {
			native.composing = false
			return false
		}
		if native.composing {
			return false
		}
		if event.Kind == ui.InputKeyDown {
			kind := commandview.ActionKind(0)
			mode := ""
			if event.Mods == ui.Cmd && event.Key == ui.KeyK {
				kind = commandview.OpenNavigator
			}
			if event.Mods == ui.Cmd|ui.Shift && event.Key == ui.KeyK {
				kind = commandview.OpenPanel
			}
			if !current.body.ReadOnly && event.Mods == ui.Cmd && event.Key == ui.KeyS {
				kind = commandview.SaveDefinition
			}
			if !current.body.ReadOnly && event.Mods == ui.Cmd|ui.Shift && event.Key == ui.KeyF {
				kind, mode = commandview.EditorAction, "format"
			}
			if kind != 0 {
				r.report.Actions = append(r.report.Actions, Action{DraftToken: current.draftToken, Kind: kind, Scene: current.scene, Token: current.token, Identity: current.body.Identity, Lifetime: current.body.Lifetime, Mode: mode, Source: "shortcut"})
				return true
			}
		}
		return r.readerShortcut(current, ed.SnapshotReading(), event)
	}
	root := ui.Column(c.Key(body.Lifetime + ":" + native.mount)).MinWidth(0).MinHeight(0)
	root.Children(func() {
		dock := ui.Column(c).FillWidth().MinWidth(0).Shrink(0)
		ed.RenderFindBar = func(c *ui.Context, anchor ui.Element, find *stdreader.FindBar) {
			anchor.Size(0, 0).PassThrough()
			dock.Children(func() {
				bar := ui.Column(c).Key("find:" + body.Lifetime).FillWidth().MinWidth(0).Role(ui.RoleToolbar)
				r.findPanel(c, bar, find, frame)
			})
		}
		ed.RenderGoToLine = func(c *ui.Context, anchor ui.Element, goTo *stdreader.GoToLineBar) {
			anchor.Size(0, 0).PassThrough()
			dock.Children(func() {
				bar := ui.Column(c).Key("goto:" + body.Lifetime).FillWidth().MinWidth(0).Role(ui.RoleDialog)
				r.goToPanel(c, bar, goTo, frame)
			})
		}
		view := stdreader.View(c, ed).Grow(1).FillWidth().MinHeight(0)
		bounds := view.Bounds()
		resized := bounds.W != native.lastWidth || bounds.H != native.lastHeight
		native.lastWidth, native.lastHeight = bounds.W, bounds.H
		if body.ReadOnly && body.Reading.FindOpen && body.Reading.Find != "" && len(body.Reading.Selections) == 1 {
			selection := ed.Selection()
			at := selection.Head
			rect, ok := ed.Rect(at)
			visible := ok && rect.Y >= 0 && rect.Y+rect.H <= bounds.H+1 && rect.X >= ed.TextX()-1 && rect.X <= bounds.W+1
			if resized && native.foundVisible && native.foundAt == at && !visible && bounds.H > 0 {
				// Re-ask the editor to show the same selection, never advance the search.
				ed.SetSelections(selection)
				c.Invalidate()
			}
			native.foundVisible, native.foundAt = visible, at
		} else {
			native.foundVisible = false
		}
	})
	actual := ed.Buffer.String()
	r.report.HasBody = true
	r.report.Body = BodyReading{InputVersion: uint64(ed.Buffer.Version()), Identity: body.Identity, Lifetime: body.Lifetime, ReadingVersion: body.ReadingVersion, Text: actual, Reading: ed.SnapshotReading(), Focused: ed.Focused(), Edited: !body.ReadOnly && actual != body.Text}
	return root
}
