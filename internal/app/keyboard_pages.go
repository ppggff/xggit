package app

// Cross-feature coordination. Connect focus transfers to the selected repository, page and
// active keyboard surface.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/keyboard"
	"xggit/internal/pagekind"
)

func pageFocusKey(p *page, name string) string { return keyboard.PageKey(p.id, name) }

func (a *App) keyboardPlace() keyboard.Place {
	v := keyboard.Place{Covered: a.workspaceModalOpen(), Palette: a.commandPanel.Open()}
	s := a.current()
	if s == nil || s.repo == nil {
		return v
	}
	v.Open, v.Repository, v.Unavailable = true, s.repo.Identity(), s.unavailable.Present()
	p := s.current()
	if p == nil {
		return v
	}
	v.Page, v.Kind, v.Restoring = p.id, p.kind, p.restorePending()
	v.Commits, v.Unchosen, v.Loading = p.hasCommitTable(), hasHistory(p) && p.commit.OID == "", p.loadingSnapshot
	v.Subset, v.Context = p.search.HasSubset(), p.search.Ready() && !p.searchJob.Busy && p.searchJob.Err == ""
	v.Readable = !p.fileJob.Busy && !p.fileBody.Large() && p.fileBody.Module() == nil && p.files.Len() > 0 && p.fileJob.Err == ""
	switch {
	case p.preview == 0 && p.hasDiff():
		v.Text = keyboard.Diff
	case p.preview == 1 && p.hasSource():
		v.Text = keyboard.Source
	}
	return v
}

// This is a mounted native target, independent of layout and caret geometry.
// A pending request for an old document cannot focus a replacement on a later frame.
func (a *App) workspaceFocusIdentity(target, key string) string {
	s := a.current()
	if s == nil || s.repo == nil {
		return ""
	}
	p := s.current()
	value := struct {
		Key, Source, Page, Document string
		Epoch, Incarnation          uint64
	}{Key: key, Source: s.repo.Identity(), Epoch: s.commandEpoch}
	if target != "sidebar" && target != "sidebar-filter" {
		if p == nil {
			return ""
		}
		value.Page, value.Incarnation = p.id, p.commandInstance
		if target == "content" {
			doc := struct {
				Document     string
				File, Detail uint64
				Preview      int
			}{Document: a.fileBodyDocumentIdentity(p), File: p.fileJob.Seq, Detail: p.detailJob.Seq, Preview: p.preview}
			value.Document = cmdkernel.Key(doc)
		}
		if target == "search-context" {
			value.Document = cmdkernel.Key(struct {
				Row, File string
				Seq       uint64
			}{fmt.Sprint(p.search.Row()), p.currentPath, p.searchJob.Seq})
		}
	}
	return cmdkernel.Key(value)
}

func (a *App) keyboardSnapshot() keyboard.Summary {
	focus := keyboard.Focus{Key: a.keyboardCurrent(), Context: a.keyboardContext()}
	if a.resume != nil {
		focus.Restoring = a.resume.restoreFocus
	}
	return a.keyboard.Summary(a.keyboardPlace(), focus, a.tr)
}

func (a *App) cancelKeyboardTransfer() {
	a.keyboard = a.keyboard.GivenUp()
	if a.resume != nil {
		a.resume.acceptFocus(true, "")
	}
}

// keyboardHost serves ui.focus for the page that it names.
type keyboardHost struct {
	featureHost
	owner  *session
	origin *page
}

func (t availabilityContext) keyboardHost() keyboard.Host {
	return keyboardHost{featureHost{t.App}, t.owner, t.page}
}

func focusOf(e *cmdexec.Execution) bool { return e.Result.CommandID == "ui.focus" }

func (h keyboardHost) Place() keyboard.Place { return h.a.keyboardPlace() }
func (h keyboardHost) State() keyboard.State { return h.a.keyboard }
func (h keyboardHost) Identity(target, key string) string {
	return h.a.workspaceFocusIdentity(target, key)
}

func (h keyboardHost) Page() keyboard.Page {
	s, p := h.owner, h.origin
	if s == nil || p == nil {
		return keyboard.Page{}
	}
	v := keyboard.Page{Front: h.a.foregroundPage(s, p), Unavailable: s.unavailable.Present(), Location: p.repo.Location(), Guard: h.a.liveOpenPageGuard(s, p)}
	if p.restorePending() {
		v.Reopening, v.Location = p.restoreLocation() != v.Location, p.restoreLocation()
	}
	return v
}

func (h keyboardHost) Layout() keyboard.Layout {
	p := h.origin
	return keyboard.Layout{Sidebar: !h.a.prefs.SidebarHidden, SidebarVisible: !h.a.sidebarHidden(), Details: !p.info.Hidden(), Files: !p.files.Hidden(), DetailOnly: p.info.Focused()}
}

func (h keyboardHost) Show(e *cmdexec.Execution, layout keyboard.Layout, next keyboard.State, effects []cmdkernel.Effect) error {
	a, p := h.a, h.origin
	stored := a.prefs
	stored.SidebarHidden = !layout.Sidebar
	if stored.SidebarHidden != a.prefs.SidebarHidden {
		if err := a.persistPrefs(stored); err != nil {
			return fmt.Errorf("保存设置失败：%w", err)
		}
	}
	p.captureBodyComponentPose()
	err := e.Kernel.Commit(a.liveOpenPageGuard(h.owner, p), effects, func() cmdkernel.StateToken {
		a.installSidebarVisibility(stored.SidebarHidden)
		p.installDetailState(p.info.WithHidden(!layout.Details).WithFocused(layout.DetailOnly))
		p.installFilesState(p.files.WithHidden(!layout.Files))
		a.cancelKeyboardTransfer()
		a.keyboard = next
		return a.uiStateToken()
	})
	if err != nil {
		e.Fail("publication_failed", err.Error())
		return err
	}
	a.coordinatePanelClose(e, "commands")
	return nil
}

// keyboardWindow answers what the shortcuts depend on.
type keyboardWindow struct{ a *App }

func (w keyboardWindow) Place() keyboard.Place { return w.a.keyboardPlace() }
func (w keyboardWindow) Region() string        { return keyboard.Region(w.a.keyboardContext()) }
func (w keyboardWindow) Exporting() bool       { return w.a.exports.Slot().Busy }
func (w keyboardWindow) LastForm() string      { return w.a.commandPanel.ID() }
func (w keyboardWindow) Own() []keyboard.UserShortcut {
	return w.a.userShortcutState()
}
func (w keyboardWindow) Identity(target, key string) string {
	return w.a.workspaceFocusIdentity(target, key)
}

func (w keyboardWindow) page() *page {
	if s := w.a.current(); s != nil {
		return s.current()
	}
	return nil
}

func (w keyboardWindow) Step() string {
	p, id := w.page(), "search.navigate"
	if p != nil && p.hasCommitTable() && (p.hasComparisonTable() || p.timeline.Find().Enabled) {
		id = "history.find"
		if !p.canStepHistoryFind() {
			return ""
		}
	}
	if d, _ := findCommand(id); w.a.commandDisabled(d) != "" {
		return ""
	}
	return id
}

func (w keyboardWindow) Rows() string {
	p := w.page()
	if p != nil && p.hasCommitTable() && (p.hasComparisonTable() || p.timeline.Find().Enabled) {
		return cmdkernel.Key([]any{p.historyListProjection().key, p.activeHistoryFind()})
	}
	if p == nil || p.kind != pagekind.Search {
		return ""
	}
	first := p.search.ListKey()
	return cmdkernel.Key([]any{p.commandInstance, p.primaryJob.Seq, p.sourceRev, first, p.search.Count(), p.search.Query().Text, p.search.Query().Regexp})
}

func (a *App) workspaceModalOpen() bool {
	return a.navigator.Open() || a.workspacePanelOpen()
}

// Navigation submitted from the palette may leave it after admission.
func (a *App) workspacePanelOpen() bool {
	return a.managementDestination() != "" || a.otherWorkspacePanelOpen()
}

func (a *App) otherWorkspacePanelOpen() bool {
	return a.commandLibrary.Open() || a.versions.State.Open() || a.themes.State.Open() || a.connections.State.Open() || a.operations.State.Open() || a.logs.State.Shown() || a.updates.State.Open() || a.about.state.Open() || a.messagePanel.Open() || a.browse.State.Open() || a.chooseJob.Busy
}
