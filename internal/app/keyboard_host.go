package app

// Native mount. Install native inputs and hand off focus as the mounted workspace changes.

import (
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/keyboard"
	"xggit/internal/keyboardcommand"
	"xggit/internal/keyboardui"
	"xggit/internal/keyboardview"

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
	visible := keyboard.VisibleComponents(a.workspaceModalOpen(), a.commandPanel.Open(), a.logs.State.DetailOpen(), a.commandLibrary.Open())
	parts := keyboardui.Components{}
	if visible.Workspace {
		parts.Navigation, parts.History, parts.Files, parts.Blame, parts.Search, parts.FileBody = a.navigationUI, a.historyUI, a.fileTreeUI, a.blameUI, a.searchUI, a.fileBodyUI
	}
	if visible.Log {
		parts.Log = a.logsUI
	}
	if visible.Command {
		parts.Command = a.commandUI
	}
	a.keyboardUI.Components(parts)
	s := a.current()
	if !visible.Workspace || s == nil || s.repo == nil {
		return
	}
	if visible.Sidebar(a.sidebarHidden(), s.unavailable.Present()) {
		a.registerNativeKeyboard(keyboard.ListKey(s.repo.Identity()), "sidebar", a.sidebarScene(s), "", "", 0)
	}
	p := s.current()
	if p == nil {
		return
	}
	visible.PageTargets(p.id, p.kind, p.info.Focused(), func(key, component string) {
		var scene string
		switch component {
		case "history":
			scene = a.historyScene(s, p)
		case "files":
			scene = a.fileTreeScene(s, p)
		case "blame":
			scene = a.blameScene(s, p)
		case "search-results", "search-context":
			scene = a.searchScene(s, p)
		}
		a.registerNativeKeyboard(key, component, scene, "", "", 0)
	})
}

func (a *App) observedFocus() keyboard.Focus {
	var current func() (string, string)
	if a.keyboardUI != nil {
		current = a.keyboardUI.Current
	}
	var restoring string
	if a.resume != nil {
		restoring = a.resume.restoreFocus
	}
	return keyboard.ObserveFocus(current, restoring)
}
func (a *App) keyboardContext() string { return a.observedFocus().Context }

func (a *App) updateKeyboardFocus(c *ui.Context) {
	a.ensureKeyboardUI()
	a.prepareNativeKeyboardComponents()
	a.keyboard = a.keyboard.Checked(a.keyboardPlace(), a.workspaceFocusIdentity)
	restore := a.observedFocus().Restorable(a.workspaceModalOpen(), a.commandPanel.Open())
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
