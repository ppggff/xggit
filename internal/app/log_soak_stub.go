//go:build !xggit_log_soak

package app

// Native mount. Keep the ordinary window independent of the optional native log exercise.

import "github.com/egoist/mygo/ui"

// Production builds have no soak controls, files or sampling behavior.
func (a *App) observeLogSoak(c *ui.Context) {}
