package search

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/tablecolumns"
)

// Host binds both kinds of searches to the same explicit owner. The record
// store does not require a page of results and the page cannot save records.
type Host interface {
	feature.ColumnsHost
	Page() Page
	Actions() PageActions
	SavedSearches() RecordStore
}

// PageActions are limited to the page selected by the request.
type PageActions interface {
	// SetState changes the page.
	SetState(State)
	// StopOpening gives up the file that is being opened from the page.
	StopOpening()
	// ReadNearby reads the file around the match under the cursor for a command,
	// if the page wants another than it has.
	ReadNearby(*cmdexec.Execution)
}

// Page is a page as a command finds it.
type Page struct {
	Open      bool // it shows what a search has found
	History   bool // it lists commits instead
	Reading   bool
	Restoring bool // the repository it was saved for is not confirmed yet

	Covered     bool // a panel lies over the workspace
	Unavailable bool // the repository cannot be read at the moment
	Window      bool // there is a window, so files can be read

	Revision        string
	List, Selection string // versions of the list and of its selection
	State           State
}

// Feature registers saved queries and the pages that display their matches.
func Feature() feature.Feature[Host] {
	text := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string"}
	}
	operation := feature.Parameter{Name: "operation", Title: "区间操作", Type: "string", Enum: []string{"replace", "add", "remove"}}
	return feature.Feature[Host]{
		Name:  "search",
		Rules: []feature.Rule[Host]{{ID: feature.AvailableResult, Unavailable: unavailable}},
		Parts: []feature.Part{savedPlace, savedQuery, savedPanel},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "search.record.manage", Target: feature.TargetPolicy{Interrupt: feature.WithinRepository}, Outcomes: feature.Publishes("search.record.applied"), Exports: feature.RepositoryExports(), Title: "管理搜索记录", Action: "search-record",
				Parameters: []feature.Parameter{
					{Name: "mode", Title: "记录操作", Type: "string", Required: true, Enum: []string{"star", "unstar", "delete", "clear-recent"}},
					{Name: "target", Title: "搜索记录 ID", Type: "string"},
					{Name: "repository", Title: "仓库身份", Type: "string"},
				},
				Needs: feature.NeedsRepository, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableBase,
				State: feature.StateRepositoryPreferences, Result: feature.ResultPreferences,
			}, prepareManage),
			feature.NewCommand(feature.Definition{
				ID: "search.select", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("search.context.target.applied", "search.selection.applied").And(feature.PageRead()), Title: "选择代码搜索结果", Action: "search-navigation",
				Parameters: []feature.Parameter{
					{Name: "mode", Title: "选择方式", Type: "string", Enum: []string{"replace", "all", "clear", "toggle", "range", "ranges"}},
					feature.From(text("path", "文件路径"), feature.FromPath), text("line", "行号"), text("repository", "仓库 ID"), text("page", "页面 ID"), text("projectionToken", "结果列表版本"), text("selectionToken", "结果选集版本"), text("cursor", "光标行序号"), text("first", "起点行序号"), text("last", "终点行序号"),
					operation,
					{Name: "ranges", Title: "区间操作数组", Type: "object[]", Fields: []feature.Parameter{text("first", "起点行序号"), text("last", "终点行序号"), operation}},
					{Name: "reveal", Title: "滚动到所选行", Type: "boolean"},
				},
				Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitResolved, Availability: feature.AvailableResult, State: feature.StateHistory, Result: feature.ResultSelection, Async: true,
			}, selectMatches),
			feature.NewCommand(feature.Definition{
				ID: "search.columns", Target: feature.TargetPolicy{Interrupt: feature.WithinPage}, Outcomes: feature.Publishes("search.columns.saved", "reading.presentation.applied"), Title: "设置搜索列布局", Action: "layout", Parameters: feature.ColumnParameters("搜索"),
				Needs: feature.NeedsPage, Uncovered: true, Admission: feature.AdmitExplicitOwner, Availability: feature.AvailableBase, State: feature.StateTabLayout, Result: feature.ResultReading,
			}, arrangeColumns),
		},
	}
}

// Columns is the table of the matches.
var Columns = tablecolumns.Table{
	IDs:    []string{"path", "line", "text"},
	Titles: map[string]string{"文件": "path", "File": "path", "行": "line", "Line": "line", "内容": "text", "Content": "text"},
}

func unavailable(h Host, _ feature.Question) string {
	p := h.Page()
	if p.Covered {
		return "请先关闭当前面板"
	}
	return p.Blocked()
}

// Blocked is why no match of the page can be selected.
func (p Page) Blocked() string {
	waiting := p.State.Pending()
	switch {
	case p.Reading || p.Restoring || waiting:
		return "请等待读取完成"
	case p.History:
		return "请先打开代码搜索结果"
	case !p.Open || p.State.Count() == 0:
		return "当前页面没有搜索结果"
	}
	return ""
}

// Navigation is what a query tells about the match under the cursor and where
// the cursor can go from there. A search of the history is told the same way.
type Navigation struct {
	ProjectionToken      string `json:"projectionToken,omitempty"`
	SelectionToken       string `json:"selectionToken,omitempty"`
	SelectionKey         string `json:"selectionKey,omitempty"`
	SelectedCount        int    `json:"selectedCount"`
	Kind                 string `json:"kind"`
	Count                int    `json:"count"`
	Index                int    `json:"index"`
	Path                 string `json:"path,omitempty"`
	Line                 int    `json:"line,omitempty"`
	Revision             string `json:"revision,omitempty"`
	CanPrevious          bool   `json:"canPrevious"`
	CanNext              bool   `json:"canNext"`
	ContextState         string `json:"contextState,omitempty"`
	DisplayedContextPath string `json:"displayedContextPath,omitempty"`
	DisplayedContextLine int    `json:"displayedContextLine,omitempty"`
}

// Navigation needs the application to add the versions of the list and of its
// selection, and how far reading the file has come.
func (s State) Navigation(selected feature.SelectionSummary) *Navigation {
	v := &Navigation{Kind: "code", Revision: selected.Revision, SelectionKey: selected.SelectionKey, SelectedCount: s.chosen.Len(), Count: len(s.results.hits)}
	if hit, ok := s.Displayed(); ok {
		v.DisplayedContextPath, v.DisplayedContextLine = hit.Path, hit.Line
	}
	if hit, ok := s.at(s.row); ok {
		v.Index, v.Path, v.Line = s.row+1, hit.Path, hit.Line
		v.CanPrevious, v.CanNext = s.row > 0, s.row+1 < v.Count
	}
	return v
}

// Summary names what is selected in the results of a version.
func (s State) Summary(revision string) feature.SelectionSummary {
	return s.summary(revision, s.row, s.chosen.Sorted())
}

func (s State) summary(revision string, row int, rows []int) feature.SelectionSummary {
	v := feature.SelectionSummary{Kind: "code", Revision: revision, Count: len(s.results.hits), SelectedCount: len(rows)}
	if hit, ok := s.at(row); ok {
		v.Path, v.Line, v.Index = hit.Path, hit.Line, row+1
	}
	sum := sha256.New()
	var number [8]byte
	add := func(n int) {
		binary.LittleEndian.PutUint64(number[:], uint64(n))
		sum.Write(number[:])
	}
	for _, i := range rows {
		hit := s.results.hits[i]
		add(len(hit.Path))
		sum.Write([]byte(hit.Path))
		add(hit.Line)
	}
	v.SelectionKey = fmt.Sprintf("%x", sum.Sum(nil))
	return v
}
