package app

// Native mount. Consume detached reports for the originating page.

import (
	"fmt"
	"xggit/internal/feature/sidebar"
	"xggit/internal/navigationui"

	"github.com/egoist/mygo/ui"
)

func (a *App) captureSidebarComponentReading(owner *session) {
	if owner == nil || owner.current() == nil || a.navigationUI == nil {
		return
	}
	reading, ok := a.navigationUI.SidebarReading(a.sidebarScene(owner))
	if ok && reading.Reading.Valid(owner.current().sideReading.Version()) {
		owner.current().sideReading = owner.current().sideReading.At(reading.Reading.Position)
	}
}

func (a *App) sidebarFrameValid(frame sidebarFrame) bool {
	owner := frame.owner
	return owner != nil && frame.page != nil && !a.closing && a.current() == owner && owner.commandEpoch == frame.epoch &&
		owner.current() == frame.page && frame.page.commandInstance == frame.pageInstance && a.commandRun() == frame.run && a.sidebarScene(owner) == frame.scene
}

func (a *App) consumeSidebarReport(frame sidebarFrame, report navigationui.Report) error {
	owner := frame.owner
	v, _ := frame.model.SidebarInfo()
	if !a.sidebarFrameValid(frame) || a.sidebarProjectionToken(owner) != frame.token || report.Scene != frame.scene {
		return fmt.Errorf("侧栏视图已变化")
	}
	for _, input := range report.Inputs {
		if input.Key != v.FilterKey {
			return fmt.Errorf("未知侧栏输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	accept, err := sidebar.AcceptPosition(report.Reading, frame.page.sideReading.Version())
	if err != nil {
		return err
	}
	if accept {
		frame.page.sideReading = frame.page.sideReading.At(report.Reading.Position)
	}
	expected := frame.token
	for _, action := range report.Actions {
		if !a.sidebarFrameValid(frame) || a.sidebarProjectionToken(owner) != expected {
			return fmt.Errorf("侧栏事件已失效")
		}
		event := sidebar.Event{Kind: action.Kind, Scene: action.Scene, Token: action.Token, Source: action.Source,
			Name: action.Name, Value: action.Value, Target: action.Target, Direction: action.Direction, Enabled: action.Enabled}
		step, err := event.Interpret(frame.scene, frame.token, expected)
		if err != nil {
			return err
		}
		if step.Choose {
			request, err := a.resolveSidebarAction(frame, action)
			if err != nil {
				return err
			}
			result := a.ExecuteUICommand(request)
			if result.Error != nil {
				return fmt.Errorf("%s", result.Error.Message)
			}
			return nil
		}
		args := step.Input
		args.Repository, args.Page = a.repositoryCommandKey(owner), frame.page.ID()
		result := a.invokeCommand(step.ID, action.Source, args)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !step.Continue(result.Status) {
			return nil
		}
		expected = a.sidebarProjectionToken(owner)
	}
	return nil
}

func (a *App) prepareSidebarPresentation(owner *session, rows sidebar.RowList) {
	owner.current().sidebarRows = rows
	owner.current().sideReading = owner.current().sideReading.Showing(rows.CursorIndex(owner.current().sidebar.Cursor()))
}

func (a *App) renderSidebar(c *ui.Context, owner *session) (sidebarFrame, navigationui.Report) {
	a.ensureNavigationUI()
	frame := a.sidebarProjection(c, owner)
	a.prepareSidebarPresentation(owner, frame.sidebarRows)
	report := a.navigationUI.Sidebar(c, frame.model, a.bindSidebarCommands(frame))
	a.navigationSidebarScene = frame.scene
	return frame, report
}

func (a *App) sidebar(c *ui.Context, owner *session) {
	frame, report := a.renderSidebar(c, owner)
	if err := a.consumeSidebarReport(frame, report); err != nil {
		a.reportError(err.Error())
	}
}

type UISidebarDirectory = sidebar.DirectoryState

type sidebarInput = sidebar.ActionInput

func (a *App) releaseAbsentSidebar() {
	if a.navigationUI == nil {
		a.navigationSidebarRows = sidebar.FrameRows{}
		return
	}
	owner := a.current()
	if owner == nil || owner.unavailable.Present() || a.sidebarHidden() || a.sidebarScene(owner) != a.navigationSidebarScene {
		for _, prior := range a.sessions.All() {
			a.captureSidebarComponentReading(prior)
		}
		a.navigationUI.Release(a.navigationSidebarScene)
		a.navigationSidebarScene = ""
		a.navigationSidebarRows = sidebar.FrameRows{}
	}

}
