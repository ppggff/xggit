package navigator

import (
	"path/filepath"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

func (c Collection[O, P]) Bookmarks(xs []bookmark.Bookmark, star bool, visits Recents, refs []gitread.Ref, match func(Record) P, title func(P) string, check func(string) error) {
	s := c.active
	o := c.owners[s]
	context := o.context
	var absent P
	for i, b := range xs {
		v := Candidate[O, P]{Kind: b.Kind, Title: b.Label, Detail: context + " · " + b.Target + " · " + b.Path, Target: b.Target, Path: b.Path, Owner: s, Star: star, Recent: !star, Rank: 400 - i}
		if star {
			v.Rank = 250 - i
		}
		if b.Kind == "commit" && !strings.HasPrefix(v.Title, c.short(b.Target)) {
			v.Title = c.short(b.Target) + " " + v.Title
		}
		if b.Kind == "file" || b.Kind == "blame" {
			target := Record{PageKind: pagekind.Kind(b.Kind), Common: o.common, Worktree: o.worktree, Target: b.Target, Path: b.Path}
			if p := match(target); p != absent {
				v.Kind, v.Page, v.Title = "page", p, title(p)
			}
			if v.Page == absent {
				for _, visit := range visits.rows {
					if visit.Kind == "page" && visit.PageKind == target.PageKind && visit.Common == o.common && visit.Worktree == o.worktree && visit.Target == b.Target && visit.Path == b.Path {
						v.Kind, v.RecentID = "page", RecordID(visit)
						v.Title = c.text(visit.PageKind.Traits().Name) + " · " + filepath.Base(visit.Path)
						v.ID = ID("recent-page", v.RecentID)
						if err := check(v.RecentID); err != nil {
							v.Disabled = c.text(err.Error())
						}
						break
					}
				}
			}
		}
		if b.Kind == "branch" || b.Kind == "remote" || b.Kind == "tag" {
			v.Title = refname.Label(b.Target)
			exists := false
			for _, r := range refs {
				if r.Name == b.Target {
					v.Kind = r.Kind
					exists = true
					break
				}
			}
			if !exists {
				v.Disabled = c.text("引用已不存在；可在侧栏管理收藏")
			}
		}
		if v.Title == "" {
			v.Title = v.Target
		}
		c.add(v)
	}
}

func (c Collection[O, P]) RecentPages(visits Recents, status func(Record) (P, string)) {
	s := c.active
	o := c.owners[s]
	context := o.context
	var absent P
	for i, visit := range visits.rows {
		if visit.Common != o.common || (visit.Kind != "worktree" && visit.Worktree != o.worktree) {
			continue
		}
		v := Candidate[O, P]{Kind: visit.Kind, Target: visit.Target, Path: visit.Path, Title: visit.Label, Detail: context + " · " + visit.Target + " · " + visit.Path, Owner: s, Recent: true, Rank: 500 - i}
		if visit.Kind == "page" {
			v.RecentID = RecordID(visit)
			v.ID = ID("recent-page", v.RecentID)
			v.Detail = context + " · " + c.text(visit.PageKind.Traits().Name) + " · " + Detail(visit)
			if visit.PageKind.Traits().ByPath {
				v.Title = c.text(visit.PageKind.Traits().Name) + " · " + filepath.Base(visit.Path)
			}
			p, reason := status(visits.At(i))
			v.Disabled = c.text(reason)
			if p != absent {
				v.Page = p
				v.RecentID, v.ID = "", ""
			}
		}
		c.add(v)
	}
}
