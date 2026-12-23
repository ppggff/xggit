package app

import (
	"fmt"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

type savedTrail struct {
	Visits []savedPage
	Index  int
}

// A branch traversal can carry thousands of ordered starting IDs in
// its applied query, its request and each stop on the same page. Only
// detached, immutable navigation snapshots may use the same backing array.
const largeVisitTips = 128

func (p *savedPage) shareFrozenTips(previous []string) {
	if len(p.Query.Tips) < largeVisitTips {
		return
	}
	if slices.Equal(p.Query.Tips, previous) {
		p.Query.Tips = previous
	}
	p.Query.Tips = slices.Clip(p.Query.Tips)
	for _, request := range []*QueryFailure{p.RequestedQuery, p.FailedQuery} {
		if request != nil && slices.Equal(request.Query.Tips, p.Query.Tips) {
			request.Query.Tips = p.Query.Tips
		}
	}
}

// Apply only to newly decoded, privately owned trails. Keep at most
// one candidate per page during the pass. The wire schema stays unchanged.
func (t *savedTrail) shareDecodedTips() {
	type owner struct{ page, path string }
	var last map[owner][]string
	for i := range t.Visits {
		p := &t.Visits[i]
		if len(p.Query.Tips) < largeVisitTips || p.PageID == "" {
			continue
		}
		if last == nil {
			last = make(map[owner][]string)
		}
		key := owner{p.PageID, p.Path}
		p.shareFrozenTips(last[key])
		last[key] = p.Query.Tips
	}
}

// These lifetimes distinguish a continuous selection from a return to the
// same repository and page. Only foreground navigation needs this witness.
type navigationFocus struct{ repository, page uint64 }

func (a *App) navigationFocus() navigationFocus {
	f := navigationFocus{repository: a.sessions.Selection()}
	if s := a.current(); s != nil {
		f.page = s.pages.Selection()
	}
	return f
}

// Native widget keys include both selection lifetimes. Returning to the same
// page, even between two renders, creates a new input and gesture scope.
func (a *App) pageMountScene(surface string, owner *session, p *page) string {
	return fmt.Sprintf("%s:%s:%p:%d:%p:%d:%d:%d", a.commandRun(), surface, owner, owner.commandEpoch, p, p.commandInstance, a.sessions.Selection(), owner.pages.Selection())
}

// Only the globally selected page can contribute a user-visible visit.
func (a *App) foregroundPage(s *session, p *page) bool {
	return s != nil && p != nil && a.current() == s && s.current() == p
}

type savedUndo struct {
	Group                  *undoGroup                      `json:",omitempty"`
	ID                     string                          `json:",omitempty"`
	Origin                 *cmdkernel.UndoReceiptReference `json:",omitempty"`
	Latest                 *cmdkernel.UndoReceiptReference `json:",omitempty"`
	Kind, PageID, Worktree string
	Before, After          filterState
	Bookmark               Bookmark
	WasStarred             bool
	StarIndex              int
	Closed                 *savedPage
	Index                  int
}

func savedUndoFrom(c undoCommand) savedUndo {
	return savedUndo{Group: cloneUndoGroup(c.group), ID: c.id, Origin: cmdkernel.CloneUndoReference(c.origin), Latest: cmdkernel.CloneUndoReference(c.latest), Kind: c.kind, PageID: c.pageID, Worktree: c.worktree, Before: c.before, After: c.after, Bookmark: c.bookmark, WasStarred: c.wasStarred, StarIndex: c.starIndex, Closed: c.closed, Index: c.index}
}
func saveUndo(xs []undoCommand) []savedUndo {
	var out []savedUndo
	for _, c := range xs {
		out = append(out, savedUndoFrom(c))
	}
	return out
}
func loadUndo(xs []savedUndo) []undoCommand {
	var out []undoCommand
	if len(xs) > undoCapacity {
		xs = xs[len(xs)-undoCapacity:]
	}
	for _, c := range xs {
		if c.Kind != "filter" && c.Kind != "scope" && c.Kind != "favorite" && c.Kind != "close-page" {
			continue
		}
		if c.StarIndex < 0 || c.Index < 0 {
			continue
		}
		if c.Kind == "close-page" && (c.Closed == nil || c.Closed.PageID != c.PageID) {
			continue
		}
		v := undoCommand{group: cloneUndoGroup(c.Group), id: c.ID, origin: cmdkernel.CloneUndoReference(c.Origin), latest: cmdkernel.CloneUndoReference(c.Latest), kind: c.Kind, pageID: c.PageID, worktree: c.Worktree, before: c.Before, after: c.After, bookmark: c.Bookmark, wasStarred: c.WasStarred, starIndex: c.StarIndex, closed: c.Closed, index: c.Index}
		normalizeUndoLinks(&v)
		if !validUndoSize(v) {
			continue
		}
		out = append(out, v)
	}
	return out
}
func captureTrail(s *session) savedTrail {
	out := savedTrail{Index: s.navigation.index}
	if count := len(s.navigation.visits); count > 0 {
		out.Visits = make([]savedPage, 0, count)
	}
	for _, v := range s.navigation.visits {
		var saved savedPage
		if v.saved != nil {
			saved = *v.saved
		} else {
			saved = pageSnapshot(v.page)
			saved.Query = v.query
			saved.Inputs = nil
			saved.Commit = v.commit.OID
			v.readingTarget.save(&saved)
			saved.Parent = v.parent
			saved.Selected = slices.Clone(v.selected)
			saved.Query.Skip = v.start
			if saved.Reading != nil {
				reading := *saved.Reading
				reading.HistoryCursor = v.cursor
				if reading.HistoryCursor == "" {
					reading.HistoryCursor = v.commit.OID
				}
				saved.Reading = &reading
			}
		}
		out.Visits = append(out.Visits, saved)
	}
	return out
}
func restoreTrail(s *session, v savedTrail) {
	s.navigation = navigation{}
	pages := s.pages.Snapshot()
	for _, p := range s.workPages {
		if !slices.Contains(pages, p) {
			pages = append(pages, p)
		}
	}
	if len(v.Visits) > 100 {
		drop := len(v.Visits) - 100
		v.Visits = v.Visits[drop:]
		v.Index = max(0, v.Index-drop)
	}
	for i, saved := range v.Visits {
		for _, p := range pages {
			if saved.PageID == p.id {
				copy := saved
				cursor := saved.Commit
				if saved.Reading != nil && saved.Reading.HistoryCursor != "" {
					cursor = saved.Reading.HistoryCursor
				}
				s.navigation.visits = append(s.navigation.visits, visit{page: p, needsRestore: true, query: saved.Query, start: saved.Query.Skip, commit: gitread.Commit{OID: saved.Commit}, readingTarget: saved.target(), parent: saved.Parent, selected: slices.Clone(saved.Selected), cursor: cursor, saved: &copy})
				if i <= v.Index {
					s.navigation.index = len(s.navigation.visits) - 1
				}
				break
			}
		}
	}
}
