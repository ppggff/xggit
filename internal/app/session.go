package app

import (
	"sort"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"
)

// Saved sessions intentionally contain query inputs, not cached Git objects.
// Reopening always re-reads repository state through the read-only service.
type savedSession struct {
	EntryID, SourceID                   string `json:",omitempty"`
	SideCursorKey                       string
	SidePosition                        stdwidgets.ListPosition
	FilterCollapsed                     map[string]bool
	Temporary                           string
	Trail                               savedTrail
	Undo, Redo                          []savedUndo
	GroupSort                           map[string]sidebar.Order
	Collapsed                           map[string]bool
	Pages                               []savedPage
	WorkPages                           []savedPage
	Active                              int
	RefsOnly                            bool `json:",omitempty"` // legacy migration
	SideMode                            string
	Path                                string
	Included, Hidden                    map[string]bool
	Text, Kind, QueryPath, Since, Until string
	SideFilter, SideSort                string
	Folds                               map[string]bool
}

func (a *App) captureSessions() {
	a.prefs.OpenSessions, a.prefs.ActiveRepo = a.captureSessionState()
}

// Capture the current owner-thread reading, without changing prefs mirrors or
// running a user action. A lifecycle retaining it uses cloneCatalogReading to
// detach all nested reading values before installing a different owner.
func captureSessionReading(s *session) savedSession {
	if s.unavailable != nil {
		return *s.unavailable
	}
	p := s.pages.At(0)
	var pages []savedPage

	for _, page := range s.pages.All() {
		pages = append(pages, pageSnapshot(page))
	}
	var workPages []savedPage
	paths := make([]string, 0, len(s.workPages))
	for path := range s.workPages {
		if path != s.repo.Path {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		workPages = append(workPages, pageSnapshot(s.workPages[path]))
	}
	inputs := captureInputs(p)
	if pages[0].Inputs != nil {
		inputs = pages[0].Inputs
	}
	stacks := s.undo.Save()
	return savedSession{Temporary: s.temporary, Trail: captureTrail(s), Undo: saveUndo(stacks.Undo), Redo: saveUndo(stacks.Redo), WorkPages: workPages, Pages: pages, Active: s.pages.Index(), Path: s.repo.Location(), Text: inputs.Text, Kind: inputs.Kind, QueryPath: inputs.Path, Since: inputs.Since, Until: inputs.Until, Folds: p.timeline.Folds()}
}

func (a *App) captureSessionState() ([]savedSession, string) {
	var sessions []savedSession
	active := a.prefs.ActiveRepo
	for _, s := range a.sessions.All() {
		a.captureSidebarComponentReading(s)
		sessions = append(sessions, captureSessionReading(s))
	}
	seen := map[string]bool{}
	if a.catalog.Store() != nil {
		catalog := a.catalog.Store().Snapshot()
		for i := range sessions {
			saved := &sessions[i]
			lookup := a.sessions.At(i).repo.Identity()
			if a.sessions.At(i).unavailable != nil && saved.SourceID != "" {
				lookup = saved.SourceID
			}
			ref, ok := catalog.Resolve(lookup)
			if !ok {
				ref, ok = catalog.Resolve(saved.Path)
			}
			if ok {
				saved.EntryID, saved.SourceID = ref.EntryID, ref.SourceID
			}
		}
	}
	for _, saved := range sessions {
		seen[saved.Path] = true
	}
	for _, saved := range a.restore {
		if _, pending := a.pendingRestores[saved.Path]; pending && !seen[saved.Path] {
			sessions = append(sessions, saved)
			seen[saved.Path] = true
		}
	}
	if s := a.current(); s != nil {
		active = s.repo.Location()
	} else if _, pending := a.pendingRestores[active]; !pending {
		active = ""
	}
	return sessions, active
}
func (a *App) restoreSession(s *session, snapshots ...savedSession) {
	defer a.initializeSessionReadingOptions(s)
	if len(snapshots) == 0 {
		snapshots = a.restore
	}
	for _, saved := range snapshots {
		if !a.catalogReadingMatches(saved, s) {
			continue
		}
		p := s.pages.At(0)
		s.current().sideReading = s.current().sideReading.Restored(saved.SidePosition)
		s.current().sidebar = s.current().sidebar.WithFilterCollapsed(saved.FilterCollapsed)
		s.temporary = saved.Temporary
		s.current().sidebar = s.current().sidebar.WithOrders(saved.GroupSort)
		s.current().sidebar = s.current().sidebar.WithMode(saved.SideMode)
		if s.current().sidebar.Mode() == "" && saved.RefsOnly {
			s.current().sidebar = s.current().sidebar.WithMode("仅引用")
		}
		s.current().sidebar = s.current().sidebar.WithMode(s.current().sidebar.Scope())
		s.current().sidebar = s.current().sidebar.WithCollapsed(saved.Collapsed)
		if saved.Included != nil {
			s.current().timeline = s.current().timeline.WithIncluded(saved.Included)
		}
		if saved.Hidden != nil {
			s.current().timeline = s.current().timeline.WithHidden(saved.Hidden)
		}
		if saved.Folds != nil {
			p.timeline = p.timeline.WithFolds(saved.Folds)
		}
		// Workspaces without saved pages kept only these inputs of the main list.
		p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText(saved.Text).WithKind(saved.Kind))
		{
			nextQuery := p.timeline.Query()
			nextQuery.Text, nextQuery.Kind, nextQuery.Regexp = shownHistorySearch(p)
			p.timeline = p.timeline.WithQuery(nextQuery)
		}
		{
			nextQuery := p.timeline.Query()
			nextQuery.Path, nextQuery.Since, nextQuery.Until = saved.QueryPath, saved.Since, saved.Until
			p.timeline = p.timeline.WithQuery(nextQuery)
		}
		s.current().sidebar = s.current().sidebar.WithFilter(saved.SideFilter).WithSort(sidebar.KnownSort(saved.SideSort))
		s.current().sidebar = s.current().sidebar.WithCursor(saved.SideCursorKey)
		if len(saved.Pages) > 0 {
			pages := make([]*page, len(saved.Pages))
			for i, v := range saved.Pages {
				if v.Sidebar == nil {
					v.Sidebar = &savedSidebar{Filter: saved.SideFilter, Sort: saved.SideSort, Mode: saved.SideMode, Cursor: saved.SideCursorKey, Position: saved.SidePosition, Collapsed: saved.Collapsed, FilterCollapsed: saved.FilterCollapsed, GroupSort: saved.GroupSort}
				}
				if v.ReferenceMode == "" && i == 0 {
					v.ReferenceMode = "all"
					if len(saved.Included) > 0 {
						v.ReferenceMode = "selected"
					}
					v.Included, v.Hidden = cloneFlags(saved.Included), cloneFlags(saved.Hidden)
				}
				p := newPage(s.repo, v.Title, v.Kind)
				applyPageInputs(p, v)
				snapshot := v
				p.awaitRestore(&snapshot)
				pages[i] = p
			}
			mains := map[string]*page{}
			for _, v := range saved.WorkPages {
				if v.Sidebar == nil {
					v.Sidebar = &savedSidebar{Filter: saved.SideFilter, Sort: saved.SideSort, Mode: saved.SideMode, Cursor: saved.SideCursorKey, Position: saved.SidePosition, Collapsed: saved.Collapsed, FilterCollapsed: saved.FilterCollapsed, GroupSort: saved.GroupSort}
				}
				if v.ReferenceMode == "" && v.Kind == pagekind.History {
					v.ReferenceMode = "all"
					if len(saved.Included) > 0 {
						v.ReferenceMode = "selected"
					}
					v.Included, v.Hidden = cloneFlags(saved.Included), cloneFlags(saved.Hidden)
				}
				p := newPage(s.repo, v.Title, v.Kind)
				applyPageInputs(p, v)
				snapshot := v
				p.awaitRestore(&snapshot)
				key := gitread.Placeholder(v.Path).Path
				if key != "" && key != s.repo.Path {
					mains[key] = p
				}
			}
			s.installSourcePages(pages, saved.Active, mains)
		}
		restoreTrail(s, saved.Trail)
		s.undo = restoredUndoHistory(loadUndo(saved.Undo), loadUndo(saved.Redo)).Normalized()
		break
	}
}
func (a *App) nextOpen() {
	if a.closing || a.openJob.Busy {
		return
	}
	if len(a.openQueue) > 0 {
		path := a.openQueue[0]
		a.openQueue = a.openQueue[1:]
		a.readRepositorySnapshot(path)
	} else if a.restoreActive != "" {
		for _, s := range a.sessions.All() {
			if s.repo.Location() == a.restoreActive {
				a.selectRepository(s)
				break
			}
		}
		a.restoreActive = ""
	}
	if len(a.openQueue) == 0 && !a.openJob.Busy {
		a.startupNavigated = false
	}
	a.finishWorkspaceStartup()
}

func pageSnapshot(p *page) savedPage {
	// A history read is still reconstructing an already-installed snapshot.
	// Do not save an empty reader/selection if exit or a periodic checkpoint
	// happens between repository identity, history and file completions.
	if saved := p.primary.next.saved; saved != nil {
		v := *saved
		normalizeLegacySearch(&v)
		v.PageID = p.id
		v.RelatedOrigin = p.relatedOrigin
		v.RequestedQuery = savedRequestedQuery(p)
		v.FailedQuery = failedQuery(p)
		v.Sidebar = capturePageSidebar(p)
		v.ReadingOptions = encodePageReadingOptions(p.readingOptions)
		if p.inputsRestored || p.listTarget() != nil {
			v.Collaboration = p.savedCollaborationView()
			v.Reading = saved.readingWithPageContext(p)
			v.DiffContext, v.FullContext = p.fileBody.Context(), p.fileBody.Full()
		}
		v.ReferenceMode, v.Included, v.Hidden = p.timeline.ReferenceMode(), cloneFlags(p.timeline.Included()), cloneFlags(p.timeline.Hidden())
		if p.inputsRestored {
			v.Inputs = p.savedInputs()
			v.SearchText, v.SearchKind, v.SearchRegexp = p.savedSearchText(), p.timeline.Draft().Kind(), p.timeline.Draft().Regexp()
		}
		return v
	}
	v := capturePage(p)
	p.saveWaitingBlame(&v)
	p.saveWaitingSearch(&v)
	return v
}

func (a *App) sessionForPage(p *page) *session {
	for _, s := range a.sessions.All() {
		for _, candidate := range s.pages.All() {
			if candidate == p {
				return s
			}
		}
	}
	return nil
}
