// Package tablecolumns is the order and the widths of a table's columns, as the
// tables that let a person arrange them save and change them.
package tablecolumns

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
)

const maxWidth = 10000

// Table names the columns one kind of table has.
type Table struct {
	IDs []string
	// Titles are what the first saved layouts called the columns.
	Titles map[string]string
}

// Columns is a table's arrangement; it converts to the toolkit's own type.
type Columns struct {
	Order  []string
	Widths map[string]float32
}

type Width struct {
	ID    string
	Width float32
}

// Layout is a detached copy, with the widths in the order of their columns' IDs.
type Layout struct {
	Order  []string
	Widths []Width
}

func Of(t Columns) Layout {
	out := Layout{Order: slices.Clone(t.Order)}
	for _, id := range slices.Sorted(maps.Keys(t.Widths)) {
		out.Widths = append(out.Widths, Width{ID: id, Width: t.Widths[id]})
	}
	return out
}

// Edit replaces the parts that are not nil, or goes back to the default.
type Edit struct {
	Order  []string
	Widths []TextWidth
	Reset  bool
}

// TextWidth is a width as a command spells it.
type TextWidth struct {
	ID    string `json:"id"`
	Width string `json:"width"`
}

func (w Width) Text() TextWidth {
	return TextWidth{ID: w.ID, Width: strconv.FormatFloat(float64(w.Width), 'f', -1, 32)}
}

func (t Table) has(id string) bool { return slices.Contains(t.IDs, id) }

func usable(width float64) bool { return width > 0 && width <= maxWidth }

func (t Table) Apply(current Columns, edit Edit) (Columns, error) {
	if edit.Reset {
		if edit.Order != nil || edit.Widths != nil {
			return Columns{}, fmt.Errorf("恢复默认列不接受自定义布局")
		}
		return Columns{}, nil
	}
	if edit.Order == nil && edit.Widths == nil {
		return Columns{}, fmt.Errorf("请提供列布局或恢复默认")
	}
	layout := Columns{Order: slices.Clone(current.Order), Widths: map[string]float32{}}
	maps.Copy(layout.Widths, current.Widths)
	if edit.Order != nil {
		seen := map[string]bool{}
		for _, id := range edit.Order {
			if !t.has(id) || seen[id] {
				return Columns{}, fmt.Errorf("无效或重复表格列 ID")
			}
			seen[id] = true
		}
		layout.Order = slices.Clone(edit.Order)
	}
	if edit.Widths != nil {
		layout.Widths = map[string]float32{}
		for _, column := range edit.Widths {
			width, err := strconv.ParseFloat(column.Width, 32)
			if _, exists := layout.Widths[column.ID]; exists || !t.has(column.ID) || err != nil || !usable(width) {
				return Columns{}, fmt.Errorf("无效或重复表格列宽")
			}
			layout.Widths[column.ID] = float32(width)
		}
	}
	return layout, nil
}

// Restore drops what the table does not know. Version 0 named columns by title.
func (t Table) Restore(saved Columns, version int) Columns {
	id := func(key string) string {
		if version == 0 {
			if id, ok := t.Titles[key]; ok {
				return id
			}
		}
		return key
	}
	out := Columns{Widths: map[string]float32{}}
	for _, key := range saved.Order {
		if id := id(key); t.has(id) && !slices.Contains(out.Order, id) {
			out.Order = append(out.Order, id)
		}
	}
	for key, width := range saved.Widths {
		if id := id(key); t.has(id) && usable(float64(width)) {
			out.Widths[id] = width
		}
	}
	return out
}
