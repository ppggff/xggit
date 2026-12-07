//go:build !xggit_log_soak

package app

import "github.com/egoist/mygo/ui"

// Production builds have no soak controls, files or sampling behavior.
func (a *App) observeLogSoak(c *ui.Context) {}
