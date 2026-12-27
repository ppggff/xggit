package app

// Cross-feature coordination. Rebuild the page identity, target, drafts and positions before
// resuming its reads.

import (
	"xggit/internal/pagekind"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func capturePageIdentity(p *page, v *savedPage) {
	v.PageID, v.Path, v.Title, v.Kind, v.Notice = p.id, p.repo.Location(), p.title, p.kind, p.notice
}

func installPageIdentity(p *page, v *savedPage) {
	if v.PageID != "" {
		p.pageState = p.withID(v.PageID)
	}
	p.pageState = p.withNotice(v.Notice)
}

func encodePageIdentity(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.PageID = v.PageID
	out.Path = v.Path
	out.Title = v.Title
	out.Kind = string(v.Kind)
	out.Notice = v.Notice
}

func decodePageIdentity(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.PageID = v.PageID
	out.Path = v.Path
	out.Title = v.Title
	out.Kind = pagekind.Kind(v.Kind)
	out.Notice = v.Notice
}

func captureReadingDestination(p *page, v *savedPage) {
	v.Commit = p.commit.OID
	saveTarget(v, p.persistentTarget())
}

func installReadingDestination(p *page, v *savedPage) {
	p.installTarget(v.target())
}

func encodeReadingDestination(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.Commit = v.Commit
	out.Comparison = workspacecodec.EncodeComparison(v.Comparison)
	out.Scope = v.Scope
	out.Side = v.Side
	out.SinglePath = v.SinglePath
}

func decodeReadingDestination(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.Commit = v.Commit
	out.Comparison = workspacecodec.DecodeComparison(v.Comparison)
	out.Scope = v.Scope
	out.Side = v.Side
	out.SinglePath = v.SinglePath
}

func captureReaderMode(p *page, v *savedPage) {
	v.Mode, v.Preview, v.OnlyFile, v.CurrentPath, v.SourceRev = p.mode, p.preview, p.onlyFile, p.currentPath, p.sourceRev
}

func installReaderMode(p *page, v *savedPage) {
	p.pageState = p.withMode(v.Mode).withPreview(v.Preview).withOnlyFile(v.OnlyFile).withRevision(v.SourceRev).withPath(v.CurrentPath)
}

func encodeReaderMode(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.Mode = v.Mode
	out.Preview = v.Preview
	out.OnlyFile = v.OnlyFile
	out.CurrentPath = v.CurrentPath
	out.SourceRev = v.SourceRev
}

func decodeReaderMode(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.Mode = v.Mode
	out.Preview = v.Preview
	out.OnlyFile = v.OnlyFile
	out.CurrentPath = v.CurrentPath
	out.SourceRev = v.SourceRev
}

func capturePageDrafts(p *page, v *savedPage) {
	v.Inputs = p.savedInputs()
}

func installPageDrafts(p *page, v *savedPage) {
	applyInputs(p, v.Inputs)
}

func encodePageDrafts(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.Inputs = workspacecodec.Optional(v.Inputs, checkpoints.inputs.Encode)
}

func decodePageDrafts(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.Inputs = workspacecodec.Optional(v.Inputs, checkpoints.inputs.Decode)
}

func capturePagePositions(p *page, v *savedPage) {
	v.Reading = captureReading(p)
}

func installPagePositions(p *page, v *savedPage) {
	restorePageReading(p, v.Reading)
}

func encodePagePositions(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.Reading = workspacecodec.Optional(v.Reading, checkpoints.reading.Encode)
}

func decodePagePositions(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.Reading = workspacecodec.Optional(v.Reading, checkpoints.reading.Decode)
}

func captureSessionIdentity(s *session, v *savedSession) {
	v.Temporary, v.Path = s.temporary, s.repo.Location()
}

func installSessionIdentity(s *session, v *savedSession) {
	s.installTemporary(v.Temporary)
}

func encodeSessionIdentity(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.EntryID = v.EntryID
	out.SourceID = v.SourceID
	out.Temporary = v.Temporary
	out.Path = v.Path
}

func decodeSessionIdentity(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.EntryID = v.EntryID
	out.SourceID = v.SourceID
	out.Temporary = v.Temporary
	out.Path = v.Path
}

func captureWaitingPageIdentity(p *page, v *savedPage) {
	v.PageID = p.id
}

func captureWaitingDrafts(p *page, v *savedPage) {
	if p.inputsRestored {
		v.Inputs = p.savedInputs()
	}
}

func applyRestoredPageInputs(p *page, v savedPage) {
	live := captureInputs(p)
	detailFocus := p.info.Focused()
	if p.inputsRestored {
		v.Collaboration = p.savedCollaborationView()
	}
	applyPageInputs(p, v)
	p.installDetailState(p.info.WithFocused(detailFocus))
	applyInputs(p, live)
}
