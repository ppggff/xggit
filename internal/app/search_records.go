package app

// Cross-feature coordination. Restore and replay saved repository searches through the
// registered page commands.

import (
	"context"

	"xggit/internal/feature/search"
	"xggit/internal/gitread"
)

func makeSearchRecord(s *session, p *page, q gitread.Query, code bool) search.Record {
	var refs []gitread.Ref
	if s != nil {
		refs = s.refs
	}
	return search.NewRecord(p.repo.Path, p.SourceRevision(), p.Kind(), q, code, refs)
}
func (a *App) rememberSearch(r *gitread.Repo, v search.Record) {
	if !v.Worth() {
		return
	}
	key := r.Identity()
	a.keepSearchRecords(key, v)
	a.save()
}
func prepareRecordedSearch(r *gitread.Repo, v search.Record) *page {
	plan := v.Page()
	p := newPage(r, plan.Title, plan.Kind)
	p.installTimeline(p.timeline.ReplayQuery(plan.Query))
	p.installPageState(p.WithRevision(v.Revision))
	if v.FileHistory {
		p.installPageState(p.WithPath(v.Query.Path))
	}
	p.requestSearchRecord()
	return p
}
func (a *App) replaySearch(s *session, source *page, v search.Record) {

	start := func(r *gitread.Repo) {
		p := prepareRecordedSearch(r, v)
		if !a.addPage(s, p) {
			return
		}
		if v.Code() {
			a.search(p)
		} else {
			a.history(s, p, false)
		}
	}
	where := v.Source(s.repo)
	if where.Current {
		start(s.repo)
		return
	}
	a.taskNamed(source.sourceReadSlot(), where.Location, "replay-search", func(ctx context.Context) (func(), error) {
		r, err := where.Reopen(ctx)
		if err != nil {
			return nil, err
		}
		return func() {
			if a.sessions.Contains(s) {
				start(r)
			}
		}, nil
	})
}

func (p *page) installSearchPanel(next search.Panel) { p.searchPanel = next }
