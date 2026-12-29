package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

func NewRecord(worktree, revision string, kind pagekind.Kind, q gitread.Query, code bool, refs []gitread.Ref) Record {
	v := Record{Worktree: worktree, Query: q.Whole(), Mode: ModeHistory, FileHistory: kind == pagekind.File}
	if code {
		v.Mode = ModeCode
		v.Revision = revision
		v.Query = gitread.Query{Kind: "版本代码", Text: q.Text, Regexp: q.Regexp}
		v.Scope = gitread.Short(v.Revision)
	} else {
		if v.FileHistory {
			v.Revision = revision
		}
		var names []string
		for _, id := range q.Tips {
			name := gitread.Short(id)
			for _, ref := range refs {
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

type ReplayPage struct {
	Kind  pagekind.Kind
	Title string
	Query gitread.Query
}

func (v Record) Page() ReplayPage {
	kind := pagekind.Revision
	if v.Code() {
		kind = pagekind.Search
	} else if v.FileHistory {
		kind = pagekind.File
	}

	return ReplayPage{Kind: kind, Title: v.Query.Kind + " · " + v.Query.SearchLabel(), Query: v.Query.Whole()}
}

// ReplaySource names exactly the worktree that supplied the record. A
// reopened path must still belong to the repository owning that record.
type ReplaySource struct {
	Current          bool
	Location, Common string
}

func (v Record) Source(r *gitread.Repo) ReplaySource {
	if v.Worktree == r.Path {
		return ReplaySource{Current: true}
	}
	return ReplaySource{Common: r.Identity(), Location: r.At(v.Worktree)}
}
func (v ReplaySource) Reopen(ctx context.Context) (*gitread.Repo, error) {
	r, err := gitread.Open(ctx, v.Location)
	if err != nil {
		return nil, err
	}
	if r.Identity() != v.Common {
		return nil, errors.New("原工作区已不属于当前仓库")
	}
	return r, nil
}
