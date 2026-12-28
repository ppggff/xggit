package app

// Cross-feature coordination. Rebuild the page identity, target, drafts and positions before
// resuming its reads.

import (
	"xggit/internal/feature/pages"
	"xggit/internal/feature/workspace"
	"xggit/internal/workspacesnapshot"
)

func capturePageIdentity(p *page, v *savedPage) {
	v.PageID, v.Path, v.Title, v.Kind, v.Notice = p.ID(), p.repo.Location(), p.Title(), p.Kind(), p.Notice()
}

func installPageIdentity(p *page, v *savedPage) {
	if v.PageID != "" {
		p.installPageState(p.WithID(v.PageID))
	}
	p.installPageState(p.WithNotice(v.Notice))
}

func captureReadingDestination(p *page, v *savedPage) {
	v.Commit = p.CommitID()
	saveTarget(v, p.persistentTarget())
}

func installReadingDestination(p *page, v *savedPage) {
	p.installTarget(v.target())
}

func captureReaderMode(p *page, v *savedPage) {
	v.Mode, v.Preview, v.OnlyFile, v.CurrentPath, v.SourceRev = p.Mode(), p.Preview(), p.OnlyFile(), p.CurrentPath(), p.SourceRevision()
}

func installReaderMode(p *page, v *savedPage) {
	p.installPageState(p.WithMode(v.Mode).WithPreview(v.Preview).WithOnlyFile(v.OnlyFile).WithRevision(v.SourceRev).WithPath(v.CurrentPath))
}

func capturePageDrafts(p *page, v *savedPage) {
	v.Inputs = p.savedInputs()
}

func installPageDrafts(p *page, v *savedPage) {
	applyInputs(p, v.Inputs)
}

func encodePageDrafts(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.Inputs = checkpoints.inputs.EncodeOptional(v.Inputs)
}

func decodePageDrafts(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.Inputs = checkpoints.inputs.DecodeOptional(v.Inputs)
}

func capturePagePositions(p *page, v *savedPage) {
	v.Reading = captureReading(p)
}

func installPagePositions(p *page, v *savedPage) {
	restorePageReading(p, v.Reading)
}

func encodePagePositions(v *savedPage, out *workspacesnapshot.AppSavedPage) {
	out.Reading = checkpoints.reading.EncodeOptional(v.Reading)
}

func decodePagePositions(v *workspacesnapshot.AppSavedPage, out *savedPage) {
	out.Reading = checkpoints.reading.DecodeOptional(v.Reading)
}

func captureSessionIdentity(s *session, v *savedSession) {
	v.Temporary, v.Path = s.temporary, s.repo.Location()
}

func installSessionIdentity(s *session, v *savedSession) {
	s.installTemporary(v.Temporary)
}

func captureWaitingPageIdentity(p *page, v *savedPage) {
	v.PageID = p.ID()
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

func readPageIdentityFields(v *savedPage) pages.Identity {
	return pages.Identity{
		PageID: v.PageID, Path: v.Path, Title: v.Title,
		Kind: v.Kind, Notice: v.Notice,
	}
}

func writePageIdentityFields(v *savedPage, s pages.Identity) {
	v.PageID, v.Path, v.Title = s.PageID, s.Path, s.Title
	v.Kind, v.Notice = s.Kind, s.Notice
}

func readReadingDestinationFields(v *savedPage) pages.DestinationRecord {
	return pages.DestinationRecord{
		Commit: v.Commit, Comparison: v.Comparison, Scope: v.Scope,
		Side: v.Side, SinglePath: v.SinglePath,
	}
}

func writeReadingDestinationFields(v *savedPage, s pages.DestinationRecord) {
	v.Commit, v.Comparison, v.Scope = s.Commit, s.Comparison, s.Scope
	v.Side, v.SinglePath = s.Side, s.SinglePath
}

func readReaderModeFields(v *savedPage) pages.ReaderMode {
	return pages.ReaderMode{
		Mode: v.Mode, Preview: v.Preview, OnlyFile: v.OnlyFile,
		CurrentPath: v.CurrentPath, SourceRev: v.SourceRev,
	}
}

func writeReaderModeFields(v *savedPage, s pages.ReaderMode) {
	v.Mode, v.Preview, v.OnlyFile = s.Mode, s.Preview, s.OnlyFile
	v.CurrentPath, v.SourceRev = s.CurrentPath, s.SourceRev
}

func readSessionIdentityFields(v *savedSession) workspace.SessionIdentity {
	return workspace.SessionIdentity{
		EntryID: v.EntryID, SourceID: v.SourceID, Temporary: v.Temporary,
		Path: v.Path,
	}
}

func writeSessionIdentityFields(v *savedSession, s workspace.SessionIdentity) {
	v.EntryID, v.SourceID, v.Temporary = s.EntryID, s.SourceID, s.Temporary
	v.Path = s.Path
}
