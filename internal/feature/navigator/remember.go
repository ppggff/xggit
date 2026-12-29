package navigator

import (
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

type VisitedPage struct {
	Identity           PageIdentity
	Kind               pagekind.Kind
	Worktree, Location string
}

func (v Candidate[O, P]) Recordable(activeNavigation bool) bool {
	return v.Kind != "command" && !activeNavigation
}
func (v Candidate[O, P]) Visit(page func(P) VisitedPage, owner func(O) string, source func(string) (string, bool)) (Record, bool) {
	if !v.Recordable(false) {
		return Record{}, false
	}
	b := Record{Common: v.Common, Worktree: v.Worktree, Kind: v.Kind, Target: v.Target, Path: v.Path, Label: v.Title}
	var noPage P
	var noOwner O
	location := v.Common
	if v.Page != noPage {
		reading := page(v.Page)
		id := reading.Identity
		if id.Key == "" {
			return Record{}, false
		}
		b.PageKind = reading.Kind
		b.Target, b.Path, b.TargetVersion = id.Key, id.Path, id.Version
		b.PageTarget = CaptureTarget(id.Target)
		b.Worktree, location = reading.Worktree, reading.Location
	} else if v.Owner != noOwner {
		location = owner(v.Owner)
	}
	b.Label = BoundedLabel(b.Label)
	if id, ok := source(location); ok {
		b.SourceID = id
	}
	return b, true
}

type LoadedReading struct {
	Kind                               pagekind.Kind
	PrimaryBusy, DetailBusy, Completed bool
	PrimaryError, DetailError          string
	TagLoaded, BlameShown              bool
	Rows                               int
	Commit, Subject, Title             string
	Repository                         *gitread.Repo
}

// LoadedCandidate records a main history selection as a commit; a typed
// page keeps its own locator. Incomplete readers never replace a recent.
func LoadedCandidate[O, P comparable](v LoadedReading, owner O, page P) (Candidate[O, P], bool) {
	var none Candidate[O, P]
	if v.PrimaryBusy || v.DetailBusy || v.PrimaryError != "" || v.DetailError != "" {
		return none, false
	}
	if v.Kind == pagekind.Tag && !v.TagLoaded {
		return none, false
	}
	if v.Kind.Traits().ScopedHistory && v.Rows == 0 && !v.Completed {
		return none, false
	}
	if v.Kind == pagekind.Blame && !v.BlameShown {
		return none, false
	}
	return ReadingCandidate(v, owner, page)
}

// ReadingCandidate is also used after an explicit page activation, where
// command publication itself confirms the reading.
func ReadingCandidate[O, P comparable](v LoadedReading, owner O, page P) (Candidate[O, P], bool) {
	var none Candidate[O, P]
	if v.Kind == pagekind.History {
		if !historyread.FixedRevision(v.Commit) {
			return none, false
		}
		return Candidate[O, P]{Kind: "commit", Target: v.Commit, Title: v.Subject, Owner: owner, Common: v.Repository.Identity(), Worktree: v.Repository.Path}, true
	}
	return Candidate[O, P]{Kind: "page", Owner: owner, Page: page, Common: v.Repository.Identity(), Worktree: v.Repository.Path, Title: v.Title}, true
}

func (p Pending[O, P]) Consume(owner O, kind, target, worktree string) (Pending[O, P], Candidate[O, P], bool) {
	v, ok := p.Arrived(owner, kind, target, worktree)
	if !ok {
		return p, v, false
	}
	return Pending[O, P]{}, v, true
}
