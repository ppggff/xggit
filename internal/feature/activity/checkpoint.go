package activity

import (
	"xggit/internal/workspacesnapshot"
)

func EncodeActivityWindow(v *SavedPanel, out *workspacesnapshot.AppSavedPanels) {
	out.Activity = v.Activity
}

func DecodeActivityWindow(v *workspacesnapshot.AppSavedPanels, out *SavedPanel) {
	out.Activity = v.Activity
}
