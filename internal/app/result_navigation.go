package app

import (
	"context"
	"fmt"
	"xggit/internal/blamestate"
	"xggit/internal/pagekind"

	"path/filepath"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
	"xggit/internal/searchread"
)

type UIBlameNavigation struct {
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
type UIResultNavigation struct {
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

func blameRowForLine(p *page, line string) (int, error) {
	if line == "" {
		if _, ok := p.blame.Selected(); ok {
			return p.blame.Row(), nil
		}
		return -1, fmt.Errorf("请先选择 Blame 行")
	}
	n, err := strconv.Atoi(line)
	if err != nil || n < 1 {
		return -1, fmt.Errorf("请输入有效的行号")
	}
	if row, ok := p.blame.RowOf(n); ok {
		return row, nil
	}
	return -1, fmt.Errorf("该行号不在当前 Blame 中")
}
func searchRowForTarget(p *page, args cmdexec.Args) (int, error) {
	if args.Path == "" && args.Line == "" {
		if p.matchRow >= 0 && p.matchRow < len(p.matches) {
			return p.matchRow, nil
		}
		return -1, fmt.Errorf("请先选择搜索结果")
	}
	if args.Path == "" || args.Line == "" {
		return -1, fmt.Errorf("请同时指定结果路径和行号")
	}
	n, err := strconv.Atoi(args.Line)
	if err != nil || n < 1 {
		return -1, fmt.Errorf("请输入有效的行号")
	}
	for i, m := range p.matches {
		if m.Path == args.Path && m.Line == n {
			return i, nil
		}
	}
	return -1, fmt.Errorf("此路径和行号不在当前搜索结果中")
}
func resultPageDisabled(s *session, p *page, id string) string {
	if p.restoreUnfinished() || p.listTarget() != nil || p.primaryJob.Busy {
		return "请等待读取完成"
	}
	if strings.HasPrefix(id, "blame.") {
		if p.kind != pagekind.Blame {
			return "请先打开 Blame 页面"
		}
		if len(p.blame.Lines()) == 0 {
			return "当前 Blame 没有可操作的行"
		}
		if id == "blame.open" && s.pages.Len() > 0 && p.repo.Location() != s.pages.At(0).repo.Location() {
			return "此 Blame 属于其他工作区，请先切回来源工作区"
		}
	} else {
		if p.kind != pagekind.Search && !hasHistory(p) {
			return "当前页面没有搜索结果"
		}
		if id == "search.select" && p.kind != pagekind.Search {
			return "请先打开代码搜索结果"
		}
		if p.kind == pagekind.Search && len(p.matches) == 0 || hasHistory(p) && len(p.graph.Rows) == 0 {
			return "当前页面没有搜索结果"
		}
		if id == "search.navigate" && hasHistory(p) && p.query.Text == "" && len(p.query.Exact) == 0 {
			return "请先执行历史搜索"
		}
	}
	return ""
}
func (a *App) validateResultCommand(id string, args cmdexec.Args) error {
	p := a.current().current()
	switch id {
	case "blame.select":
		_, err := blameRowForLine(p, args.Line)
		if err != nil {
			return err
		}
	case "search.select", "search.open":
		if p.kind == pagekind.Search {
			if _, err := searchRowForTarget(p, args); err != nil {
				return err
			}
		} else {
			if args.Path != "" || args.Line != "" {
				return fmt.Errorf("历史结果不接受文件路径和行号")
			}
			if p.row < 0 || p.row >= len(p.graph.Rows) {
				return fmt.Errorf("请先选择历史结果")
			}
		}
	}
	if id == "search.open" && p.kind == pagekind.Search && a.win == nil && a.uiPost == nil {
		return fmt.Errorf("此命令需要应用窗口")
	}
	return nil
}

// Open a page only after validating the exact payload which will be
// displayed. In WORKTREE this catches stale grep line numbers without a second
// read between validation and page publication.
func (a *App) openMatchedFile(v *readLifecycleIntent, hit gitread.Match) error {
	e := a.commands.active
	if v == nil || v.owner == nil || v.origin == nil || v.route != "search.open" || e == nil || lifecycleOf(e) != v || !e.Kernel.Running() {
		return fmt.Errorf("missing formal search result execution")
	}
	p := v.origin
	r, rev := p.repo, p.sourceRev
	reader := a.fileReader()
	a.taskRepo(&p.fileJob, r, "open-search-result", func(ctx context.Context) (func(), error) {
		load := readingLoad{ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{New: rev}, SinglePath: hit.Path}}
		if err := load.prepare(ctx, reader, r, readingPolicy{sourceVersion: rev}); err != nil {
			return nil, err
		}
		content := load.content
		return func() {
			q := newReadingPage(r, "文件 · "+filepath.Base(hit.Path), load)
			var err error
			if content.large {
				err = fmt.Errorf("搜索结果文件超过当前读取上限")
			} else {
				_, err = searchread.ContextLines(content.raw, hit)
			}
			if err != nil {
				p.fileJob.Err = err.Error()
				p.fileJob.Result = "content-error"
				p.fileJob.Completed = false
				a.commandContentFailure(err)
				return
			}
			a.cancelKeyboardTransfer()
			a.openPreparedReading(v, q, content, "source", hit.Line)
		}, nil
	})
	return nil
}

func blameNavigationState(p *page) *UIBlameNavigation {
	if p.kind != pagekind.Blame {
		return nil
	}
	lines := p.blame.Lines()
	v := &UIBlameNavigation{Count: len(lines), ProjectionToken: resultProjectionToken(p), SelectionToken: resultSelectionToken(p)}
	if row := p.blame.Row(); row >= 0 && row < len(lines) {
		v.Line = lines[row].Line
		v.Commit = lines[row].OID
		v.CanOpen = blamestate.Navigable(v.Commit)
		prev, next := p.blame.GroupRow(-1), p.blame.GroupRow(1)
		if prev != row {
			v.PreviousGroupLine = lines[prev].Line
		}
		if next != row {
			v.NextGroupLine = lines[next].Line
		}
	}
	return v
}
func resultNavigationState(p *page) *UIResultNavigation {
	if p.kind == pagekind.Search {
		v := &UIResultNavigation{ProjectionToken: resultProjectionToken(p), SelectionToken: resultSelectionToken(p), SelectionKey: resultProjection(p).value.SelectionKey, SelectedCount: p.matchSelected.Len(), Kind: "code", Count: len(p.matches), Revision: p.sourceRev, ContextState: loadState(p.searchReading.job, searchContextReady(p), false)}
		display := displayedSearchContext(p)
		v.DisplayedContextPath, v.DisplayedContextLine = display.hit.Path, display.hit.Line
		if row := p.matchRow; row >= 0 && row < len(p.matches) {
			v.Index = row + 1
			v.Path = p.matches[row].Path
			v.Line = p.matches[row].Line
			v.CanPrevious = row > 0
			v.CanNext = row+1 < len(p.matches)
		}
		return v
	}
	if hasHistory(p) && (p.query.Text != "" || len(p.query.Exact) > 0) {
		return &UIResultNavigation{Kind: "history", Count: len(p.graph.Rows), Index: p.row + 1, CanPrevious: p.row > 0, CanNext: len(p.graph.Rows) > 0 && (p.row+1 < len(p.graph.Rows) || p.more)}
	}
	return nil
}

func restoreResultSelection(p *page, saved *savedPage) {
	if len(p.matches) == 0 {
		return
	}
	p.matchSelected.Clear()
	p.matchRow = 0
	if saved == nil || saved.Reading == nil {
		p.matchSelected.Add(0)
		return
	}
	v := saved.Reading
	if v.MatchTarget != nil {
		for i, m := range p.matches {
			if m.Path == v.MatchTarget.Path && m.Line == v.MatchTarget.Line {
				p.matchRow = i
				break
			}
		}
	} else {
		p.matchRow = max(0, min(v.MatchRow, len(p.matches)-1))
	}
	if v.MatchSelectedTargets != nil {
		for _, target := range v.MatchSelectedTargets {
			for i, m := range p.matches {
				if m.Path == target.Path && m.Line == target.Line {
					p.matchSelected.Add(i)
					break
				}
			}
		}
	} else {
		for _, i := range v.MatchSelected {
			if i >= 0 && i < len(p.matches) {
				p.matchSelected.Add(i)
			}
		}
	}
}

func cancelResultOpen(s *session) {
	if s != nil {
		s.versionFilesJob.Stop()
		s.recentJob.Stop()
		s.recentJob.Err = ""
	}
	if s != nil && s.current() != nil && s.current().kind == pagekind.Search && s.current().fileJob.Busy {
		s.current().fileJob.Stop()
	}
}
