package navigator

import (
	"xggit/internal/workspacesnapshot"
)

func EncodeNavigatorWindow(v *SavedPanel, out *workspacesnapshot.AppSavedPanels) {
	out.NavigatorQuery = v.NavigatorQuery
	out.NavigatorCategory = v.NavigatorCategory
	out.NavigatorSelection = v.NavigatorSelection
	out.Palette = v.Palette
}

func DecodeNavigatorWindow(v *workspacesnapshot.AppSavedPanels, out *SavedPanel) {
	out.NavigatorQuery = v.NavigatorQuery
	out.NavigatorCategory = v.NavigatorCategory
	out.NavigatorSelection = v.NavigatorSelection
	out.Palette = v.Palette
}
