package history

import (
	"context"
	"errors"
	"maps"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/historyrow"
)

// One immutable result for a complete Git traversal, including zero hits.
// IDs stay in Git order. Only the target of a movement needs a display row.
type Matches struct {
	ids            []string
	members        map[string]struct{}
	excludeMembers bool
	previews       map[string]gitread.Commit
}

func (r *Matches) Position(current string) (index, count int) {
	if current != "" {
		index = slices.Index(r.ids, current) + 1
	}
	return index, len(r.ids)
}

// A single text predicate can preview a range while Git is running. Whole
// date fields and compound expressions need the actual membership first.
func DeferHighlights(terms []gitread.HistoryTerm) bool {
	return len(terms) > 1 || len(terms) == 1 && terms[0].Kind == "日期范围"
}

// MatchTerms emits a subsequence of scope in traversal order. Keep the
// smaller side of that partition, so even a near-universal match needs
// very few entries. OIDs remain valid across folds and window extensions.
func Membership(ctx context.Context, scope, hits []string) (map[string]struct{}, bool, error) {
	if len(hits) == len(scope) && len(scope) != 0 {
		return nil, false, ctx.Err()
	}
	exclude := len(hits) > len(scope)-len(hits)
	ids := hits
	if exclude {
		ids = scope
	}
	set := make(map[string]struct{}, min(len(hits), len(scope)-len(hits)))
	next := 0
	for i, id := range ids {
		if i%4096 == 0 && ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		if exclude && next < len(hits) && hits[next] == id {
			next++
			continue
		}
		set[id] = struct{}{}
	}
	return set, exclude, ctx.Err()
}

// A user cancellation belongs to the page and locate terms, independently
// of the index used for a particular read. Results still require that index.

const MaxPreviews = 8

func (r *Matches) Len() int        { return len(r.ids) }
func (r *Matches) ID(i int) string { return r.ids[i] }
func (r *Matches) IDs() []string   { return slices.Clone(r.ids) }
func (r *Matches) SharesIDs(other *Matches) bool {
	return len(r.ids) == len(other.ids) && (len(r.ids) == 0 || &r.ids[0] == &other.ids[0])
}
func (r *Matches) HasPreview(id string) bool { _, ok := r.previews[id]; return ok }
func (r *Matches) WithPreview(co gitread.Commit) *Matches {
	next := *r
	next.previews = map[string]gitread.Commit{}
	if len(r.previews) < MaxPreviews {
		maps.Copy(next.previews, r.previews)
	}
	next.previews[co.OID] = detached(co)
	return &next
}
func (r *Matches) Highlight(d historyrow.Document) historyrow.Document {
	return d.WithLocate(r.members, r.excludeMembers, r.previews)
}

// Scan resolves the whole scope before publishing any hit. Preview failures
// are optional; an explicit jump reads the target and reports its own error.
type Scan struct {
	index      *gitread.HistoryIndex
	query      gitread.Query
	terms      []gitread.HistoryTerm
	candidates map[string]struct{}
	progress   *gitread.HistoryProgress
}

func (s State) Scan(index *gitread.HistoryIndex, terms []gitread.HistoryTerm, candidates map[string]struct{}) Scan {
	return Scan{index, s.query, slices.Clone(terms), maps.Clone(candidates), gitread.NewHistoryProgress(len(terms))}
}
func (w Scan) Progress() *gitread.HistoryProgress { return w.progress }
func (w Scan) Read(ctx context.Context, repo *gitread.Repo) (*Matches, error) {
	idx, q, terms, candidates, progress := w.index, w.query, w.terms, w.candidates, w.progress
	full, err := idx.Resolve(ctx, repo, q)
	var ids []string
	var members map[string]struct{}
	var excludeMembers bool
	if err == nil {
		scope := full.IDs()
		ids, err = repo.MatchTerms(progress.WithContext(ctx), q, scope, terms)
		if err == nil {
			members, excludeMembers, err = Membership(ctx, scope, ids)
		}
	}
	var previews map[string]gitread.Commit
	if err == nil && len(candidates) > 0 {
		var wanted []string
		for i, id := range ids {
			if i%4096 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if _, ok := candidates[id]; ok {
				wanted = append(wanted, id)
			}
			if len(wanted) == len(candidates) || len(wanted) == MaxPreviews {
				break
			}
		}
		if len(wanted) > 0 {
			// Optional viewport previews must not discard completed search results.
			// The explicit target read below reports failures to the user.
			if rows, e := repo.CommitObjects(ctx, wanted); e == nil {
				previews = make(map[string]gitread.Commit, len(rows))
				for _, co := range rows {
					previews[co.OID] = co
				}
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return &Matches{ids: ids, members: members, excludeMembers: excludeMembers, previews: previews}, nil
}

// A jump extends the installed range. It does not re-read the active
// selection or change what the detail view is reading.
type Jump struct {
	row     string
	query   gitread.Query
	folds   map[string]bool
	commits []gitread.Commit
	start   int
}

func (s State) Jump(id string) Jump { return Jump{id, s.query, s.Folds(), s.commits, s.historyStart} }
func (j Jump) Extend(ctx context.Context, repo *gitread.Repo, idx *gitread.HistoryIndex) (historyread.WindowResult, *gitread.HistoryIndex, error) {
	full, err := idx.Resolve(ctx, repo, j.query)
	if err != nil {
		return historyread.WindowResult{}, nil, err
	}
	pos := full.Position(j.row)
	if pos < 0 {
		return historyread.WindowResult{}, nil, errors.New("定位目标已离开历史范围")
	}
	end := max(j.start+len(j.commits), pos+1)
	result, err := historyread.ReadFindWindow(ctx, full, min(j.start, pos), end, j.row, j.folds, j.commits)
	return result, full, err
}
func (j Jump) Applied(s State, v historyread.WindowResult) State {
	s = s.Published(v).WithStart(v.Start)
	s.folds = maps.Clone(j.folds)
	return s
}

// Matched retains an ordered, fully evaluated hit list.
func Matched(ids []string) *Matches { return &Matches{ids: slices.Clone(ids)} }
