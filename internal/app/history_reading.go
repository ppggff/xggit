package app

import (
	"fmt"
	"math"
	"slices"
	"xggit/internal/graph"
	"xggit/internal/historyui"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
	viewstate "xggit/internal/viewstate"

	"github.com/egoist/mygo/ui"
)

// Native history lists belong to historyui. Pages retain only durable scalar
// reading values and explicit reveal requests, installed without user commands.
func (p *historyPageState) restoreHistoryPosition(position stdwidgets.ListPosition) {
	if math.IsNaN(position.Offset) || math.IsInf(position.Offset, 0) {
		position.Offset = 0
	}
	position.Row = max(0, position.Row)
	position.Offset = max(0, position.Offset)
	p.historyPosition = position
	p.historyReadingVersion++
	p.historyRevealSerial++
	p.historyRevealIndex = -1
}
func (p *historyPageState) revealHistoryRow(row int, align ui.Align) {
	p.historyRevealSerial++
	p.historyRevealIndex, p.historyRevealAlign = row, align
}
func (a *App) historyView(c *ui.Context, s *session, p *page) {
	a.bindClipboard(c)
	if a.historyUI == nil {
		a.historyUI = historyui.New()
	}
	frame := a.projectHistory(c, s, p)
	a.historyMount.show(p, frame.scene, (*page).captureHistoryComponentPose, a.historyUI.ReleaseScenes)
	p.historySource = pageSource[historyui.ReadingSource]{native: a.historyUI.Source(frame.scene), owner: p, scene: frame.scene}
	bridge, commands := a.bindHistoryCommands(frame)
	report := a.historyUI.Render(c, frame.model, commands)
	a.requestAvatars(p)
	if err := a.consumeHistoryReport(frame, bridge, report); err != nil {
		a.error = err.Error()
	}
	if report.HasColumns {
		current := tablecolumns.Of(tablecolumns.Columns(a.tabLayouts[p.kind].Primary))
		a.historyUI.ColumnsOutcome(frame.scene, a.historyFrameValid(frame) && slices.Equal(current.Order, report.Reading.Columns.Order) && slices.Equal(current.Widths, report.Reading.Columns.Widths))
	}
}

// Only final primitive pose is overlaid; applied column preferences and
// business selection always remain the Core-owned values.
func (p *page) historyComponentPose() (historyui.Report, bool) {
	if p.historySource.owner != p {
		return historyui.Report{}, false
	}
	report, ok := p.historySource.native.Read()
	if !ok || report.Scene != p.historySource.scene || report.Rows != historyReadingRowsToken(p) || len(p.graph.Rows) == 0 && p.restoreUnfinished() {
		return historyui.Report{}, false
	}
	if report.Reading.Position.Row < 0 || !viewstate.ValidCoordinate(report.Reading.Position.Offset) || !viewstate.ValidCoordinate(float64(report.Reading.GraphX)) || !viewstate.ValidCoordinate(float64(report.Reading.ConditionX)) || !viewstate.ValidCoordinate(float64(report.Reading.ConditionY)) {
		return historyui.Report{}, false
	}
	return report, true
}

func historyReadingRowsToken(p *page) string {
	var rows *graph.Row
	if len(p.graph.Rows) > 0 {
		rows = &p.graph.Rows[0]
	}
	return fmt.Sprintf("history-rows:%d:%p:%d", p.commandInstance, rows, len(p.graph.Rows))
}
func (p *page) historyViewportPosition() stdwidgets.ListPosition {
	if native, ok := p.historyComponentPose(); ok && native.Reading.Version == p.historyReadingVersion {
		return native.Reading.Position
	}
	return p.historyPosition
}

// Capture the last laid-out primitive values before an absent native scene is
// released. This never installs preview columns or business selection.
func (p *page) captureHistoryComponentPose() {
	if p == nil {
		return
	}
	native, ok := p.historyComponentPose()
	if !ok {
		return
	}
	if native.Reading.Version == p.historyReadingVersion {
		p.historyPosition = native.Reading.Position
	}
	if native.Reading.GraphVersion == p.historyGraphReadingVersion {
		p.graphX = native.Reading.GraphX
	}
	if native.Reading.ConditionVersion == p.historyConditionReadingVersion {
		p.historyConditionX, p.historyConditionY = native.Reading.ConditionX, native.Reading.ConditionY
	}
}
