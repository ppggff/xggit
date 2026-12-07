// Package navigationcommand exposes on-demand sidebar descriptions to the
// renderer. Only Core can resolve the resulting intentions to commands.
package navigationcommand

import "xggit/internal/navigationview"

type Target struct {
	Area, Row string
	Index     int
}

type Description struct {
	Scope string
	Items []navigationview.MenuItem
}

type Sidebar struct {
	describe func(Target) Description
	quick    func(Target) []navigationview.QuickAction
}

func BindSidebar(describe func(Target) Description, quick func(Target) []navigationview.QuickAction) Sidebar {
	return Sidebar{describe: describe, quick: quick}
}

func (s Sidebar) Menu(target Target) Description {
	if s.describe == nil {
		return Description{}
	}
	return s.describe(target)
}

func (s Sidebar) QuickActions(target Target) []navigationview.QuickAction {
	if s.quick == nil {
		return nil
	}
	return s.quick(target)
}
