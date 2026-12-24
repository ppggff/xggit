package app

import (
	"strings"
	"xggit/internal/keyboardui"
	"xggit/internal/keyboardview"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo/ui"
)

func (a *App) ensureKeyboardUI() {
	if a.keyboardUI == nil {
		a.keyboardUI = keyboardui.New()
	}
}
func (a *App) beginKeyboardInputs() { a.ensureKeyboardUI(); a.keyboardUI.Begin() }
func (a *App) registerNativeInput(key string, element ui.Element) {
	a.ensureKeyboardUI()
	identity := ""
	for _, spec := range keyboardTargets {
		if candidate, err := a.workspaceFocusKey(spec.id); err == nil && candidate == key {
			identity = a.workspaceFocusIdentity(spec.id, key)
			break
		}
	}
	a.keyboardUI.RegisterInput(key, identity, element)
}
func (a *App) installWorkspaceInputReading() {
	a.discardReplacedPickerRestore()
	a.ensureKeyboardUI()
	w := a.resume
	if w == nil {
		return
	}
	positions := []keyboardview.InputPose{}
	for key, pos := range w.restoreInputs {
		positions = append(positions, keyboardview.InputPose{Key: key, Anchor: pos.Anchor, Caret: pos.Caret})
	}
	install := keyboardview.NewInputInstall(w.restoreFocus, !a.workspaceModalOpen() && !a.commands.panel.open, positions)
	report := a.keyboardUI.InstallInputs(install)
	for _, key := range report.Installed {
		delete(w.restoreInputs, key)
	}
	if report.FocusInterrupted || report.FocusRestored {
		w.restoreFocus = ""
	}
	for _, pose := range report.Poses {
		w.inputs[pose.Key] = inputPosition{Anchor: pose.Anchor, Caret: pose.Caret, Focused: pose.Focused}
	}
	w.focus = report.Current
}

func (a *App) registerNativeKeyboard(key, kind, scene, lifetime, document string, version uint64) {
	a.ensureKeyboardUI()
	identity := key
	for _, spec := range keyboardTargets {
		if candidate, err := a.workspaceFocusKey(spec.id); err == nil && candidate == key {
			identity = a.workspaceFocusIdentity(spec.id, key)
			break
		}
	}
	a.keyboardUI.Register(keyboardview.Binding{Key: key, Identity: identity, Kind: kind, Scene: scene, Lifetime: lifetime, Document: document, Version: version})
}
func (a *App) prepareNativeKeyboardComponents() {
	parts := keyboardui.Components{Navigation: a.navigationUI, History: a.historyUI, Files: a.fileTreeUI, Blame: a.blameUI, Search: a.searchUI, FileBody: a.fileBodyUI, Command: a.commandUI, Log: a.logsUI}
	if a.workspaceModalOpen() || a.commands.panel.open {
		parts.Navigation = nil
		parts.History = nil
		parts.Files = nil
		parts.Blame = nil
		parts.Search = nil
		parts.FileBody = nil
	}
	if !a.logs.State.DetailOpen() {
		parts.Log = nil
	}
	if !a.commands.panel.open && !a.commands.library.open {
		parts.Command = nil
	}
	a.keyboardUI.Components(parts)
	s := a.current()
	if s == nil || s.repo == nil || a.workspaceModalOpen() || a.commands.panel.open {
		return
	}
	if !a.sidebarHidden() && s.unavailable == nil {
		a.registerNativeKeyboard("repo/"+s.repo.Identity()+"/list", "sidebar", a.sidebarScene(s), "", "", 0)
	}
	p := s.current()
	if p == nil {
		return
	}
	if hasHistory(p) && !p.detailFocus {
		a.registerNativeKeyboard(pageFocusKey(p, "history-list"), "history", a.historyScene(s, p), "", "", 0)
	}
	a.registerNativeKeyboard(pageFocusKey(p, "file-list"), "files", a.fileTreeScene(s, p), "", "", 0)
	if p.kind == pagekind.Blame {
		a.registerNativeKeyboard(pageFocusKey(p, "blame-list"), "blame", a.blameScene(s, p), "", "", 0)
	}
	if p.kind == pagekind.Search {
		a.registerNativeKeyboard(pageFocusKey(p, "match-list"), "search-results", a.searchScene(s, p), "", "", 0)
		a.registerNativeKeyboard(pageFocusKey(p, "search-context"), "search-context", a.searchScene(s, p), "", "", 0)
	}
}
func (a *App) keyboardCurrent() string {
	if a.keyboardUI == nil {
		return ""
	}
	current, _ := a.keyboardUI.Current()
	return current
}
func (a *App) keyboardContext() string {
	if a.keyboardUI == nil {
		return ""
	}
	_, context := a.keyboardUI.Current()
	return context
}
func (a *App) updateKeyboardFocus(c *ui.Context) {
	a.ensureKeyboardUI()
	a.prepareNativeKeyboardComponents()
	k := &a.keyboard
	if k.pending != "" {
		s := a.current()
		active := s != nil && (strings.HasPrefix(k.pending, "repo/"+s.repo.Identity()+"/") || s.current() != nil && strings.HasPrefix(k.pending, "page/"+s.current().id+"/"))
		if !active || a.workspaceModalOpen() || a.commands.panel.open || k.pendingIdentity == "" || a.workspaceFocusIdentity(k.pendingTarget, k.pending) != k.pendingIdentity {
			k.clearPending()
		}
	}
	restore := ""
	if a.resume != nil {
		restore = a.resume.restoreFocus
		if (a.workspaceModalOpen() || a.commands.panel.open) && (strings.HasPrefix(restore, "page/") || strings.HasPrefix(restore, "repo/")) {
			restore = ""
		}
	}
	report := a.keyboardUI.FinishFocus(c, keyboardview.Request{Key: k.pending, Identity: k.pendingIdentity, Serial: k.serial}, restore)
	if a.resume != nil {
		if report.Restored {
			a.resume.restoreFocus = ""
		}
		if report.Current != "" {
			a.resume.focus = report.Current
		}
	}
	if k.pending != "" && report.Consumed == k.serial && report.Identity == k.pendingIdentity {
		k.clearPending()
		if report.Failed {
			k.err = a.tr("该区域当前无法获得焦点")
		}
	}
}
