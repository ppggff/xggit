package undo

import (
	"xggit/internal/bookmark"
	"xggit/internal/feature"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

type Stored[F, P any] struct {
	Group                  *Group     `json:",omitempty"`
	ID                     string     `json:",omitempty"`
	Origin                 *Reference `json:",omitempty"`
	Latest                 *Reference `json:",omitempty"`
	Kind, PageID, Worktree string
	Before, After          F
	Bookmark               bookmark.Bookmark
	WasStarred             bool
	StarIndex              int
	Closed                 *P
	Index                  int
}

// Codec couples a detached payload to the original filter and closed
// page converters. Its zero value is stateless: it has no live store, page,
// registry or operation handle.
type Codec[F, P any] interface {
	EncodePage(*P) *workspacesnapshot.AppSavedPage
	DecodePage(*workspacesnapshot.AppSavedPage) *P
	DetachedPage(P) P
	EncodeFilter(F) workspacesnapshot.AppFilterState
	DecodeFilter(workspacesnapshot.AppFilterState) F
}
type FilterValue[F any] interface{ Clone() F }

// Candidate is a detached transfer value, never the stack itself. Neither
// caller-owned records nor returned values may mutate State. Only Stored is
// the external representation. A runtime candidate has no JSON fields.
type Candidate[F FilterValue[F], P any, C Codec[F, P]] struct {
	Stored[F, P] `json:"-"`
}

func (c Candidate[F, P, C]) Metadata() Metadata {
	return Metadata{ID: c.ID, Kind: c.Kind, Origin: c.Origin, Latest: c.Latest, Group: c.Group}
}
func (c Candidate[F, P, C]) WithMetadata(m Metadata) Candidate[F, P, C] {
	c.ID, c.Origin, c.Latest, c.Group = m.ID, CloneReference(m.Origin), CloneReference(m.Latest), CloneGroup(m.Group)
	return c
}

// The receipt key uses the V2 payload only. ID, group and observational
// receipt links are deliberately absent from it.
func (c Candidate[F, P, C]) InversePayload() any {
	var codec C
	return struct {
		Kind, PageID, Worktree string
		Before, After          workspacesnapshot.AppFilterState
		Bookmark               workspacesnapshot.AppBookmark
		WasStarred             bool
		StarIndex              int
		Closed                 *workspacesnapshot.AppSavedPage
		Index                  int
	}{c.Kind, c.PageID, c.Worktree, codec.EncodeFilter(c.Before), codec.EncodeFilter(c.After), workspacecodec.EncodeBookmark(c.Bookmark), c.WasStarred, c.StarIndex, codec.EncodePage(c.Closed), c.Index}
}

func (c Candidate[F, P, C]) Record() Stored[F, P] { return c.WithMetadata(c.Metadata()).Stored }
func (c Candidate[F, P, C]) SavedEntry() any      { return c.Record() }
func (c Candidate[F, P, C]) Detached() Candidate[F, P, C] {
	c = c.WithMetadata(c.Metadata())
	c.Before, c.After = c.Before.Clone(), c.After.Clone()
	if c.Closed != nil {
		var codec C
		page := codec.DetachedPage(*c.Closed)
		c.Closed = &page
	}
	return c
}
func (c Candidate[F, P, C]) Valid(rule feature.Inverse, execute bool) bool {
	if c.StarIndex < 0 || c.Index < 0 {
		return false
	}
	if checked, ok := rule.(interface {
		ValidEntry(Candidate[F, P, C], bool) bool
	}); ok {
		return checked.ValidEntry(c, execute)
	}
	return true
}
func SaveEntries[F FilterValue[F], P any, C Codec[F, P]](xs []Candidate[F, P, C]) []Stored[F, P] {
	if len(xs) == 0 {
		return nil
	}
	out := make([]Stored[F, P], len(xs))
	for i, c := range xs {
		out[i] = c.Record()
	}
	return out
}
func LoadEntries[C Codec[F, P], F FilterValue[F], P any, T feature.Inverse](xs []Stored[F, P], lookup func(string) (T, bool)) []Candidate[F, P, C] {
	return Decode(xs, func(row Stored[F, P]) (Candidate[F, P, C], string) {
		v := Candidate[F, P, C]{Stored: row}
		v = v.WithMetadata(v.Metadata())
		action, ok := lookup(v.Kind)
		if !ok || !v.Valid(action, false) {
			return Candidate[F, P, C]{}, ""
		}
		return v, action.Origin()
	})
}
func FromStacks[T Record[T]](past, future []T) State[T] {
	return Restore(Saved[T]{Undo: past, Redo: future})
}

// PendingMove prepares the recovery image of an already validated inverse.
// The reserved ID is reused by publication. A receipt for that publication
// cannot be part of the image because it has not occurred yet.
func (c Candidate[F, P, C]) PendingMove(past, future []Stored[F, P], redo bool, reservation string, allocate func() string) ([]Stored[F, P], []Stored[F, P], string) {
	c.ID, reservation = OutputID(c.ID, reservation, allocate)
	c.Latest = nil
	if redo {
		future = future[:len(future)-1]
		past = append(past, c.Record())
	} else {
		past = past[:len(past)-1]
		future = append(future, c.Record())
	}
	return past, future, reservation
}
