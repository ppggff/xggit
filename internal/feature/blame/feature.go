package blame

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/tablecolumns"
)

// Host is what the commands need from the application. It is bound to the page a
// command names.
type Host interface {
	feature.ColumnsHost
	// Page is the page as it is now.
	Page() Page
	// SetState changes the page. Commands do so only while Commit installs.
	SetState(State)
	// StopOpening gives up the commands that still open the commit of a line on
	// the page.
	StopOpening()
}

// Page is a page as a command finds it.
type Page struct {
	Open       bool // it shows the origins of lines
	Reading    bool // it reads, or will before long
	Unfinished bool // what was saved of it is not shown yet, and may need another try
	Elsewhere  bool // it belongs to another worktree than the first page

	Covered     bool // a panel lies over the workspace
	Unavailable bool // the repository cannot be read at the moment
	Window      bool // there is a window to open pages in

	Revision, Path   string
	Read             uint64 // which read has filled it
	Lines, Selection string // versions of the list and of its selection
	State            State
}

// Feature is everything these pages add to the application, apart from opening
// one, which works like opening any other page of a file.
func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	line := text("line", "行号")
	line.Required = true
	reveal := feature.Parameter{Name: "reveal", Title: "滚动到所选行", Type: "boolean"}
	return feature.Feature[Host]{
		Name:  "blame",
		Rules: []feature.Rule[Host]{{ID: feature.AvailableResult, Unavailable: unavailable}},
		Parts: []feature.Part{savedPosition, savedSelection},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "blame.select", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("blame.selection.applied", "reading.navigation.requested"), Exports: lineExports(), Title: "选择 Blame 行", Action: "layout",
				Parameters: []feature.Parameter{line, text("repository", "仓库 ID"), text("page", "页面 ID"), text("projectionToken", "结果列表版本"), text("selectionToken", "结果选集版本"), feature.From(text("target", "提交 ID"), feature.FromCommit), reveal},
				Needs:      feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableResult, State: feature.StateHistory, Result: feature.ResultSelection,
			}, selectLine),
			feature.NewCommand(feature.Definition{
				ID: "blame.move", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("blame.selection.applied", "reading.navigation.requested"), Exports: lineExports(), Title: "移动 Blame 选择", Action: "layout",
				Parameters: []feature.Parameter{{Name: "direction", Title: "移动方向", Type: "string", Required: true, Enum: []string{"previous", "next", "previous-commit", "next-commit", "first", "last"}}, text("repository", "仓库 ID"), text("page", "页面 ID"), text("projectionToken", "结果列表版本"), text("selectionToken", "结果选集版本"), reveal},
				Needs:      feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableResult, State: feature.StateHistory, Result: feature.ResultSelection,
			}, moveSelection),
			feature.NewLocate(feature.Definition{
				ID: "blame.open", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("blame.line.selected").And(feature.LocateCommit()), Exports: feature.HistoryExports(), Title: "打开归因提交", Action: "locate",
				Parameters: []feature.Parameter{text("line", "行号"), text("page", "页面 ID"), text("repository", "仓库 ID"), feature.From(text("target", "提交 ID"), feature.FromCommit)},
				Needs:      feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableResult, State: feature.StateHistory, Result: feature.ResultSelection, Async: true,
			}, openOrigin),
			feature.NewCommand(feature.Definition{
				ID: "blame.columns", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("blame.columns.saved", "reading.presentation.applied"), Title: "设置Blame列布局", Action: "layout", Parameters: feature.ColumnParameters("Blame"),
				Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateTabLayout, Result: feature.ResultReading,
			}, arrangeColumns),
		},
	}
}

// Columns is the table of the lines.
var Columns = tablecolumns.Table{
	IDs:    []string{"commit", "author", "line", "text"},
	Titles: map[string]string{"提交": "commit", "Commit": "commit", "作者": "author", "Author": "author", "行": "line", "Line": "line", "内容": "text", "Content": "text"},
}

func unavailable(h Host, q feature.Question) string {
	p := h.Page()
	if p.Covered {
		return "请先关闭当前面板"
	}
	if reason := p.blocked(); reason != "" {
		return reason
	}
	if q.Command == "blame.open" && p.Elsewhere {
		return "此 Blame 属于其他工作区，请先切回来源工作区"
	}
	return ""
}

// blocked is why no line of the page can be selected.
func (p Page) blocked() string {
	switch {
	case p.Reading || p.Unfinished:
		return "请等待读取完成"
	case !p.Open:
		return "请先打开 Blame 页面"
	case len(p.State.content.lines) == 0:
		return "当前 Blame 没有可操作的行"
	}
	return ""
}

// Navigation is what a query tells about the selected line and where the
// selection can go from there.
type Navigation struct {
	ProjectionToken   string `json:"projectionToken"`
	SelectionToken    string `json:"selectionToken"`
	OpeningCommit     string `json:"openingCommit,omitempty"`
	OpenRequestID     string `json:"openRequestId,omitempty"`
	Count             int    `json:"count"`
	Line              int    `json:"line"`
	Commit            string `json:"commit,omitempty"`
	CanOpen           bool   `json:"canOpen"`
	PreviousGroupLine int    `json:"previousGroupLine"`
	NextGroupLine     int    `json:"nextGroupLine"`
}

// Navigation is told under the versions of the list and of its selection. The
// mounted page supplies the command that is opening a commit.
func (s State) Navigation(lines, selection string) *Navigation {
	v := &Navigation{Count: len(s.content.lines), ProjectionToken: lines, SelectionToken: selection}
	line, ok := s.Selected()
	if !ok {
		return v
	}
	v.Line, v.Commit, v.CanOpen = line.Line, line.OID, Navigable(line.OID)
	if previous := s.GroupRow(-1); previous != s.row {
		v.PreviousGroupLine = s.content.lines[previous].Line
	}
	if next := s.GroupRow(1); next != s.row {
		v.NextGroupLine = s.content.lines[next].Line
	}
	return v
}

func summary(p Page, row int) feature.SelectionSummary {
	lines := p.State.content.lines
	v := feature.SelectionSummary{Kind: "blame", Revision: p.Revision, Path: p.Path, Count: len(lines)}
	if row >= 0 && row < len(lines) {
		v.Line, v.Commit, v.Index, v.SelectedCount = lines[row].Line, lines[row].OID, row+1, 1
	}
	return v
}

// The selection was checked again by Apply, even when reselecting the same
// row did not publish a scroll or a change. Uncommitted lines have no OID.
func lineExports() feature.Exports {
	v := feature.PageExports()
	v.Fields |= feature.FromCommit | feature.FromPath
	v.Confirmed = true
	v.Content = func(t cmdkernel.Target) (string, string) {
		if row := feature.SelectionFact.In(t); row != nil && row.Kind == "blame" && row.SelectedCount == 1 {
			if Navigable(row.Commit) {
				return row.Commit, row.Path
			}
			return "", row.Path
		}
		return "", ""
	}
	return v
}
