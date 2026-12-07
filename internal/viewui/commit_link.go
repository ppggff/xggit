package viewui

import "github.com/egoist/mygo/ui"

func CommitLinkColor(dark, selected bool) ui.Color {
	if dark {
		if selected {
			return ui.Hex("#d4eaff")
		}
		return ui.Hex("#8fc7ff")
	}
	if selected {
		return ui.Hex("#003b7a")
	}
	return ui.Hex("#064f9e")
}
