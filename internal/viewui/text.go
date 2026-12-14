// Package viewui owns UI components. It receives values and has no application,
// storage, repository or execution authority.
package viewui

import "xggit/internal/stdwidgets"

import "github.com/egoist/mygo/ui"

// TextEdit contains a detached candidate, never a writable business binding.
// Native cursor, selection and composition remain owned by the UI element.
type TextEdit struct {
	Element     ui.Element
	Value       string
	Observation stdwidgets.Observation
}

type TextDecoration struct {
	Border    ui.Color
	Decorated bool
}

const SearchFieldButtonHeight = 22

// Keep adjacent toolbars on the same centerline while allowing larger fonts.
const ToolbarMinHeight = 30

func ToolbarRow(c *ui.Context) ui.Element {
	return ui.Row(c).FillWidth().MinWidth(0).MinHeight(ToolbarMinHeight).
		Padding(3, 5).Gap(4).AlignItems(ui.Center)
}

func SearchFieldGroup(c *ui.Context, decoration TextDecoration) ui.Element {
	border := c.Theme().Border
	if decoration.Decorated {
		border = decoration.Border
	}
	return ui.Row(c).Grow(1).MinWidth(0).Gap(2).AlignItems(ui.Center).Radius(4).Border(1, border)
}

type textIdentity struct{ Field, Owner string }

func TextInput(c *ui.Context, key, lifetime, value string, decoration TextDecoration) TextEdit {
	if key == "" || lifetime == "" {
		panic("text input requires stable component identity")
	}
	ctx := c.Key(textIdentity{key, lifetime})
	e, value, observation := stdwidgets.TextField(ctx, "text/"+lifetime+"/"+key, value, false)
	e.Height(24).CaretColor(c.Theme().Text)
	if decoration.Decorated {
		e.Border(1, decoration.Border)
	}
	return TextEdit{Element: e, Value: value, Observation: observation}
}
