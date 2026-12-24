package app

import (
	"github.com/egoist/mygo/ui"

	"xggit/internal/feature/activity"
)

// activityPanel draws only what the button of the title bar opens.
func (a *App) activityPanel(c *ui.Context, jobs []activity.Job) {
	a.mountActivity()
	frame := a.activityFrame(c, jobs)
	if err := a.consumeActivity(frame, a.activityUI.Panel(c, frame.Model)); err != nil {
		a.error = err.Error()
	}
}

func (a *App) activityJobs() []activity.Job { return activity.Jobs(a.activityHost()) }

func showActivity(a *App, open bool) {
	a.activity.State = a.activity.State.WithOpen(open, a.activity.State.Session())
}

// offered is the request that a control of the panel makes.
func offered(r *activity.Request) *UICommandRequest {
	return &UICommandRequest{Version: r.Version, ID: r.ID, Arguments: r.Arguments, Source: r.Source}
}
