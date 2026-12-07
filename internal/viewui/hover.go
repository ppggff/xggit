package viewui

import "github.com/egoist/mygo/ui"

// hoverPolicy is a native rendering projection, never an editable preference.
type hoverPolicy struct{ mode string }

func hoverAllows(mode string, mods ui.Modifiers) bool {
	switch mode {
	case "always":
		return true
	case "alt":
		return mods&ui.Alt != 0
	default:
		return mods&ui.Shift != 0
	}
}

func ConfigureHover(c *ui.Context, value string) {
	policy := ui.Local(c.Root(), "hover-policy", func() hoverPolicy { return hoverPolicy{mode: "always"} })
	policy.mode = value
	// Short control descriptions are always discoverable. The preference only
	// gates rich history previews through HoverAllowed, not SDK tooltips.

}
func HoverAllowed(c *ui.Context) bool {
	policy := ui.Local(c.Root(), "hover-policy", func() hoverPolicy { return hoverPolicy{mode: "always"} })
	return hoverAllows(policy.mode, c.Modifiers())
}
