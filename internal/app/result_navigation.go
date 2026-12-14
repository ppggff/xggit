package app

import "xggit/internal/stdwidgets"

import (
	"bytes"
	"context"
	"fmt"

	"path/filepath"
	"strconv"
	"strings"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/readingcontrol"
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

func navigableBlameOID(id string) bool {
	if len(id) != 40 && len(id) != 64 {
		return false
	}
	nonzero := false
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
		nonzero = nonzero || r != '0'
	}
	return nonzero
}
func blameGroupRow(p *page, delta int) int {
	if len(p.blame) == 0 {
		return -1
	}
	row := p.blameRow
	if row < 0 || row >= len(p.blame) {
		return 0
	}
	oid := p.blame[row].OID
	for i := row + delta; i >= 0 && i < len(p.blame); i += delta {
		if p.blame[i].OID != oid {
			if delta < 0 {
				for i > 0 && p.blame[i-1].OID == p.blame[i].OID {
					i--
				}
			}
			return i
		}
	}
	return row
}
func blameRowForLine(p *page, line string) (int, error) {
	if line == "" {
		if p.blameRow >= 0 && p.blameRow < len(p.blame) {
			return p.blameRow, nil
		}
		return -1, fmt.Errorf("请先选择 Blame 行")
	}
	n, err := strconv.Atoi(line)
	if err != nil || n < 1 {
		return -1, fmt.Errorf("请输入有效的行号")
	}
	for i, l := range p.blame {
		if l.Line == n {
			return i, nil
		}
	}
	return -1, fmt.Errorf("该行号不在当前 Blame 中")
}
func searchRowForTarget(p *page, args uiCommandArgs) (int, error) {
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
	if p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil || p.restoreSearch != nil || p.historyJob.busy {
		return "请等待读取完成"
	}
	if strings.HasPrefix(id, "blame.") {
		if p.kind != "blame" {
			return "请先打开 Blame 页面"
		}
		if len(p.blame) == 0 {
			return "当前 Blame 没有可操作的行"
		}
		if id == "blame.open" && s.pages.Len() > 0 && p.repo.Location() != s.pages.At(0).repo.Location() {
			return "此 Blame 属于其他工作区，请先切回来源工作区"
		}
	} else {
		if p.kind != "search" && !hasHistory(p) {
			return "当前页面没有搜索结果"
		}
		if id == "search.select" && p.kind != "search" {
			return "请先打开代码搜索结果"
		}
		if p.kind == "search" && len(p.matches) == 0 || hasHistory(p) && len(p.graph.Rows) == 0 {
			return "当前页面没有搜索结果"
		}
		if id == "search.navigate" && hasHistory(p) && p.query.Text == "" && len(p.query.Exact) == 0 {
			return "请先执行历史搜索"
		}
	}
	return ""
}
func (a *App) validateResultCommand(id string, args uiCommandArgs) error {
	p := a.current().current()
	switch id {
	case "blame.select":
		_, err := blameRowForLine(p, args.Line)
		if err != nil {
			return err
		}
	case "search.select", "search.open":
		if p.kind == "search" {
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
	if id == "search.open" && p.kind == "search" && a.win == nil && a.uiPost == nil {
		return fmt.Errorf("此命令需要应用窗口")
	}
	return nil
}

// Open a page only after validating the exact payload which will be
// displayed. In WORKTREE this catches stale grep line numbers without a second
// read between validation and page publication.
func (a *App) openMatchedFile(v *readLifecycleIntent, hit gitread.Match) error {
	e := a.commands.active
	if v == nil || v.owner == nil || v.origin == nil || v.route != "search.open" || e == nil || e.lifecycle != v || !e.kernel.running() {
		return fmt.Errorf("missing formal search result execution")
	}
	s, p := v.owner, v.origin
	r, rev := p.repo, p.sourceRev
	scope := ""
	comp := gitread.Comparison{New: rev}
	a.taskRepo(&p.fileJob, r, "open-search-result", func(ctx context.Context) (func(), error) {
		content, err := readFilePolicy(ctx, r, comp, 1, 0, scope, false, gitread.File{Path: hit.Path}, gitread.MaxBlob, true, a)
		if err != nil {
			return nil, err
		}
		return func() {
			q := newPage(r, "文件 · "+filepath.Base(hit.Path), "compare")
			q.mode = 1
			q.comparison = comp
			q.scope = scope
			q.pendingLine = hit.Line
			q.files = []gitread.File{{Path: hit.Path}}
			q.buildTree()
			setFileIdentity(q, q.files[0])
			content.install(a, q)
			var err error
			if q.largeFile {
				err = fmt.Errorf("搜索结果文件超过当前读取上限")
			} else {
				_, err = searchread.ContextLines(q.raw, hit)
			}
			if err != nil {
				p.fileJob.err = err.Error()
				p.fileJob.result = "content-error"
				p.fileJob.completed = false
				a.commandContentFailure(err)
				return
			}
			a.cancelKeyboardTransfer()
			if dest := a.matchingReadingPage(s, q); dest != nil && dest.hasSource() && dest.preview == 1 &&
				!dest.fileJob.busy && !dest.detailJob.busy && bytes.Equal(dest.raw, q.raw) {
				a.activateSearchResult(v, dest, hit.Line)
				return
			}
			a.addPage(s, q)
		}, nil
	})
	return nil
}
func (a *App) activateSearchResult(v *readLifecycleIntent, dest *page, line int) {
	s := v.owner
	plan, err := a.preparePageOpen(s, v.origin, pageOpenPlan{destination: dest, activate: true})
	if err != nil {
		a.commands.active.fail("invalid_target", err.Error())
		return
	}
	position, err := dest.body.PlanReader("source", readingcontrol.Request{Mode: "goto.apply", Line: strconv.Itoa(line), HasLine: true}, dest.body.Reading(), a.fileBodyDiffOptions(dest))
	if err != nil {
		a.commandContentFailure(err)
		return
	}
	before := a.lifecycleValue(s, v.origin, v.origin.repo, "reading")
	after := a.lifecycleValue(s, dest, dest.repo, "activated")
	a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
		plan.install()
		dest.body.Install(position)
		dest.bodyReadingVersion++
		dest.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: dest.bodyReadingVersion}
	})
}

func blameNavigationState(p *page) *UIBlameNavigation {
	if p.kind != "blame" {
		return nil
	}
	v := &UIBlameNavigation{Count: len(p.blame), ProjectionToken: resultProjectionToken(p), SelectionToken: resultSelectionToken(p)}
	if row := p.blameRow; row >= 0 && row < len(p.blame) {
		v.Line = p.blame[row].Line
		v.Commit = p.blame[row].OID
		v.CanOpen = navigableBlameOID(v.Commit)
		prev, next := blameGroupRow(p, -1), blameGroupRow(p, 1)
		if prev != row {
			v.PreviousGroupLine = p.blame[prev].Line
		}
		if next != row {
			v.NextGroupLine = p.blame[next].Line
		}
	}
	return v
}
func resultNavigationState(p *page) *UIResultNavigation {
	if p.kind == "search" {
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

func selectedBlameLine(p *page) int {
	if p.kind == "blame" && p.blameRow >= 0 && p.blameRow < len(p.blame) {
		return p.blame[p.blameRow].Line
	}
	return 0
}
func restoreBlameSelection(p *page, saved savedPage) {
	p.blameRow = -1
	if saved.BlameLine > 0 {
		for i, l := range p.blame {
			if l.Line == saved.BlameLine {
				p.blameRow = i
				break
			}
		}
	} else if saved.BlameRow >= 0 && saved.BlameRow < len(p.blame) {
		p.blameRow = saved.BlameRow
	}
	// A saved viewport may deliberately be far from the selected line. Only
	// supply the selected-line default when no reading snapshot was installed.
	if p.blameRow >= 0 && saved.Reading == nil {
		p.restoreBlamePosition(stdwidgets.ListPosition{Row: p.blameRow})
	}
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
		s.versionFilesJob.stop()
		s.recentJob.stop()
		s.recentJob.err = ""
	}
	if s != nil && s.current() != nil && s.current().kind == "search" && s.current().fileJob.busy {
		s.current().fileJob.stop()
	}
}
