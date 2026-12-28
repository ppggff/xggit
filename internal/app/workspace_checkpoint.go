package app

// Cross-feature coordination. Compose the saved session, page and panel records in their
// registered restore order.

import (
	"xggit/internal/feature/workspace"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

func installConsumedPanels(a *App, v *savedPanels) {
	a.resume.panels = nil
}

func captureSessionPages(s *session, v *savedSession) {
	v.Pages, v.WorkPages = workspace.CapturePages(s.pages.At, s.pages.Len(), s.workPages, s.repo.Path, pageSnapshot)
	v.Active = s.pages.Index()
}

func installSessionPages(s *session, saved *savedSession) {
	pages, mains := workspace.RestorePages(saved.Pages, saved.WorkPages, s.repo.Path,
		func(v savedPage) workspace.PageRole {
			return workspace.PageRole{Path: v.Path, Main: v.Kind == pagekind.History}
		},
		func(v savedPage, main bool) *page { return restoredSessionPage(s, saved, v, main) })
	if len(pages) > 0 {
		s.installSourcePages(pages, saved.Active, mains)
	}
}

// Legacy workspace files stored these controls once on the repository.
// Rehydrate them for each page before installing the page's own fields.
func restoredSessionPage(s *session, saved *savedSession, v savedPage, main bool) *page {
	if v.Sidebar == nil {
		v.Sidebar = readMainSidebarFields(saved).LegacyPage(readSidebarControlsFields(saved))
	}
	if v.ReferenceMode == "" && main {
		v.ReferenceMode, v.Included, v.Hidden = readMainTraversalFields(saved).LegacyScope()
	}
	p := newPage(s.repo, v.Title, v.Kind)
	applyPageInputs(p, v)
	snapshot := v
	p.awaitRestore(&snapshot)
	return p
}

func encodeSessionPages(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.Pages = checkpoints.page.EncodeRows(v.Pages)
	out.WorkPages = checkpoints.page.EncodeRows(v.WorkPages)
	out.Active = v.Active
}

func decodeSessionPages(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.Pages = checkpoints.page.DecodeRows(v.Pages)
	out.WorkPages = checkpoints.page.DecodeRows(v.WorkPages)
	out.Active = v.Active
}

func captureOpenSessions(a *App, v *workspaceRecord) {
	v.Sessions, v.ActiveRepo = a.captureSessionState()
}

func installOpenSessions(a *App, v *workspaceRecord) {
	a.installOpenReadings(v.Sessions, v.ActiveRepo)
}

func encodeOpenSessions(v *workspaceRecord, out *workspacesnapshot.State) {
	out.Sessions = checkpoints.writer.Sessions(v.Sessions, v.streaming)
	out.ActiveRepo = v.ActiveRepo
}

func decodeOpenSessions(v *workspacesnapshot.State, out *workspaceRecord) {
	out.Sessions = checkpoints.session.DecodeRows(v.Sessions)
	out.ActiveRepo = v.ActiveRepo
}

func captureCheckpointVersion(a *App, v *workspaceRecord) {
	v.Version = workspaceVersion
}

func installCheckpointVersion(a *App, v *workspaceRecord) {
	a.resume.persisted = true
}

func capturePanelRecord(a *App, v *workspaceRecord) {
	checkpoints.panels.Capture(a, &v.Panels)
}

func installPanelRecord(a *App, v *workspaceRecord) {
	a.resume.panels = &v.Panels
}

func captureUnconsumedPanels(a *App, v *workspaceRecord) {
	if a.resume.panels != nil {
		v.Panels = *a.resume.panels
	}
}

func capturePendingRepository(a *App, v *workspaceRecord) {
	v.ActiveRepo = a.startup.CheckpointRepository(v.ActiveRepo)
}
