package app

// Native mount. Install native inputs and hand off focus as the mounted workspace changes.

import (
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/keyboard"
	"xggit/internal/keyboardcommand"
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
	if target := a.keyboardPlace().Target(key); target != "" {
		identity = a.workspaceFocusIdentity(target, key)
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
	install := keyboardview.NewInputInstall(w.restoreFocus, !a.workspaceModalOpen() && !a.commandPanel.Open(), positions)
	report := a.keyboardUI.InstallInputs(install)
	w.acceptInputReport(report.Installed, report.Poses, report.Current, report.FocusInterrupted || report.FocusRestored)
}

func (a *App) registerNativeKeyboard(key, kind, scene, lifetime, document string, version uint64) {
	a.ensureKeyboardUI()
	identity := key
	if target := a.keyboardPlace().Target(key); target != "" {
		identity = a.workspaceFocusIdentity(target, key)
	}
	a.keyboardUI.Register(keyboardview.Binding{Key: key, Identity: identity, Kind: kind, Scene: scene, Lifetime: lifetime, Document: document, Version: version})
}
func (a *App) prepareNativeKeyboardComponents() {
	parts := keyboardui.Components{Navigation: a.navigationUI, History: a.historyUI, Files: a.fileTreeUI, Blame: a.blameUI, Search: a.searchUI, FileBody: a.fileBodyUI, Command: a.commandUI, Log: a.logsUI}
	if a.workspaceModalOpen() || a.commandPanel.Open() {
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
	if !a.commandPanel.Open() && !a.commandLibrary.Open() {
		parts.Command = nil
	}
	a.keyboardUI.Components(parts)
	s := a.current()
	if s == nil || s.repo == nil || a.workspaceModalOpen() || a.commandPanel.Open() {
		return
	}
	if !a.sidebarHidden() && !s.unavailable.Present() {
		a.registerNativeKeyboard(keyboard.ListKey(s.repo.Identity()), "sidebar", a.sidebarScene(s), "", "", 0)
	}
	p := s.current()
	if p == nil {
		return
	}
	if hasHistory(p) && !p.info.Focused() {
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
	a.keyboard = a.keyboard.Checked(a.keyboardPlace(), a.workspaceFocusIdentity)
	restore := ""
	if a.resume != nil {
		restore = a.resume.restoreFocus
		if (a.workspaceModalOpen() || a.commandPanel.Open()) && (strings.HasPrefix(restore, "page/") || strings.HasPrefix(restore, "repo/")) {
			restore = ""
		}
	}
	request := a.keyboard.Waiting()
	report := a.keyboardUI.FinishFocus(c, keyboardview.Request{Key: request.Key, Identity: request.Identity, Serial: a.keyboard.Serial()}, restore)
	if a.resume != nil {
		a.resume.acceptFocus(report.Restored, report.Current)
	}
	failure := ""
	if report.Failed {
		failure = a.tr("该区域当前无法获得焦点")
	}
	a.keyboard = a.keyboard.Done(report.Consumed, report.Identity, failure)
}

// shortcutFrame is what the shortcuts of one drawing were made for.
type shortcutFrame struct {
	run     string
	owner   *session
	page    *page
	guard   cmdkernel.Guard
	entries []keyboard.Shortcut
}

func (a *App) shortcutFrame() shortcutFrame {
	f := shortcutFrame{run: a.commandRun(), owner: a.current(), entries: keyboard.Shortcuts(keyboardWindow{a})}
	if f.owner != nil {
		f.page = f.owner.current()
		if f.page != nil {
			f.guard = a.historyOwnerGuard(f.owner, f.page)
		}
	}
	return f
}

func (f shortcutFrame) model() keyboardview.Shortcuts {
	var entries []keyboardview.Shortcut
	for i, v := range f.entries {
		entries = append(entries, keyboardview.Shortcut{ID: strconv.Itoa(i), Mods: v.Mods, Key: v.Key})
	}
	return keyboardview.NewShortcuts(entries)
}

func (a *App) consumeShortcut(f shortcutFrame, key string) bool {
	if a.closing || f.run != a.commandRun() || f.owner != a.current() {
		return false
	}
	if f.owner != nil && (f.page != f.owner.current() || f.page != nil && !f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page))) {
		return false
	}
	i, err := strconv.Atoi(key)
	if err != nil || i < 0 || i >= len(f.entries) {
		a.reportError("快捷键缺少已登记语义")
		return false
	}
	shortcut := f.entries[i]
	if !shortcut.Current(keyboardWindow{a}) {
		return false
	}
	args := shortcutInput{Target: shortcut.Target, Direction: shortcut.Direction}
	if f.page != nil {
		definition, _ := findCommand(shortcut.Command)
		for _, parameter := range definition.Parameters {
			switch parameter.Name {
			case "repository":
				args.Repository = a.repositoryCommandKey(f.owner)
			case "page":
				args.Page = f.page.id
			}
		}
	}
	raw, _ := cmdexec.EncodeControlArgs(args)
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: shortcut.Command, Arguments: raw, Source: "shortcut"})
	if result.Error != nil {
		a.reportError(result.Error.Message)
		return false
	}
	return true
}

func (a *App) registerGlobalShortcuts(c *ui.Context) {
	f := a.shortcutFrame()
	client := keyboardcommand.NewClient(func(key string) bool { return a.consumeShortcut(f, key) })
	keyboardui.RegisterShortcuts(c, f.model(), client)
}

type shortcutInput struct {
	cmdexec.Empty
	Direction  string `json:"direction,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
}
