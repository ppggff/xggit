package app

// Native mount. Bind the activity button and consume reports from its last displayed frame.

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"xggit/internal/activityui"
	"xggit/internal/activityview"
	"xggit/internal/feature/activity"
	"xggit/internal/typeface"
)

// activityFrame is the panel as one frame offers it, with the candidates of the
// recent places that the navigator has checked.
type activityFrame struct {
	activity.Panel
	recents map[string]navCandidate
}

func (a *App) activityFrame(c *ui.Context, jobs []activity.Job) activityFrame {
	paint, t := a.paint(c), func(key string) string { return localize(c.Locale(), key) }
	f := activity.Frame{Text: t, NoRecentHover: a.prefs.NoListHover("recent"), Update: a.activityUpdate(t), Icon: func(name string) (*ui.SVG, ui.Color, ui.Color) {
		image := appIcons[name]
		if image == nil {
			image = appIcons["file"]
		}
		plain := paint.Icon(name)
		if paint.Decorated("icon") {
			return image, plain, paint.Widget("icon")
		}
		return image, plain, plain
	}}
	f.Font, f.FontSize = typeface.Of(a.prefs.Typefaces, "chrome", "", 0)
	frame := activityFrame{recents: map[string]navCandidate{}}
	for _, recent := range a.activityRecents() {
		frame.recents[recent.ID] = recent.candidate
		f.Recents = append(f.Recents, recent.Recent)
	}
	frame.Panel = a.activity.Panel(a.activityHost(), f, jobs)
	return frame
}

func (a *App) activityUpdate(text func(string) string) activityview.Update {
	line := a.updates.Line(a.updatesHost(), text)
	d := commandSummaryFor("app.updates")
	return activityview.Update{Key: d.ID, Text: line.Text, Label: text("版本与更新"), Disabled: a.summaryDisabled(d, commandInput{}), Error: line.Error, Busy: a.updates.Task().Busy, ShowProgress: line.Sized, Progress: line.Progress, RestartReady: line.Restart}
}

func (a *App) consumeActivity(f activityFrame, actions []activityui.Action) error {
	for _, action := range actions {
		chosen, err := a.activity.Resolve(a.activityHost(), f.Panel, action)
		if err != nil {
			return err
		}
		request := UICommandRequest{Version: UICommandSchema, ID: chosen.Command, Arguments: chosen.Arguments, Source: "button"}
		if chosen.Recent != "" {
			candidate := f.recents[chosen.Recent]
			request.capture = &commandCapture{candidate: &candidate}
		}
		if result := a.ExecuteUICommand(request); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}

func (a *App) activityButton(c *ui.Context, width float32, keepName bool) {
	a.mountActivity()
	frame := a.activityFrame(c, activity.Jobs(a.activityHost()))
	actions := a.activityUI.Button(c, frame.Model, width, keepName)
	if err := a.consumeActivity(frame, actions); err != nil {
		a.reportError(err.Error())
	}
}

func (a *App) mountActivity() {
	if a.activityUI == nil {
		a.activityUI = activityui.New()
		a.activity.Mount(a.activityUI)
	}
}
