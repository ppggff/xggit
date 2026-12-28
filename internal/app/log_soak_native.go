//go:build xggit_log_soak

package app

// Native mount. Observe actual draws in the isolated QA window, and admit
// the probe's requests through the same commands as other window controls.

import (
	"encoding/json"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/feature/logs"
	"xggit/internal/viewui"
)

var nativeLogProbe logs.ProbeSession

func (a *App) observeLogSoak(c *ui.Context) {
	if a.win == nil {
		// NewWindow can render before assigning its returned handle to App.
		c.After(time.Millisecond)
		return
	}
	p := nativeLogProbe.Current()
	if p == nil {
		return
	}
	c.After(time.Second)
	draw := viewui.DrawProbe(c)
	p.Observe(a.logsHost(), draw.Last, draw.MaxGap, draw.Count, c.After, func(id string, args json.RawMessage) string {
		result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: args, Source: "native-log-soak"})
		return result.Status
	})
}
