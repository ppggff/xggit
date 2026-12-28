package keyboard

import (
	"xggit/internal/pagekind"
)

// Components names the native surfaces that can accept an input this frame.
// The actual runtimes and scenes never leave the window.
type Components struct{ Workspace, Log, Command bool }

func VisibleComponents(covered, palette, details, library bool) Components {
	return Components{Workspace: !covered && !palette, Log: details, Command: palette || library}
}
func (v Components) Sidebar(hidden, unavailable bool) bool {
	return v.Workspace && !hidden && !unavailable
}
func (v Components) PageTargets(page string, kind pagekind.Kind, infoFocused bool, bind func(key, component string)) {
	if !v.Workspace {
		return
	}
	list := kind.Traits().List
	if list == pagekind.Commits && !infoFocused {
		bind(PageKey(page, "history-list"), "history")
	}
	bind(PageKey(page, "file-list"), "files")
	switch list {
	case pagekind.Lines:
		bind(PageKey(page, "blame-list"), "blame")
	case pagekind.Matches:
		bind(PageKey(page, "match-list"), "search-results")
		bind(PageKey(page, "search-context"), "search-context")
	}
}
