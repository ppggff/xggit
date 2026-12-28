package app

// Cross-feature coordination. Match document positions, diagrams and image scale to the saved
// file and comparison.

import (
	"xggit/internal/feature/body"
	"xggit/internal/filebodyview"
)

func (p *page) bodyCheckpointTarget() body.CheckpointTarget {
	return body.CheckpointTarget{Target: p.ReadingTarget(), Kind: p.Kind(), Path: p.CurrentPath(), Revision: p.SourceRevision(), Artifact: p.fileBody.ArtifactKind(), Mode: p.Mode()}
}
func (v *savedPage) bodyCheckpointTarget() body.CheckpointTarget {
	return body.CheckpointTarget{Target: v.target(), Kind: v.Kind, Path: v.CurrentPath, Revision: v.SourceRev, Artifact: v.ArtifactKind, Mode: v.Mode}
}
func (v *pageReading) bodyFields() body.SavedReading {
	return body.SavedReading{Documents: readVerifiedDocumentsFields(v), Preview: readBodyReadingFields(v)}
}
func (v *pageReading) setBodyFields(reading body.SavedReading) {
	writeVerifiedDocumentsFields(v, reading.Documents)
	writeBodyReadingFields(v, reading.Preview)
}
func captureBodyReading(p *page, v *pageReading) {
	preview := p.fileBody.Preview()
	reading := v.bodyFields()
	reading.Zoom, reading.ImageFit = preview.Zoom, preview.ImageFit
	reading.ImageX, reading.ImageY = p.fileBodyImagePosition()
	if pending := p.detail.Next().Reading; pending != nil && pending.Reading != nil && pending.bodyCheckpointTarget().MayCapture(p.bodyCheckpointTarget()) {
		reading = reading.WithPending(pending.readingWithPageContext(p).bodyFields())
	}
	if p.hasSource() || p.hasDiff() {
		src, diff := p.fileBody.Model().Document().ReadingDigests()
		pose := p.fileBodyReadingValue()
		if p.hasSource() {
			reading.SourceDigest = src
			code := pose.Code
			reading.Code = &code
		}
		if p.hasDiff() {
			reading.DiffDigest = diff
			value := pose.Diff
			reading.Diff = &value
		}
	}
	if outline := p.fileBody.Outline(); outline != nil {
		id, pose, ok := p.md.SnapshotReading()
		reading = reading.WithOutline(preview, p.markdownInstance, outline.Version(), id, pose, ok)
	}
	v.setBodyFields(reading)
}

func installBodyReading(p *page, v *pageReading) {
	p.fileBody = p.fileBody.At(v.ImageX, v.ImageY)
}

func installImageScale(p *page, v *pageReading) {
	p.fileBody = p.fileBody.WithZoom(v.Zoom, v.ImageFit)
}

func captureBodyPage(p *page, v *savedPage) {
	writeBodyPageFields(v, p.fileBody.Save())
}

func installBodyPage(p *page, v *savedPage) {
	p.fileBody = p.fileBody.Restored(readBodyPageFields(v))
}

func installFileReopen(p *page, v *savedPage) {
	// Blame restores its own lines through its content slot. Its
	// path identifies the annotation target, with no file body to await.
	if v.Kind.Traits().ReopensFile(v.CurrentPath != "") {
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
	saved := p.detail.Next().Reading
	if saved == nil {
		return
	}
	p.installPendingDetail(p.detail.DropReading())
	target, now := saved.bodyCheckpointTarget(), p.bodyCheckpointTarget()
	if !target.MayRestore(now) {
		return
	}
	if v := saved.readingWithPageContext(p); v != nil {
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{}
		source, diff := p.bodyDocumentValue().ReadingDigests()
		p.fileBody = p.fileBody.RestoredReading(v.bodyFields(), target, now, source, diff, saved.liveViewport)
		p.installFilesState(p.files.MovedTo(v.Files, v.FilesAnchor))
	}
	if p.fileBody.RestorablePreview(saved.Preview, p.CurrentPath(), p.md != nil) {
		p.installPreview(saved.Preview)
	}
}

// File reading can arrive after an explicit page context change. Retain the
// file's cursors and revealed ranges, adjusting only the context-driven flag.
func (v *savedPage) readingWithPageContext(p *page) *pageReading {
	reading := v.Reading
	if reading == nil {
		return nil
	}
	diff := p.fileBody.RestoredContext(readBodyPageFields(v), reading.Diff)
	if diff == reading.Diff {
		return reading
	}
	updated := *reading
	updated.Diff = diff
	return &updated
}

func readBodyPageFields(v *savedPage) body.Saved {
	return body.Saved{
		ArtifactKind: v.ArtifactKind, DiffContext: v.DiffContext, FullContext: v.FullContext,
	}
}

func writeBodyPageFields(v *savedPage, s body.Saved) {
	v.ArtifactKind, v.DiffContext, v.FullContext = s.ArtifactKind, s.DiffContext, s.FullContext
}

func readBodyReadingFields(v *pageReading) body.Preview {
	return body.Preview{
		ImageX: v.ImageX, ImageY: v.ImageY, Zoom: v.Zoom,
		ImageFit: v.ImageFit, DiagramModes: v.DiagramModes, MarkdownX: v.MarkdownX,
		MarkdownY: v.MarkdownY, TOCOpen: v.TOCOpen, TOCFilter: v.TOCFilter,
	}
}

func writeBodyReadingFields(v *pageReading, s body.Preview) {
	v.ImageX, v.ImageY, v.Zoom = s.ImageX, s.ImageY, s.Zoom
	v.ImageFit, v.DiagramModes, v.MarkdownX = s.ImageFit, s.DiagramModes, s.MarkdownX
	v.MarkdownY, v.TOCOpen, v.TOCFilter = s.MarkdownY, s.TOCOpen, s.TOCFilter
}

func readVerifiedDocumentsFields(v *pageReading) body.Documents {
	return body.Documents{
		SourceDigest: v.SourceDigest, DiffDigest: v.DiffDigest, Code: v.Code,
		Diff: v.Diff,
	}
}

func writeVerifiedDocumentsFields(v *pageReading, s body.Documents) {
	v.SourceDigest, v.DiffDigest, v.Code = s.SourceDigest, s.DiffDigest, s.Code
	v.Diff = s.Diff
}
