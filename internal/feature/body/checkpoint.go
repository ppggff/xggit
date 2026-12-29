package body

import (
	"maps"
	"xggit/internal/stdreader"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

// Preserve editable reader controls while dropping coordinates that referred to
// a different text, including the saved search range and the goto return point.
func withoutTextPosition(r stdreader.ReadingState, liveViewport bool) stdreader.ReadingState {
	r.Selections, r.FindScope, r.Folds, r.GoToOrigin = nil, nil, nil, nil
	if !liveViewport {
		r.X, r.Y, r.AnchorLine, r.AnchorOffset = 0, 0, 0, 0
	}
	r.InSelection = false
	return r
}

// SavedDocument is considered only after the app has matched the file
// identity. The source and diff have independent content digests.
type SavedDocument struct {
	Code                                 *stdreader.ReadingState
	Diff                                 *stdreader.DiffReadingState
	StaleSource, StaleDiff, LiveViewport bool
}

func (s State) WithSavedDocument(v SavedDocument) State {
	if s.Model() == nil {
		return s
	}
	reading := s.Reading()
	if v.Code != nil {
		reading.Code = *v.Code
		if v.StaleSource {
			reading.Code = withoutTextPosition(reading.Code, v.LiveViewport)
		}
	}
	if v.Diff != nil {
		reading.Diff = *v.Diff
		if v.StaleDiff {
			reading.Diff = stdreader.DiffReadingState{OldActive: v.Diff.OldActive, ExpandUnchanged: v.Diff.ExpandUnchanged}
			if v.LiveViewport {
				reading.Diff.Y = v.Diff.Y
			}
			for i, side := range v.Diff.Sides {
				reading.Diff.Sides[i] = withoutTextPosition(side, v.LiveViewport)
			}
		}
	}
	return s.WithReading(reading)
}

func EncodeBodyPage(v Saved, out *workspacesnapshot.AppSavedPage) {
	out.ArtifactKind = v.ArtifactKind
	out.DiffContext = v.DiffContext
	out.FullContext = v.FullContext
}

func DecodeBodyPage(v *workspacesnapshot.AppSavedPage) (out Saved) {
	out.ArtifactKind = v.ArtifactKind
	out.DiffContext = v.DiffContext
	out.FullContext = v.FullContext
	return out
}

// Documents preserves the positions with their identifying content digests.
// Trust is checked only when installing a newly read document.
type Documents struct {
	SourceDigest, DiffDigest string
	PendingReveal            string
	Code                     *stdreader.ReadingState
	Diff                     *stdreader.DiffReadingState
}

func EncodeBodyReading(v Preview, out *workspacesnapshot.AppPageReading) {
	out.ImageX = v.ImageX
	out.ImageY = v.ImageY
	out.Zoom = v.Zoom
	out.ImageFit = v.ImageFit
	out.DiagramModes = maps.Clone(v.DiagramModes)
	out.MarkdownX = v.MarkdownX
	out.MarkdownY = v.MarkdownY
	out.TOCOpen = v.TOCOpen
	out.TOCFilter = v.TOCFilter
}

func DecodeBodyReading(v *workspacesnapshot.AppPageReading) (out Preview) {
	out.ImageX = v.ImageX
	out.ImageY = v.ImageY
	out.Zoom = v.Zoom
	out.ImageFit = v.ImageFit
	out.DiagramModes = maps.Clone(v.DiagramModes)
	out.MarkdownX = v.MarkdownX
	out.MarkdownY = v.MarkdownY
	out.TOCOpen = v.TOCOpen
	out.TOCFilter = v.TOCFilter
	return out
}

func EncodeVerifiedDocuments(v Documents, out *workspacesnapshot.AppPageReading) {
	out.SourceDigest, out.DiffDigest = v.SourceDigest, v.DiffDigest
	out.PendingReveal = v.PendingReveal
	out.Code = workspacecodec.Pointer(v.Code, workspacecodec.EncodeReadingState)
	out.Diff = workspacecodec.Pointer(v.Diff, workspacecodec.EncodeDiffReadingState)
}

func DecodeVerifiedDocuments(v *workspacesnapshot.AppPageReading) (out Documents) {
	out.SourceDigest, out.DiffDigest = v.SourceDigest, v.DiffDigest
	out.PendingReveal = v.PendingReveal
	out.Code = workspacecodec.Pointer(v.Code, workspacecodec.DecodeReadingState)
	out.Diff = workspacecodec.Pointer(v.Diff, workspacecodec.DecodeDiffReadingState)
	return out
}
