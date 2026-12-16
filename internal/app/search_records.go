package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"xggit/internal/gitread"
)

type searchRecord struct {
	ID, Worktree, Revision, Mode, Scope string
	FileHistory                         bool
	Query                               gitread.Query
	Starred                             bool
	Used                                int64
}
type searchRecordPanel struct {
	revision     uint64
	inputSession uint64
	open         bool
	filter       string
}

func cloneSearchQuery(q gitread.Query) gitread.Query {
	q.Tips = slices.Clone(q.Tips)
	q.Exact = slices.Clone(q.Exact)
	q.Filters = slices.Clone(q.Filters)
	q.Skip = 0
	q.Limit = 0
	return q
}
func searchRecordID(v searchRecord) string {
	v.ID = ""
	v.Starred = false
	v.Used = 0
	v.Scope = ""
	v.Query = cloneSearchQuery(v.Query)
	data, _ := json.Marshal(v)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:12])
}
func recordKey(r *gitread.Repo) string {
	if r.Common != "" {
		return r.Identity()
	}
	return r.Location()
}
func makeSearchRecord(s *session, p *page, q gitread.Query, code bool) searchRecord {
	v := searchRecord{Worktree: p.repo.Path, Query: cloneSearchQuery(q), Mode: "history", FileHistory: p.kind == "file"}
	if code {
		v.Mode = "code"
		v.Revision = p.sourceRev
		v.Query = gitread.Query{Kind: "版本代码", Text: p.queryText, Regexp: p.searchRegexp}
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
					name = refLabel(ref.Name) + " @ " + gitread.Short(id)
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
	v.ID = searchRecordID(v)
	return v
}
func (a *App) rememberSearch(r *gitread.Repo, v searchRecord) {
	if strings.TrimSpace(v.Query.Text) == "" {
		return
	}
	if a.prefs.Searches == nil {
		a.prefs.Searches = map[string][]searchRecord{}
	}
	v.Query = cloneSearchQuery(v.Query)
	key := recordKey(r)
	v.ID = searchRecordID(v)
	v.Used = time.Now().Unix()
	old := a.prefs.Searches[key]
	out := []searchRecord{v}
	for _, item := range old {
		if item.ID == v.ID {
			out[0].Starred = item.Starred
			continue
		}
		out = append(out, item)
	}
	recent := 0
	kept := out[:0]
	for _, item := range out {
		if !item.Starred {
			recent++
			if recent > 30 {
				continue
			}
		}
		kept = append(kept, item)
	}
	a.prefs.Searches[key] = kept
	a.save()
}
func (a *App) changeSearchRecord(r *gitread.Repo, id string, action string) {
	if a.prefs.Searches == nil {
		return
	}
	key := recordKey(r)
	items := slices.Clone(a.prefs.Searches[key])
	out := items[:0]
	for _, item := range items {
		if item.ID == id {
			if action == "delete" {
				continue
			}
			if action == "star" {
				item.Starred = !item.Starred
			}
		}
		out = append(out, item)
	}
	a.prefs.Searches[key] = out
	a.save()
}
func prepareRecordedSearch(r *gitread.Repo, v searchRecord) *page {
	kind := "revision"
	if v.Mode == "code" {
		kind = "search"
	} else if v.FileHistory {
		kind = "file"
	}
	p := newPage(r, v.Query.Kind+" · "+v.Query.SearchLabel(), kind)
	p.query = cloneSearchQuery(v.Query)
	p.queryKind = v.Query.Kind
	p.queryText = v.Query.Text
	p.searchRegexp = v.Query.Regexp
	p.queryPath, p.since, p.until, p.follow = v.Query.Path, v.Query.Since, v.Query.Until, v.Query.Follow
	p.historyFilters = slices.Clone(v.Query.Filters)
	p.sourceRev = v.Revision
	if v.FileHistory {
		p.currentPath = v.Query.Path
	}
	p.recordSearch = true
	return p
}
func (a *App) replaySearch(s *session, source *page, v searchRecord) {

	start := func(r *gitread.Repo) {
		p := prepareRecordedSearch(r, v)
		if !a.addPage(s, p) {
			return
		}
		if v.Mode == "code" {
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
	a.taskNamed(&source.sourceJob, target, "replay-search", func(ctx context.Context) (func(), error) {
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
func recordScope(v searchRecord, locale string) string {
	t := localeText([]string{locale})
	scope := v.Scope
	if len(v.Query.Exact) > 0 {
		scope = fmt.Sprintf(t("%d 条提交选集"), len(v.Query.Exact))
	}
	if v.Query.Path != "" {
		scope += " · " + v.Query.Path
	}
	if v.Query.Since != "" || v.Query.Until != "" {
		scope += " · " + v.Query.Since + "…" + v.Query.Until
	}
	if len(v.Query.Filters) > 0 {
		scope += fmt.Sprintf(t(" · %d 个路径/时间条件"), len(v.Query.Filters))
	}
	return scope
}
