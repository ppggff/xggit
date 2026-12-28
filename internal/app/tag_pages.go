package app

// Cross-feature coordination. Resolve and open a tag in the current source and record its
// navigation target.

import (
	"fmt"
	"xggit/internal/feature/sidebar"
	"xggit/internal/pageview"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

func tagOf(e *cmdexec.Execution) *tag.Open { return cmdexec.ValueOf[tag.Open](e) }

// tagHost serves tag commands from the page they start from.
type tagHost struct {
	featureHost
	owner    *session
	origin   *page
	location string
	front    bool
	row      string // the sidebar row the command came from, if any
}

func newTagHost(t availabilityContext) tagHost {
	h := tagHost{featureHost: featureHost{t.App}, owner: t.owner, origin: t.page}
	if h.origin != nil {
		h.location, h.front = h.origin.repo.Location(), h.a.current() == h.owner && h.owner.current() == h.origin
	}
	return h
}

func (h tagHost) Source() (tag.Source, error) {
	if h.owner == nil || h.origin == nil {
		return tag.Source{}, fmt.Errorf("当前页面不支持此阅读操作")
	}
	if h.owner.unavailable.Present() {
		return tag.Source{}, fmt.Errorf("仓库暂不可用，请重试")
	}
	return tag.Source{Location: h.origin.repo.Location(), Worktree: h.origin.repo.Path, Front: h.front, Window: h.a.win != nil || h.a.uiPost != nil,
		Guard: h.a.liveHistoryGuard(h.owner, h.origin)}, nil
}

func (h tagHost) Object(name string) string {
	for _, ref := range h.owner.refs {
		if ref.Kind == "tag" && ref.Name == name {
			if ref.ObjectOID == "" {
				return ref.OID
			}
			return ref.ObjectOID
		}
	}
	return ""
}

func (h tagHost) hold(p *page) tagPage { return tagPage{h, p} }

func (h tagHost) Find(target tag.Target) (tag.Page, bool) {
	for _, p := range h.owner.pages.All() {
		if p.repo.Location() == h.location && p.Kind() == pagekind.Tag && p.shownTag() == target {
			return h.hold(p), true
		}
	}
	return nil, false
}

func (h tagHost) Create(target tag.Target) (tag.Page, *gitread.Binding, error) {
	binding, err := h.a.bindingForTask(h.a.executionForLocation(h.location))
	if err != nil {
		return nil, nil, err
	}
	p := newPage(h.origin.repo, "Tag · "+refname.Label(target.Name), pagekind.Tag)
	p.showTag(target)
	return h.hold(p), binding, nil
}

func (h tagHost) Leave(next tag.Page) error {
	if v, ok := next.(tagPage); ok && v.page == h.origin {
		return nil
	}
	return h.a.handoffCollaborationInput(h.owner, h.origin)
}

func (h tagHost) Open(e *cmdexec.Execution, v tag.Page, effects []cmdkernel.Effect) error {
	s, p := h.owner, v.(tagPage).page
	opening, err := h.a.preparePageOpen(s, h.origin, pageOpenPlan{destination: p, create: !s.pages.Contains(p), activate: h.front})
	if err != nil {
		return err
	}
	if h.front {
		h.a.cancelKeyboardTransfer()
		cancelResultOpen(s)
		s.stopWorktreeRead()
		s.stopLocateRead()
	}
	if h.row != "" {
		old, next := effects[0].Before.Clone(), effects[0].Before.Clone()
		old.Reference, next.Reference = h.origin.sidebar.Cursor(), h.row
		effects = append(effects, cmdkernel.Effect{Kind: "sidebar.cursor.applied", Before: old, After: next})
	}
	return e.Kernel.Commit(h.a.liveHistoryGuard(s, h.origin), effects, func() cmdkernel.StateToken {
		opening.install()
		h.selectRow()
		return h.a.uiStateToken()
	})
}

func (h tagHost) selectRow() {
	if h.row == "" {
		return
	}
	context := sidebarContext(h.owner, h.origin)
	h.origin.bindSidebarRows(h.a.sideRows(&context), h.row)
}

func (h tagHost) Read(e *cmdexec.Execution, v tag.Page) {
	h.a.withLocationBinding(e, func() { h.a.loadTag(v.(tagPage).page, true) })
}

func (h tagHost) Remember(v tag.Page) { h.a.rememberTagPage(h.owner, v.(tagPage).page) }

func (a *App) rememberTagPage(s *session, p *page) {
	a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: p, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: p.Title()})
}

// tagPage is a page a command opens, together with where it came from.
type tagPage struct {
	host tagHost
	page *page
}

func (v tagPage) ID() string           { return v.page.ID() }
func (v tagPage) Content() tag.Content { return v.page.tagContent }
func (v tagPage) Owner() cmdkernel.Owner {
	return v.host.a.historyOwnerGuard(v.host.owner, v.page).Owner
}

func (v tagPage) Target() tag.Target {
	if v.page.Kind() != pagekind.Tag {
		return tag.Target{}
	}
	return v.page.shownTag()
}

func (v tagPage) Guard() cmdkernel.Guard {
	h := v.host
	if h.owner.unavailable.Present() || h.origin.repo.Location() != h.location || v.page.repo.Location() != h.location {
		return cmdkernel.Guard{}
	}
	return h.a.liveHistoryGuard(h.owner, v.page)
}

// opensTag returns the command that is opening p, if e is one.
func opensTag(e *cmdexec.Execution, p *page) *tag.Open {
	if v := tagOf(e); v != nil {
		if held, ok := v.Page().(tagPage); ok && held.page == p {
			return v
		}
	}
	return nil
}

// A tag that has no history opens its own page from the sidebar. It stays one
// sidebar.navigate command, which also moves the cursor.
func (a *App) resolveSidebarTag(args sidebar.Navigate) (tag.Host, feature.Intent[tag.Host], *session, error) {
	if args.Direction != "activate" {
		return nil, nil, nil, nil
	}
	s := a.current()
	if s == nil || s.current() == nil {
		return nil, nil, nil, fmt.Errorf("请先打开仓库")
	}
	key := args.Target
	if key == "" {
		key = s.current().sidebar.Cursor()
	}
	rows, _ := a.sidebarRowsSnapshot(s)
	for _, row := range rows {
		if sidebarRowKey(row) != key || row.Kind != "tag" || row.Header || row.Folder || refname.HasHistory(s.refs, row.Target) {
			continue
		}
		if a.closing {
			return nil, nil, nil, fmt.Errorf("应用正在关闭")
		}
		target, err := a.commandTarget(true, commandInput{Repository: s.repo.Identity(), Page: s.current().ID()})
		if err != nil {
			return nil, nil, nil, err
		}
		h := newTagHost(target)
		h.row = key
		v, err := tag.Prepare(h, tag.OpenRequest{Target: row.Target, Worktree: s.repo.Path})
		if err != nil {
			return nil, nil, nil, err
		}
		return h, v, s, nil
	}
	return nil, nil, nil, nil
}

// shownTag is the tag the page is for.
func (p *page) shownTag() tag.Target {
	return tag.Target{Name: p.tag.Name(), Object: p.SourceRevision()}
}

// showTag makes the page one for that tag. The search field starts with its name.
func (p *page) showTag(v tag.Target) {
	p.installPageState(p.WithRevision(v.Object))
	p.tag = p.tag.WithName(v.Name)
	p.installTimeline(p.timeline.WithDraft(p.timeline.Draft().WithText(v.Name)))
}

// savedSearchText is the search text of a saved page. A tag page keeps its name
// there, whatever has been typed into its search field since.
func (p *page) savedSearchText() string {
	if p.Kind() == pagekind.Tag {
		return p.tag.Name()
	}
	return p.timeline.Draft().Text()
}

func (p *page) savedInputs() *pageInputs {
	v := captureInputs(p)
	v.Text = p.savedSearchText()
	return v
}

// tagUIState is nil for other pages.
func tagUIState(p *page) *tag.Summary {
	if p.Kind() != pagekind.Tag {
		return nil
	}
	request := ""
	if c := p.primaryJob.Command; p.primaryJob.Busy && c != nil && opensTag(c.Execution, p) != nil && c.Execution.Kernel.Running() {
		request = c.Execution.Result.RequestID
	}
	return tag.Summarize(p.shownTag(), p.tagContent, request)
}

func (p *page) showRecentTag(target tag.Target, content tag.Content) {
	p.showTag(target)
	p.tagContent = content
}

func tagTop(p *page) listTop {
	reading := p.tagReadingValue()
	return listTop{at: feature.PresentationSummary{Field: "tag", Size: reading.Y, Serial: p.tag.Moved()},
		move: func() { p.tag = p.tag.MovedTo(pageview.Reading{X: reading.X}) }}
}
