package detail

import (
	"fmt"
	"strconv"

	"xggit/internal/detailui"
	"xggit/internal/detailview"
	"xggit/internal/viewstate"
)

// A workspace report and a nested detail report use different scenes,
// but must carry the same frame token. Actions stay in the accepted scene.
func AcceptReport(report detailui.Report, workspace, token string, shown detailview.ReportTarget) bool {
	return report.Token == token && (report.Scene == workspace || report.Scene == shown.Scene)
}
func AcceptAction(action detailui.Action, scene, token string) bool {
	return action.Scene == scene && action.Token == token && (action.Source == "button" || action.Source == "menu")
}

// ResizeControl validates the finite control and the actual displayed
// document. Only the host can bind its command to a repository and page.
func ResizeControl(action detailui.Action, current bool, shown detailview.ReportTarget) (args ControlInput, pageScoped bool, err error) {
	if action.Source != "button" || action.Panel != "history" && action.Panel != "files" && action.Panel != "commit-info" || !viewstate.ValidCoordinate(float64(action.Size)) || action.Size < 100 || action.Size > 10000 {
		return ControlInput{}, false, fmt.Errorf("无效详情布局候选")
	}
	args = ControlInput{Panel: action.Panel, Value: strconv.FormatFloat(float64(action.Size), 'f', -1, 32)}
	if action.Panel == "commit-info" {
		if !shown.InfoOpen || shown.Disabled || shown.OID == "" || !current {
			return ControlInput{}, false, fmt.Errorf("原提交详情已变化")
		}
		return args, true, nil
	}
	return args, false, nil
}
