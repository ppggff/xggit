package body

import (
	"maps"
	"slices"
	"strconv"
	"xggit/internal/markdownview"
	"xggit/internal/pagekind"
	"xggit/internal/readingcontrol"
	"xggit/internal/readtarget"
	"xggit/internal/stdreader"
)

// CheckpointTarget describes the pending or installed file without retaining
// a page, a view or its reader. Live HEAD replacement and unpublished
// snapshots have different revision rules.
type CheckpointTarget struct {
	Target                   readtarget.ReadingTarget
	Kind                     pagekind.Kind
	Path, Revision, Artifact string
	Mode                     int
}

func (v CheckpointTarget) sameFile(now CheckpointTarget) bool {
	return v.Path == now.Path && v.Mode == now.Mode && v.Target.Side == now.Target.Side && v.Target.Scope == now.Target.Scope
}
func (v CheckpointTarget) MayCapture(now CheckpointTarget) bool {
	return v.sameFile(now) && v.Target.Comparison == now.Target.Comparison && (now.Revision == "" || v.Revision == "" || v.Revision == now.Revision)
}
func (v CheckpointTarget) MayRestore(now CheckpointTarget) bool {
	if !v.sameFile(now) {
		return false
	}
	if !v.Target.SameHeadScopedTarget(now.Target) && (v.Target.Comparison != now.Target.Comparison || (v.Revision != "" && v.Revision != now.Revision)) {
		return false
	}
	return v.Kind != pagekind.Artifact || now.Kind == pagekind.Artifact && v.Artifact == now.Artifact
}

// SavedReading covers just the document and preview fields of the flat
// reading. A pending snapshot cannot override a newly installed viewport.
type SavedReading struct {
	Documents
	Preview
}

func (v SavedReading) WithPending(saved SavedReading) SavedReading {
	v.SourceDigest, v.DiffDigest = saved.SourceDigest, saved.DiffDigest
	v.Code = nil
	if saved.Code != nil {
		r := readingcontrol.CloneReading(*saved.Code)
		v.Code = &r
	}
	if saved.Diff != nil {
		diff := *saved.Diff
		for i := range diff.Sides {
			diff.Sides[i] = readingcontrol.CloneReading(saved.Diff.Sides[i])
		}
		diff.Revealed = slices.Clone(saved.Diff.Revealed)
		v.Diff = &diff
	}
	v.DiagramModes = maps.Clone(saved.DiagramModes)
	v.MarkdownX, v.MarkdownY, v.TOCOpen, v.TOCFilter = saved.MarkdownX, saved.MarkdownY, saved.TOCOpen, saved.TOCFilter
	return v
}
func (v SavedReading) WithOutline(preview Preview, instance, version uint64, id string, reading markdownview.Reading, mounted bool) SavedReading {
	v.DiagramModes = preview.DiagramModes
	v.MarkdownX, v.MarkdownY = preview.MarkdownX, preview.MarkdownY
	if mounted && id == strconv.FormatUint(instance, 10) && reading.Version == version {
		v.MarkdownX, v.MarkdownY = reading.X, reading.Y
	}
	v.TOCOpen, v.TOCFilter = preview.TOCOpen, preview.TOCFilter
	return v
}

// Context only changes unchanged-line expansion. A changed setting must
// leave selection, cursor and explicitly revealed ranges alone.
func (s State) RestoredContext(old Saved, diff *stdreader.DiffReadingState) *stdreader.DiffReadingState {
	if diff == nil || s.Context() == "" || old.DiffContext == s.Context() && old.FullContext == s.Full() {
		return diff
	}
	next := *diff
	next.ExpandUnchanged = s.Full() || s.Context() == "full"
	return &next
}
func (v SavedReading) WithoutFile() SavedReading {
	v.Documents = Documents{}
	v.ImageX, v.ImageY, v.MarkdownX, v.MarkdownY = 0, 0, 0, 0
	v.TOCOpen, v.TOCFilter = false, ""
	return v
}
func (s State) RestoredReading(v SavedReading, saved, now CheckpointTarget, sourceDigest, diffDigest string, live bool) State {
	sameRevision := saved.Revision == "" || saved.Revision == now.Revision
	sourceMatches := sameRevision && (!readtarget.Mutable(now.Revision) || sourceDigest != "" && sourceDigest == v.SourceDigest)
	if s.Model() != nil {
		document := SavedDocument{StaleSource: !sourceMatches, StaleDiff: readtarget.MutableComparison(now.Target.Comparison, now.Target.Scope) && (diffDigest == "" || diffDigest != v.DiffDigest), LiveViewport: live}
		if s.Model().HasSource() {
			document.Code = v.Code
		}
		if s.Model().HasPatch() {
			document.Diff = v.Diff
		}
		s = s.WithSavedDocument(document)
	}
	if s.Outline() != nil {
		x, y := v.MarkdownX, v.MarkdownY
		if !sourceMatches && !live {
			x, y = 0, 0
		}
		s = s.RestoredPanel(v.TOCOpen, v.TOCFilter, x, y, v.DiagramModes)
	}
	return s
}
func (s State) RestorablePreview(mode int, path string, markdown bool) bool {
	switch mode {
	case 0:
		return s.Model().HasPatch()
	case 1:
		return s.Model().HasSource()
	case 2:
		return s.CanPreview(path, markdown)
	}
	return false
}
