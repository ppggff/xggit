package viewui

import (
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"xggit/internal/viewstate"
)

type NumberEdit struct {
	Element ui.Element
	Value   float64
	State   viewstate.NumberInput
}

func NumberInput(c *ui.Context, key, lifetime string, value, lo, hi, step float64, state viewstate.NumberInput) NumberEdit {
	if key == "" || lifetime == "" {
		panic("numeric input requires field and owner lifetime")
	}
	if !state.Initialized {
		state.Draft = strconv.FormatFloat(value, 'f', -1, 64)
		state.Initialized = true
	}
	ctx := c.Key(textIdentity{key, lifetime})
	row := ui.Row(ctx).Gap(c.Theme().Space(1)).AlignItems(ui.Center)
	row.Children(func() {
		field := ui.TextInput(ctx.Key("draft"), &state.Draft).Width(c.Theme().Space(20)).Shrink(1).MinWidth(0)
		if state.RestoreNext {
			state.RestoreNext = false
			field.SetTextSelection(state.Anchor, state.Caret)
			if state.Focused {
				field.Focus()
			}
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(state.Draft), 64)
		state.Valid = err == nil && n >= lo && n <= hi
		if state.Valid {
			value = n
		}
		change := func(delta float64) {
			value = math.Max(lo, math.Min(hi, value+delta))
			state.Draft = strconv.FormatFloat(value, 'f', -1, 64)
			state.Valid = true
		}
		if field.Shortcut(0, ui.KeyUp) {
			change(step)
		}
		if field.Shortcut(0, ui.KeyDown) {
			change(-step)
		}
		state.Anchor, state.Caret = field.TextAnchorCaret()
		state.Focused = field.Focused()
		if ui.Button(ctx, "−").Label("Decrease").Disabled(value <= lo).Clicked() {
			change(-step)
		}
		if ui.Button(ctx, "+").Label("Increase").Disabled(value >= hi).Clicked() {
			change(step)
		}
	})
	return NumberEdit{row, value, state}
}
