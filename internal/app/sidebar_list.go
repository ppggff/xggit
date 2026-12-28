package app

// Native mount. Consume detached reports for the originating page.

import (
	"fmt"
	"math"
	"xggit/internal/cmdexec"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"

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
	v := frame.model.Values().Sidebar
	if !a.sidebarFrameValid(frame) || a.sidebarProjectionToken(owner) != frame.token || report.Scene != frame.scene {
		return fmt.Errorf("侧栏视图已变化")
	}
	for _, input := range report.Inputs {
		if input.Key != v.FilterKey {
			return fmt.Errorf("未知侧栏输入")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	position := report.Reading.Position
	if position.Row < 0 || math.IsNaN(position.Offset) || math.IsInf(position.Offset, 0) {
		return fmt.Errorf("无效侧栏阅读位置")
	}
	// Upward scrolling briefly reports a negative inset before list re-anchoring.
	// Keep the last durable pose; do not block a valid semantic action with it.
	if report.Reading.Version == frame.page.sideReading.Version() && position.Offset >= 0 {
		frame.page.sideReading = frame.page.sideReading.At(position)
	}
	expected := frame.token
	for _, action := range report.Actions {
		if !a.sidebarFrameValid(frame) || a.sidebarProjectionToken(owner) != expected || action.Scene != frame.scene || action.Token != frame.token {
			return fmt.Errorf("侧栏事件已失效")
		}
		if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" && action.Source != "internal" {
			return fmt.Errorf("未知侧栏事件来源")
		}
		id := ""
		args := sidebarInput{Repository: a.repositoryCommandKey(owner), Page: frame.page.ID()}
		continued := false
		switch action.Kind {
		case navigationview.Preference:
			id = "sidebar.configure"
			switch action.Name {
			case "query":
				args.Query = cmdexec.Text(action.Value)
				continued = true
			case "sort":
				args.Sort = action.Value
			case "mode":
				args.Mode = action.Value
			default:
				return fmt.Errorf("未知侧栏偏好")
			}
		case navigationview.Navigate:
			id = "sidebar.navigate"
			args.Target, args.Direction, args.ProjectionToken = action.Target, action.Direction, expected
		case navigationview.Expand:
			id = "tree.expand"
			args.Tree, args.Expanded, args.ProjectionToken = "sidebar", cmdexec.Bool(action.Enabled), expected
		case navigationview.SidebarMenu, navigationview.SidebarQuick:
			request, err := a.resolveSidebarAction(frame, action)
			if err != nil {
				return err
			}
			result := a.ExecuteUICommand(request)
			if result.Error != nil {
				return fmt.Errorf("%s", result.Error.Message)
			}
			return nil
		default:
			return fmt.Errorf("未知侧栏意图")
		}
		result := a.invokeCommand(id, action.Source, args)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		if !continued || result.Status != "completed" {
			return nil
		}
		expected = a.sidebarProjectionToken(owner)
	}
	return nil
}

func (a *App) prepareSidebarPresentation(owner *session, rows []sideRow) {
	owner.current().sidebarRows = rows
	owner.current().sideReading = owner.current().sideReading.Showing(sidebarCursorIndex(rows, owner.current().sidebar.Cursor()))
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

func sidebarAllCollapsed(rows []sideRow, view sidebarRowsView) bool {
	found := false
	for _, r := range rows {
		if r.Header || r.Folder {
			found = true
			if !view.closed(r.Target) {
				return false
			}
		}
	}
	return found
}

type UISidebarDirectory struct {
	Key      string `json:"key"`
	Expanded bool   `json:"expanded"`
}

func (p sidebarRowsProjection) directoryStates() []UISidebarDirectory {
	out := []UISidebarDirectory{}
	for _, row := range p.rows {
		if row.Header || row.Folder {
			out = append(out, UISidebarDirectory{Key: sidebarRowKey(row), Expanded: !p.view.closed(row.Target)})
		}
	}
	return out
}

type sidebarInput struct {
	cmdexec.Empty
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Sort            string  `json:"sort,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Query           *string `json:"query,omitempty"`
	Tree            string  `json:"tree,omitempty"`
	Expanded        *bool   `json:"expanded,omitempty"`
}

func (a *App) releaseAbsentSidebar() {
	if a.navigationUI == nil {
		a.navigationSidebarRows = sidebarFrameRows{}
		return
	}
	owner := a.current()
	if owner == nil || owner.unavailable.Present() || a.sidebarHidden() || a.sidebarScene(owner) != a.navigationSidebarScene {
		for _, prior := range a.sessions.All() {
			a.captureSidebarComponentReading(prior)
		}
		a.navigationUI.Release(a.navigationSidebarScene)
		a.navigationSidebarScene = ""
		a.navigationSidebarRows = sidebarFrameRows{}
	}

}
