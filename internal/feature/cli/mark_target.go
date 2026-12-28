package cli

import (
	"xggit/internal/collaboration"
)

// MarkReading borrows the foreground page for one synchronous lookup.
// Reading a region does not require access to the document contents.
type MarkReading struct {
	Regions                  []ViewTarget
	ContentRead, Hidden      bool
	Pose                     int
	Revision, Path, Old, New string
	Document, Text           func() string
	Current                  func(string, SourceBinding) bool
	Target                   func(string) ViewTarget
	SameLine                 func(collaboration.Anchor) bool
}

func (b *ReferenceBook) MarkTarget(repo, ref string, p MarkReading) (ViewTarget, bool) {
	for _, region := range p.Regions {
		if region.Ref == ref {
			return region, true
		}
	}
	if !p.ContentRead || p.Hidden {
		return ViewTarget{}, false
	}
	s, err := b.Reference(ref)
	if err != nil || s.Repository != repo || !p.Current(repo, s.Binding) {
		return ViewTarget{}, false
	}
	if s.SelectionDocument != "" {
		if s.SelectionDocument == p.Document() && s.SelectionPose == p.Pose {
			t := s.SelectionTarget
			t.Ref = ref
			return t, true
		}
		return ViewTarget{}, false
	}
	anchor := s.Reference.Anchor
	if anchor.Kind != "line" || !FixedSource(anchor) {
		return ViewTarget{}, false
	}
	t := p.Target(anchor.Side)
	t.Ref, t.Start, t.End = ref, anchor.Line, anchor.EndLine
	if t.Kind == "source" && p.Revision == anchor.OID && p.Path == anchor.Path &&
		LineHash(p.Text(), anchor.Line, anchor.EndLine) == anchor.Context {
		t.Side = "source"
		return t, true
	}
	if t.Kind == "diff" && anchor.Old == p.Old && anchor.New == p.New {
		if p.SameLine(anchor) {
			return t, true
		}
	}
	return ViewTarget{}, false
}
