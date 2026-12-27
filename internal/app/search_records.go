package app

// Cross-feature coordination. Restore and replay saved repository searches through the
// registered page commands.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

func recordKey(r *gitread.Repo) string {
	if r.Common != "" {
		return r.Identity()
	}
	return r.Location()
}
func makeSearchRecord(s *session, p *page, q gitread.Query, code bool) search.Record {
	v := search.Record{Worktree: p.repo.Path, Query: q.Whole(), Mode: search.ModeHistory, FileHistory: p.kind == pagekind.File}
	if code {
		v.Mode = search.ModeCode
		v.Revision = p.sourceRev
		v.Query = gitread.Query{Kind: "版本代码", Text: q.Text, Regexp: q.Regexp}
		v.Scope = gitread.Short(v.Revision)
	} else {
		if v.FileHistory {
			v.Revision = p.sourceRev
		}
		var names []string
		for _, id := range q.Tips {
			name := gitread.Short(id)
			for _, ref := range s.refs {
				if ref.OID == id {
					name = refname.Label(ref.Name) + " @ " + gitread.Short(id)
					break
				}
			}
			names = append(names, name)
			if len(names) == 2 {
				break
			}
		}
		v.Scope = strings.Join(names, ", ")
		if len(q.Tips) > 2 {
			v.Scope += fmt.Sprintf(" +%d", len(q.Tips)-2)
		}

	}
	return v.Identified()
}
func (a *App) rememberSearch(r *gitread.Repo, v search.Record) {
	if !v.Worth() {
		return
	}
	key := recordKey(r)
	a.keepSearchRecords(key, search.Remember(a.prefs.Searches[key], v, time.Now()))
	a.save()
}
func prepareRecordedSearch(r *gitread.Repo, v search.Record) *page {
	kind := pagekind.Revision
	if v.Code() {
		kind = pagekind.Search
	} else if v.FileHistory {
		kind = pagekind.File
	}
	p := newPage(r, v.Query.Kind+" · "+v.Query.SearchLabel(), kind)
	p.installTimeline(p.timeline.WithQuery(v.Query.Whole()))
	p.installTimeline(p.timeline.WithDraft(p.timeline.Draft().Show(p.timeline.Query())).WithFollow(p.timeline.Criteria().Follow))
	p.installPageState(p.withRevision(v.Revision))
	if v.FileHistory {
		p.installPageState(p.withPath(v.Query.Path))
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
	if v.Worktree == s.repo.Path {
		start(s.repo)
		return
	}
	common := s.repo.Identity()
	target := s.repo.At(v.Worktree)
	a.taskNamed(source.sourceReadSlot(), target, "replay-search", func(ctx context.Context) (func(), error) {
		r, err := gitread.Open(ctx, target)
		if err != nil {
			return nil, err
		}
		if r.Identity() != common {
			return nil, errors.New("原工作区已不属于当前仓库")
		}
		return func() {
			if a.sessions.Contains(s) {
				start(r)
			}
		}, nil
	})
}

func (p *page) installSearchPanel(next search.Panel) { p.searchPanel = next }
