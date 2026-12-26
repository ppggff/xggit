// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"maps"
	"slices"
	"strconv"
	"xggit/internal/feature/body"
	"xggit/internal/feature/palette"
	"xggit/internal/filebodyview"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureBodyReading(p *page, v *pageReading) {
	preview := p.fileBody.Preview()
	v.Zoom, v.ImageFit = preview.Zoom, preview.ImageFit
	v.ImageX, v.ImageY = p.fileBodyImagePosition()
	if pending := p.detail.next.reading; pending != nil && pending.Reading != nil && pending.Comparison == p.Comparison && pending.CurrentPath == p.currentPath && pending.Mode == p.mode && pending.Side == p.Side && pending.Scope == p.Scope && (p.sourceRev == "" || pending.SourceRev == "" || pending.SourceRev == p.sourceRev) {
		// The file payload has not installed its readers yet. Preserve reading
		// from the same installed snapshot; this is data, never a pending action.
		saved := pending.readingWithPageContext(p)
		v.SourceDigest, v.DiffDigest = saved.SourceDigest, saved.DiffDigest
		v.Code = palette.CloneReading(saved.Code)
		if saved.Diff != nil {
			diff := *saved.Diff
			for i := range diff.Sides {
				diff.Sides[i] = *palette.CloneReading(&saved.Diff.Sides[i])
			}
			diff.Revealed = slices.Clone(saved.Diff.Revealed)
			v.Diff = &diff
		}
		v.DiagramModes = maps.Clone(saved.DiagramModes)
		v.MarkdownX, v.MarkdownY, v.TOCOpen, v.TOCFilter = saved.MarkdownX, saved.MarkdownY, saved.TOCOpen, saved.TOCFilter
	}
	if p.hasSource() {
		v.SourceDigest, _ = p.fileBody.Model().Document().ReadingDigests()
		state := p.fileBodyReadingValue().Code
		v.Code = &state
	}
	if p.hasDiff() {
		_, v.DiffDigest = p.fileBody.Model().Document().ReadingDigests()
		state := p.fileBodyReadingValue().Diff
		v.Diff = &state
	}
	if p.fileBody.Outline() != nil {
		v.DiagramModes = preview.DiagramModes
		v.MarkdownX, v.MarkdownY = preview.MarkdownX, preview.MarkdownY
		if body, reading, ok := p.md.SnapshotReading(); ok && body == strconv.FormatUint(p.markdownInstance, 10) && reading.Version == p.fileBody.Outline().Version() {
			v.MarkdownX, v.MarkdownY = reading.X, reading.Y
		}
		v.TOCOpen, v.TOCFilter = preview.TOCOpen, preview.TOCFilter
	}
}

func installBodyReading(p *page, v *pageReading) {
	p.fileBody = p.fileBody.At(v.ImageX, v.ImageY)
}

func encodeBodyReading(v *pageReading, out *workspacesnapshot.AppPageReading) {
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

func decodeBodyReading(v *workspacesnapshot.AppPageReading, out *pageReading) {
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

func installImageScale(p *page, v *pageReading) {
	p.fileBody = p.fileBody.WithZoom(v.Zoom, v.ImageFit)
}

func encodeVerifiedDocuments(v *pageReading, out *workspacesnapshot.AppPageReading) {
	out.SourceDigest, out.DiffDigest = v.SourceDigest, v.DiffDigest
	out.Code = workspacecodec.Pointer(v.Code, workspacecodec.EncodeReadingState)
	out.Diff = workspacecodec.Pointer(v.Diff, workspacecodec.EncodeDiffReadingState)
}

func decodeVerifiedDocuments(v *workspacesnapshot.AppPageReading, out *pageReading) {
	out.SourceDigest, out.DiffDigest = v.SourceDigest, v.DiffDigest
	out.Code = workspacecodec.Pointer(v.Code, workspacecodec.DecodeReadingState)
	out.Diff = workspacecodec.Pointer(v.Diff, workspacecodec.DecodeDiffReadingState)
}

func captureBodyPage(p *page, v *savedPage) {
	state := p.fileBody.Save()
	v.ArtifactKind, v.DiffContext, v.FullContext = state.ArtifactKind, state.DiffContext, state.FullContext
}

func installBodyPage(p *page, v *savedPage) {
	p.fileBody = p.fileBody.Restored(body.Saved{ArtifactKind: v.ArtifactKind, DiffContext: v.DiffContext, FullContext: v.FullContext})
}

func encodeBodyPage(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.ArtifactKind = v.ArtifactKind
	out.DiffContext = v.DiffContext
	out.FullContext = v.FullContext
}

func decodeBodyPage(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.ArtifactKind = v.ArtifactKind
	out.DiffContext = v.DiffContext
	out.FullContext = v.FullContext
}

func installFileReopen(p *page, v *savedPage) {
	// Blame restores its own lines through its content slot. Its
	// path identifies the annotation target, with no file body to await.
	if v.Kind != pagekind.Blame && (v.CurrentPath != "" || v.Kind == pagekind.Artifact) {
		reading := *v
		p.reopenAt(&reading)
	}
}

func captureWaitingReading(p *page, v *savedPage) {
	if p.inputsRestored || p.listTarget() != nil {
		v.Reading = v.readingWithPageContext(p)
		v.DiffContext, v.FullContext = p.fileBody.Context(), p.fileBody.Full()
	}
}

// File loading installs defaults first; restore only when the successfully
// loaded payload still has the saved file/version identity and capability.
func restoreReadingPreview(p *page) {
	saved := p.detail.next.reading
	if saved == nil {
		return
	}
	p.dropReading()
	sameRevision := saved.SourceRev == "" || saved.SourceRev == p.sourceRev
	sameLiveTarget := saved.target().SameHeadScopedTarget(p.ReadingTarget)
	if !sameLiveTarget && (saved.Comparison != p.Comparison || !sameRevision) || saved.CurrentPath != p.currentPath || saved.Mode != p.mode || saved.Side != p.Side || saved.Scope != p.Scope || saved.Kind == pagekind.Artifact && (p.kind != pagekind.Artifact || saved.ArtifactKind != p.fileBody.ArtifactKind()) {
		return
	}
	if v := saved.readingWithPageContext(p); v != nil {
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{}
		sourceDigest, diffDigest := p.bodyDocumentValue().ReadingDigests()
		sourceMatches := sameRevision && (!readtarget.Mutable(p.sourceRev) || sourceDigest != "" && sourceDigest == v.SourceDigest)
		if p.fileBody.Model() != nil {
			document := body.SavedDocument{StaleSource: !sourceMatches, StaleDiff: readtarget.MutableComparison(p.Comparison, p.Scope) && (diffDigest == "" || diffDigest != v.DiffDigest), LiveViewport: saved.liveViewport}
			if p.hasSource() {
				document.Code = v.Code
			}
			if p.hasDiff() {
				document.Diff = v.Diff
			}
			p.fileBody = p.fileBody.WithSavedDocument(document)
		}
		if p.fileBody.Outline() != nil {
			x, y := v.MarkdownX, v.MarkdownY
			if !sourceMatches && !saved.liveViewport {
				x, y = 0, 0
			}
			p.fileBody = p.fileBody.RestoredPanel(v.TOCOpen, v.TOCFilter, x, y, v.DiagramModes)
		}
		p.files = p.files.MovedTo(v.Files, v.FilesAnchor)
	}
	switch saved.Preview {
	case 0:
		if p.hasDiff() {
			p.installPreview(0)
		}
	case 1:
		if p.hasSource() {
			p.installPreview(1)
		}
	case 2:
		if renderedPreviewAvailable(p) {
			p.installPreview(2)
		}
	}
}

// File reading can arrive after an explicit page context change. Retain the
// file's cursors and revealed ranges, adjusting only the context-driven flag.
func (v *savedPage) readingWithPageContext(p *page) *pageReading {
	reading := v.Reading
	if reading == nil || reading.Diff == nil || p.fileBody.Context() == "" ||
		(v.DiffContext == p.fileBody.Context() && v.FullContext == p.fileBody.Full()) {
		return reading
	}
	updated, diff := *reading, *reading.Diff
	diff.ExpandUnchanged = p.fileBody.Full() || p.fileBody.Context() == "full"
	updated.Diff = &diff
	return &updated
}
