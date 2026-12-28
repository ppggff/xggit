package app

// Cross-feature coordination. Convert notification history and unread flags to the workspace
// record.

func captureNotificationHistory(a *App, v *workspaceRecord) {
	v.Notifications = a.notices.Save()
}

func installNotificationHistory(a *App, v *workspaceRecord) {
	a.notices = a.notices.Restore(v.Notifications)
}
