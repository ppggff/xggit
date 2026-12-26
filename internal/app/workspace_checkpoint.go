// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"sort"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func installConsumedPanels(a *App, v *savedPanels) {
	a.resume.panels = nil
}

func captureSessionPages(s *session, v *savedSession) {
	var pages []savedPage

	for _, page := range s.pages.All() {
		pages = append(pages, pageSnapshot(page))
	}
	var workPages []savedPage
	paths := make([]string, 0, len(s.workPages))
	for path := range s.workPages {
		if path != s.repo.Path {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		workPages = append(workPages, pageSnapshot(s.workPages[path]))
	}
	v.Pages, v.WorkPages, v.Active = pages, workPages, s.pages.Index()
}

func installSessionPages(s *session, saved *savedSession) {
	if len(saved.Pages) == 0 {
		return
	}
	pages := make([]*page, len(saved.Pages))
	for i, v := range saved.Pages {
		pages[i] = restoredSessionPage(s, saved, v, i == 0)
	}
	mains := map[string]*page{}
	for _, v := range saved.WorkPages {
		p := restoredSessionPage(s, saved, v, v.Kind == pagekind.History)
		if key := gitread.Placeholder(v.Path).Path; key != "" && key != s.repo.Path {
			mains[key] = p
		}
	}
	s.installSourcePages(pages, saved.Active, mains)
}

// Legacy workspace files stored these controls once on the repository.
// Rehydrate them for each page before installing the page's own fields.
func restoredSessionPage(s *session, saved *savedSession, v savedPage, main bool) *page {
	if v.Sidebar == nil {
		v.Sidebar = &savedSidebar{Filter: saved.SideFilter, Sort: saved.SideSort, Mode: saved.SideMode, Cursor: saved.SideCursorKey, Position: saved.SidePosition, Collapsed: saved.Collapsed, FilterCollapsed: saved.FilterCollapsed, GroupSort: saved.GroupSort}
	}
	if v.ReferenceMode == "" && main {
		v.ReferenceMode = "all"
		if len(saved.Included) > 0 {
			v.ReferenceMode = "selected"
		}
		v.Included, v.Hidden = cloneFlags(saved.Included), cloneFlags(saved.Hidden)
	}
	p := newPage(s.repo, v.Title, v.Kind)
	applyPageInputs(p, v)
	snapshot := v
	p.awaitRestore(&snapshot)
	return p
}

func encodeSessionPages(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.Pages = workspacecodec.Records(v.Pages, checkpoints.page.Encode)
	out.WorkPages = workspacecodec.Records(v.WorkPages, checkpoints.page.Encode)
	out.Active = v.Active
}

func decodeSessionPages(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.Pages = workspacecodec.Records(v.Pages, checkpoints.page.Decode)
	out.WorkPages = workspacecodec.Records(v.WorkPages, checkpoints.page.Decode)
	out.Active = v.Active
}

func encodeAppSavedTrail(v savedTrail) workspacesnapshot.AppSavedTrail {
	var out workspacesnapshot.AppSavedTrail
	out.Visits = workspacecodec.Records(v.Visits, checkpoints.page.Encode)
	out.Index = v.Index
	return out
}

func decodeAppSavedTrail(v workspacesnapshot.AppSavedTrail) savedTrail {
	var out savedTrail
	out.Visits = workspacecodec.Records(v.Visits, checkpoints.page.Decode)
	out.Index = v.Index
	out.shareDecodedTips()
	return out
}

func captureOpenSessions(a *App, v *workspaceRecord) {
	v.Sessions, v.ActiveRepo = a.captureSessionState()
}

func installOpenSessions(a *App, v *workspaceRecord) {
	a.prefs.OpenSessions = v.Sessions
	a.prefs.ActiveRepo = v.ActiveRepo
}

func encodeOpenSessions(v *workspaceRecord, out *workspacesnapshot.State) {
	out.Sessions = v.encodeSessions(v.Sessions)
	out.ActiveRepo = v.ActiveRepo
}

func decodeOpenSessions(v *workspacesnapshot.State, out *workspaceRecord) {
	out.Sessions = workspacecodec.Records(v.Sessions, checkpoints.session.Decode)
	out.ActiveRepo = v.ActiveRepo
}

func captureCheckpointVersion(a *App, v *workspaceRecord) {
	v.Version = workspaceVersion
}

func installCheckpointVersion(a *App, v *workspaceRecord) {
	a.resume.persisted = true
}

func encodeCheckpointVersion(v *workspaceRecord, out *workspacesnapshot.State) {
	out.Version = v.Version
}

func decodeCheckpointVersion(v *workspacesnapshot.State, out *workspaceRecord) {
	out.Version = v.Version
}

func capturePanelRecord(a *App, v *workspaceRecord) {
	checkpoints.panels.Capture(a, &v.Panels)
}

func installPanelRecord(a *App, v *workspaceRecord) {
	a.resume.panels = &v.Panels
}

func encodePanelRecord(v *workspaceRecord, out *workspacesnapshot.State) {
	checkpoints.panels.Encode(&v.Panels, &out.Panels)
}

func decodePanelRecord(v *workspacesnapshot.State, out *workspaceRecord) {
	checkpoints.panels.Decode(&v.Panels, &out.Panels)
}

func captureUnconsumedPanels(a *App, v *workspaceRecord) {
	if a.resume.panels != nil {
		v.Panels = *a.resume.panels
	}
}

func capturePendingRepository(a *App, v *workspaceRecord) {
	if a.startup.Active() != "" {
		v.ActiveRepo = a.startup.Active()
	}
}

// The streaming encoder consumes these values synchronously. A visit
// is frozen, so its long tip lists can be borrowed until MarshalWrite
// returns. Only the serialized byte buffer can reach the save queue.
// Ordinary encodeState callers still get independent, writable copies.
func (record *workspaceRecord) encodeSession(v savedSession) workspacesnapshot.AppSavedSession {
	var out workspacesnapshot.AppSavedSession
	if !record.streaming {
		return encodeAppSavedSession(v)
	}
	encodeCheckpointSession(&v, &out)
	return out
}

func (record *workspaceRecord) encodeSessions(v []savedSession) []workspacesnapshot.AppSavedSession {
	if record.streaming {
		return workspacecodec.Records(v, encodeCheckpointSession)
	}
	return workspacecodec.Records(v, checkpoints.session.Encode)
}

func encodeCheckpointSession(source *savedSession, wire *workspacesnapshot.AppSavedSession) {
	if len(source.Trail.Visits) == 0 {
		checkpoints.session.Encode(source, wire)
		return
	}
	v := *source
	visits := v.Trail.Visits
	v.Trail.Visits = nil
	checkpoints.session.Encode(&v, wire)
	// Both temporaries live for this session only. Each conversion writes to
	// a fresh wire value. No encoder retains an input record.
	var scratch visitEncoder
	wire.Trail.Visits = workspacecodec.Records(visits, scratch.encode)
}

type visitEncoder struct {
	page    savedPage
	request QueryFailure
}

func (t *visitEncoder) encode(source *savedPage, wire *workspacesnapshot.AppSavedPage) {
	if len(source.Query.Tips) < largeVisitTips {
		checkpoints.page.Encode(source, wire)
		return
	}
	t.page = *source
	p := &t.page
	ids := p.Query.Tips
	p.Query.Tips = nil
	var requested []string
	if p.RequestedQuery != nil {
		t.request = *p.RequestedQuery
		request := &t.request
		requested = request.Query.Tips
		request.Query.Tips = nil
		p.RequestedQuery = request
	}
	checkpoints.page.Encode(p, wire)
	wire.Query.Tips = ids
	if wire.RequestedQuery != nil {
		wire.RequestedQuery.Query.Tips = requested
	}
}
