package filebodyui

import "xggit/internal/stdreader"

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"xggit/internal/filebodyview"
)

func (n *native) separator(c *ui.Context, box ui.Element, sep *stdreader.DiffSeparator, values filebodyview.Values) {
	labels := n.frame.Options().DiffLabels
	header := sep.Header
	if h := sep.Hunk; h != nil {
		section := ""
		for _, original := range n.frame.Document().Headers() {
			old, next := original.OldStart, original.NewStart
			if original.OldLines > 0 {
				old--
			}
			if original.NewLines > 0 {
				next--
			}
			if h.OldStart == old && h.OldEnd == old+original.OldLines && h.NewStart == next && h.NewEnd == next+original.NewLines {
				section = original.Section
				break
			}
		}
		header = h.Header(section)
	}
	box.Padding(4)
	if sep.Hunk != nil || sep.Lines == 0 {
		box.Label(header)
	} else {
		box.Label(fmt.Sprintf(labels.Omitted, sep.Lines))
	}
	textHeader := func() {
		e := ui.Text(c.Key(values.DocumentID+":header:"+header), header).Selectable().Tooltip(header).Font(sep.Font().Family).FontSize(sep.Font().Size - 1).TextColor(c.Theme().TextMuted).SingleLine().Grow(1).MinWidth(0).Clip()
		e.ContextMenu(func(m *ui.Menu) {
			m.EditItems()
			surface := n.frame.Surface()
			copyItem := func(label, kind string) {
				if m.Item(label).Chosen() {
					action := n.intent(values, kind, "copy.hunk", "menu")
					action.Key = header
					n.send(values, action)
				}
			}
			m.Separator()
			copyItem(surface.CopyHeaderLabel, "header")
			if _, section, ok := strings.Cut(strings.TrimPrefix(header, "@@"), "@@ "); ok && section != "" {
				copyItem(surface.CopySectionLabel, "section")
			}

		})
	}
	theme := sep.Theme()
	box.Children(func() {
		bar := ui.Row(c.Key(values.DocumentID+":selection:"+header)).Grow(1).AlignSelf(ui.Stretch).AlignItems(ui.Center).Gap(c.Theme().Space(.5)).Padding(0, c.Theme().Space(1.5)).Radius(6).Background(theme.Background.Mix(theme.Text, .06))
		// Own the text selection below the SDK separator's wheel-forwarding
		// handler. Buttons remain control-owned; wheel forwarding is intact.
		if sep.Hunk != nil || sep.Lines == 0 {
			bar.Selectable()
		}
		bar.Children(func() {
			button := func(icon, label, direction, edge string, start int) {
				b := ui.ButtonBase(c.Key(direction+":"+edge+":"+strconv.Itoa(start))).Role(ui.RoleButton).Label(label).Tooltip(label).Size(20, 20).Shrink(0).Radius(4).Cursor(ui.CursorPointer)
				if b.Hovered() || b.FocusVisible() {
					b.Background(theme.Text.Alpha(.08))
				}
				b.Children(func() { n.icon(c, icon) })
				if b.Clicked() {
					action := n.intent(values, "", "diff.expand", "button")
					action.Region, action.Direction, action.Edge = strconv.Itoa(start), direction, edge
					n.send(values, action)
				}
			}
			if h := sep.Hunk; h != nil {
				if h.Before != nil {
					button("up", labels.Up, "up", "above", h.Before.Start)
					button("diff-all-above", labels.AllAbove, "all", "above", h.Before.Start)
				}
				textHeader()
				if h.After != nil {
					button("down", labels.Down, "down", "below", h.After.Start)
					button("diff-all-below", labels.AllBelow, "all", "below", h.After.Start)
				}
			} else if sep.Lines == 0 {
				textHeader()
			} else {
				if !sep.First {
					button("down", labels.Down, "down", "", sep.Start)
				}
				if !sep.Last {
					button("up", labels.Up, "up", "", sep.Start)
				}
				ui.Text(c, fmt.Sprintf(labels.Omitted, sep.Lines)).FontSize(max(c.Theme().FontSize-1, 11)).TextColor(c.Theme().TextMuted).SingleLine()
				button("diff-gap", labels.All, "all", "", sep.Start)
			}
		})
	})
}
