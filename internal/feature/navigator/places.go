package navigator

import (
	"iter"
	"path/filepath"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

// Places joins the saved trail with the legacy sidebar tail, in visit
// order. The iterator may be stopped after enough places are available.
func (r Recents) Places(common, worktree string, legacy []bookmark.Bookmark) iter.Seq[Record] {
	// Read only the portion consumed by the panel. Older commit/ref visits
	// are a legacy tail. No page target outside the selected worktree needs
	// to be cloned, and a full panel never walks the tail.
	return func(yield func(Record) bool) {
		for i := range r.rows {
			v := &r.rows[i]
			if v.Common != common || v.Worktree != worktree {
				continue
			}
			switch v.Kind {
			case "page", "branch", "remote", "tag", "commit", "worktree":
				if !yield(r.At(i)) {
					return
				}
			}
		}
	legacyVisits:
		for i := range legacy {
			b := &legacy[i]
			switch b.Kind {
			case "commit", "branch", "remote", "tag":
			default:
				continue
			}
			for j := range r.rows {
				v := &r.rows[j]
				if v.Common == common && v.Worktree == worktree && v.Kind == b.Kind && v.Target == b.Target {
					continue legacyVisits
				}
			}
			for j := range legacy[:i] {
				if legacy[j].Kind == b.Kind && legacy[j].Target == b.Target {
					continue legacyVisits
				}
			}
			if !yield(Record{Common: common, Worktree: worktree, Kind: b.Kind, Target: b.Target, Label: b.Label}) {
				return
			}
		}
	}
}

// PlaceCandidate describes a recent place before the host resolves the
// actual page, verifies access and binds the destination to its command.
func PlaceCandidate[O, P comparable](visit Record, owner O, text func(string) string) Candidate[O, P] {
	v := Candidate[O, P]{Kind: visit.Kind, Target: visit.Target, Path: visit.Path, Title: visit.Label, Common: visit.Common, Worktree: visit.Worktree, SourceID: visit.SourceID, Owner: owner, Recent: true}
	if visit.Kind == "page" {
		v.RecentID = RecordID(visit)
		name := text(visit.PageKind.Traits().Name)
		v.Detail = name + " · " + Detail(visit)
		if visit.PageKind.Traits().ByPath {
			v.Title = name + " · " + filepath.Base(visit.Path)
		}
	} else {
		v.Detail = text(KindLabel(visit.Kind)) + " · " + visit.Target
	}
	if v.Title == "" {
		v.Title = visit.Target
	}
	return v
}
func RecentIcon(kind string, pageKind pagekind.Kind) string {
	if kind != "page" {
		return Icon(kind)
	}
	return pageKind.Traits().Icon
}
func (v Record) Summary(text, short func(string) string) string {
	if v.Kind != "page" {
		if v.Kind == "commit" {
			return text("提交") + " · " + short(v.Target)
		}
		return text(KindLabel(v.Kind)) + " · " + v.Target
	}
	parts := text(v.PageKind.Traits().Name)
	if v.PageKind.Traits().ByPath {
		parts = ""
	}
	rev := v.Target
	if v.PageTarget != nil {
		rev = v.PageTarget.Revision
		if c := v.PageTarget.Comparison; c != nil {
			return parts + " · " + short(c.Old) + " → " + short(c.New)
		}
	}
	if historyread.FixedRevision(rev) {
		parts += " · " + short(rev)
	}
	if dir := filepath.Dir(v.Path); v.Path != "" && dir != "." {
		parts += " · " + dir
	}
	return strings.TrimPrefix(parts, " · ")
}
