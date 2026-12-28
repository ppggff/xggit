package updates

import (
	"xggit/internal/workspacesnapshot"
)

func EncodeUpdatesWindow(v *SavedPanel, out *workspacesnapshot.AppSavedPanels) {
	out.Updates = v.Updates
}

func DecodeUpdatesWindow(v *workspacesnapshot.AppSavedPanels, out *SavedPanel) {
	out.Updates = v.Updates
}
