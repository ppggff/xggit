package app

// Native mount. Validate a report against the original frame before submitting its commands.

import (
	"errors"
	"fmt"
	"xggit/internal/feature/navigator"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"

	"github.com/egoist/mygo/ui"
)

var errStaleNavigatorEvent = errors.New("跳转事件已失效")

// Only derived candidate caches are reconciled here. User query/category and
// selected identity remain owned by navigation.input/select, never rendering.
func (a *App) prepareNavigatorPresentation() {
	a.navigator = a.navigator.Presentation(navigatorContext(a.navigator.Context()), english.Text([]string{a.prefs.Language}), a.navigationSource)
}
func (a *App) navigatorFrameValid(frame navigationFrame) bool {
	if a.closing || !a.navigator.Open() || a.commandRun() != frame.run || a.navigatorScene() != frame.scene || a.navigator.Context() != frame.owner {
		return false
	}
	if frame.owner != nil {
		if frame.owner.commandEpoch != frame.epoch || frame.owner.current() != frame.page || frame.page != nil && frame.page.commandInstance != frame.pageInstance {
			return false
		}
		found := false
		for _, owner := range a.sessions.All() {
			if owner == frame.owner {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}
func (a *App) consumeNavigatorReport(frame navigationFrame, report navigationui.Report) error {
	v := frame.model.Values().Navigator
	n := &a.navigator
	if !a.navigatorFrameValid(frame) || a.navigatorToken() != frame.token || report.Scene != frame.scene {
		return errStaleNavigatorEvent
	}
	for _, input := range report.Inputs {
		if input.Key != "navigator" {
			return fmt.Errorf("未知跳转输入组件")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	if !report.Reading.Valid(n.ReadingVersion()) {
		return fmt.Errorf("无效跳转阅读位置")
	}
	*n = n.Presented(report.Reading.Position, report.FocusConsumed)
	expected := frame.token
	var sequence navigator.ReportSequence
	for _, action := range report.Actions {
		if !a.navigatorFrameValid(frame) || a.navigatorToken() != expected || action.Scene != frame.scene || action.Token != frame.token {
			return errStaleNavigatorEvent
		}
		step, err := sequence.Interpret(navigator.Event{Kind: action.Kind, Source: action.Source, Value: action.Value, Target: action.Target, Direction: action.Direction}, expected, n.SelectedID())
		if err != nil {
			return err
		}
		if step.Skip {
			continue
		}
		if step.Activate {
			candidate, ok := frame.candidates[action.Target]
			if action.Kind == navigationview.Submit {
				candidate, ok = n.ResolveSubmit(sequence, &v, frame.candidates, candidate, ok)
			}
			if !ok {
				return errStaleNavigatorEvent
			}
			a.executeNavigator(candidate)
			if n.Err() != "" {
				return fmt.Errorf("%s", n.Err())
			}
			return nil
		}
		if step.UsesMenu {
			plan := frame.menus[action.Target]
			if !a.navigationMenuValid(plan) {
				return errStaleNavigatorEvent
			}
			request, ok := plan.requests[action.Target]
			if !ok {
				return fmt.Errorf("引用菜单缺少正式命令")
			}
			request.Source = action.Source
			result := a.ExecuteUICommand(request)
			if result.Error != nil {
				return fmt.Errorf("%s", result.Error.Message)
			}
			return nil
		}
		result := a.invokeCommand(step.ID, action.Source, step.Input)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !step.Continue || result.Status != "completed" {
			return nil
		}
		expected = a.navigatorToken()
	}
	return nil
}
func (a *App) paletteView(c *ui.Context) {
	a.prepareNavigatorPresentation()
	if !a.navigator.Open() {
		if a.navigationUI != nil {
			a.navigationUI.Release(a.navigatorScene())
		}
		return
	}
	a.ensureNavigationUI()
	frame := a.navigatorProjection(c)
	report := a.navigationUI.Navigator(c, frame.model)
	a.navigationNavigatorScene = frame.scene
	if err := a.consumeNavigatorReport(frame, report); err != nil && err != errStaleNavigatorEvent {
		a.reportError(err.Error())
	}
}

type navigatorInput = navigator.EventInput
