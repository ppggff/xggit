package app

// Cross-feature coordination. Record a command failure without observing it twice.

// Reporting and observing are separate. Commands can read the new error
// immediately. Only the next observation may add it to notification history.
func (a *App) reportError(message string) { a.error = message }
