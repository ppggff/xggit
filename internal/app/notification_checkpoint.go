package app

// Cross-feature coordination. Convert notification history and unread flags to the workspace
// record.

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func encodeAppNotificationRecord(v notificationRecord) workspacesnapshot.AppNotificationRecord {
	var out workspacesnapshot.AppNotificationRecord
	out.ID = v.ID
	out.Kind = v.Kind
	out.Message = v.Message
	out.At = v.At
	out.Unread = v.Unread
	return out
}

func decodeAppNotificationRecord(v workspacesnapshot.AppNotificationRecord) notificationRecord {
	var out notificationRecord
	out.ID = v.ID
	out.Kind = v.Kind
	out.Message = v.Message
	out.At = v.At
	out.Unread = v.Unread
	return out
}

func captureNotificationHistory(a *App, v *workspaceRecord) {
	v.Notifications = a.notices.Save()
}

func installNotificationHistory(a *App, v *workspaceRecord) {
	a.notices = a.notices.Restore(v.Notifications)
}

func encodeNotificationHistory(v *workspaceRecord, out *workspacesnapshot.State) {
	out.Notifications = workspacecodec.Slice(v.Notifications, encodeAppNotificationRecord)
}

func decodeNotificationHistory(v *workspacesnapshot.State, out *workspaceRecord) {
	out.Notifications = workspacecodec.Slice(v.Notifications, decodeAppNotificationRecord)
}
