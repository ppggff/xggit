package app

// Cross-feature coordination. Publish failures to commands and give recovery warnings
// priority in the window.

// Reporting and observing are separate. Commands can read the new error
// immediately. Only the next observation may add it to notification history.
func (a *App) reportError(message string) { a.error = message }

func (a *App) applicationError() string {
	if a.notices.WorkspaceError() != "" {
		return a.notices.WorkspaceError()
	}
	return a.error
}
