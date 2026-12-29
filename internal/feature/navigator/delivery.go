package navigator

import (
	"xggit/internal/bookmark"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

// Delivery describes the foreground reading after a guarded publication.
// The host applies each consequence in order. A back/forward receipt updates
// its existing stop and can never append a new one.
type Delivery struct {
	Kind                                        pagekind.Kind
	Command, Commit                             string
	SingleSelection, Pair, FixedFile, TagLoaded bool
	History, ScopedRead, PassiveSource          bool
}

type Consequence uint8

const (
	PushDestination Consequence = iota + 1
	ReconcileReading
	ReconcileWindow
	RememberSelection
	RememberCommit
	RememberRepository
	RememberWorktree
	RememberReading
	RememberPage
	RememberComparison
	BookmarkFile
	BookmarkCommit
)

func InstalledRepository(f cmdkernel.Effect) string {
	if f.Kind == "repository.installed" || f.Kind == "repository.reconfigured" {
		if facts := feature.LifecycleFact.In(f.After); facts != nil {
			return facts.Location
		}
	}
	return ""
}

func (d Delivery) Project(f cmdkernel.Effect, rebuild func(string) bool, content func() bool, emit func(Consequence)) {
	confirmed := len(f.After.ObjectIDs) == 1 && d.Commit == f.After.ObjectIDs[0]
	switch f.Kind {
	case "history.selection.applied":
		emit(PushDestination)
		if confirmed && d.SingleSelection {
			emit(RememberSelection)
			if d.Kind == pagekind.Revision {
				emit(RememberPage)
			}
		}
	case "history.detail.ready":
		emit(ReconcileReading)
		if d.Pair {
			emit(RememberComparison)
		}
	case "page.created", "page.rebuilt", "page.activated", "tag.page.created", "tag.page.activated", "tag.page.reused":
		emit(PushDestination)
		if f.Kind == "page.rebuilt" && d.FixedFile && confirmed && d.Kind == pagekind.File {
			emit(RememberCommit)
		}
		if f.Kind == "page.rebuilt" || f.Kind == "page.activated" || d.TagLoaded {
			emit(RememberReading)
		}
		if f.Kind == "page.created" && (content() || d.Kind == pagekind.Revision && d.ScopedRead) {
			emit(RememberPage)
		}
	case "repository.activated", "repository.installed", "repository.reconfigured":
		emit(PushDestination)
		if f.Kind == "repository.activated" {
			emit(RememberRepository)
		}
	case "repository.worktree.applied":
		emit(PushDestination)
		emit(RememberWorktree)
	case "navigation.applied":
		emit(ReconcileReading)
	case "tag.loaded":
		emit(ReconcileReading)
		emit(RememberPage)
	case "page.body.ready":
		if RebuildOnly(d.Command, rebuild) || d.PassiveSource {
			emit(ReconcileWindow)
			return
		}
		emit(PushDestination)
		body := feature.BodyFact.In(f.After)
		if body == nil {
			return
		}
		if body.Kind == "history" && d.Kind.Traits().ScopedHistory || body.Kind == "blame" || body.Kind == "search" {
			emit(RememberPage)
			if d.Kind.Traits().ByPath {
				emit(BookmarkFile)
			}
		}
		if body.Kind == "history" && historyread.FixedRevision(d.Commit) {
			emit(BookmarkCommit)
		}
		if body.Kind == "detail" && (d.Command == "comparison.configure" || d.Command == "comparison.swap") {
			emit(RememberComparison)
		}
	default:
		if f.Kind != "page.restored" || !d.History {
			emit(ReconcileReading)
		}
	}
}

func CommitVisit[O, P comparable](owner O, repo *gitread.Repo, co gitread.Commit, refKind, reference string) (Candidate[O, P], bookmark.Bookmark) {
	title := co.Subject()
	v := Candidate[O, P]{Kind: "commit", Target: co.OID, Title: title, Owner: owner, Common: repo.Identity(), Worktree: repo.Path}
	if refKind != "" {
		v.Kind, v.Target, v.Title = refKind, reference, refname.Label(reference)
	}
	return v, bookmark.Bookmark{Kind: "commit", Target: co.OID, Label: title}
}

func FileBookmark(kind pagekind.Kind, revision, path, applied string, tips int, tip func(int) string) bookmark.Bookmark {
	if kind == pagekind.File {
		if tips > 0 {
			revision = tip(0)
		}
		path = applied
	}
	return bookmark.Bookmark{Kind: string(kind), Target: revision, Path: path, Label: string(kind) + " · " + path}
}

func ExplicitComparison(operation string, pair gitread.Comparison) bool {
	return operation == "compare-commits" && fixedPair(pair)
}
func fixedPair(pair gitread.Comparison) bool {
	return historyread.FixedRevision(pair.Old) && historyread.FixedRevision(pair.New)
}
func ComparisonPage[P any](kind pagekind.Kind, pair gitread.Comparison, current P, prepare func(P) P) (P, bool) {
	if kind == pagekind.Compare {
		return current, true
	}
	if !fixedPair(pair) {
		var empty P
		return empty, false
	}
	return prepare(current), true
}
