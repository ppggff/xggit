package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/keyboardcommand"
	"xggit/internal/keyboardui"
	"xggit/internal/keyboardview"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo/ui"
)

type shortcutBinding struct {
	request                                  UICommandRequest
	focus, identity, searchRows, definitions string
}
type shortcutFrame struct {
	run      string
	owner    *session
	page     *page
	guard    cmdkernel.Guard
	model    keyboardview.Shortcuts
	bindings map[string]shortcutBinding
}

func (a *App) shortcutSearchRows(p *page) string {
	if p != nil && p.hasCommitTable() && (p.hasComparisonTable() || p.historyFind.Enabled) {
		return cmdkernel.Key([]any{p.historyListProjection().key, *p.activeHistoryFind()})
	}
	if p == nil || p.kind != pagekind.Search {
		return ""
	}
	first := ""
	if len(p.matches) > 0 {
		first = fmt.Sprintf("%p", &p.matches[0])
	}
	return cmdkernel.Key([]any{p.commandInstance, p.primaryJob.Seq, p.sourceRev, first, len(p.matches), p.searchReading.text, p.searchReading.regexp})
}
func (a *App) projectShortcuts() shortcutFrame {
	f := shortcutFrame{run: a.commandRun(), owner: a.current(), bindings: map[string]shortcutBinding{}}
	if f.owner != nil {
		f.page = f.owner.current()
		if f.page != nil {
			f.guard = a.historyOwnerGuard(f.owner, f.page)
		}
	}
	entries := []keyboardview.Shortcut{}
	add := func(mods ui.Modifiers, key ui.Key, id string, args cmdexec.Args, focus, rows, definitions string) {
		if f.owner != nil && f.page != nil {
			definition, _ := findCommand(id)
			for _, parameter := range definition.Parameters {
				if parameter.Name == "repository" {
					args.Repository = a.repositoryCommandKey(f.owner)
				}
				if parameter.Name == "page" {
					args.Page = f.page.id
				}
			}
		}
		data, argumentKey := cmdexec.EncodeControlArgs(args)
		bindingKey := fmt.Sprintf("%d:%d:%s:%s", mods, key, id, argumentKey)
		entry := shortcutBinding{request: UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "shortcut"}, focus: focus, searchRows: rows, definitions: definitions}
		if focus != "" {
			if target, err := a.workspaceFocusKey(focus); err == nil {
				entry.identity = a.workspaceFocusIdentity(focus, target)
			} else {
				return
			}
		}
		f.bindings[bindingKey] = entry
		entries = append(entries, keyboardview.Shortcut{ID: bindingKey, Mods: mods, Key: key})
	}
	add(ui.Cmd, ui.KeyO, "repo.open", cmdexec.Args{}, "", "", "")
	add(ui.Cmd, ui.KeyK, "navigation.open", cmdexec.Args{}, "", "", "")
	add(ui.Cmd|ui.Shift, ui.KeyK, "commands.open", cmdexec.Args{}, "", "", "")
	add(ui.Cmd, ui.KeyComma, "settings.open", cmdexec.Args{}, "", "", "")
	if f.owner != nil && f.page != nil {
		add(ui.Cmd, ui.KeyR, "page.refresh", cmdexec.Args{}, "", "", "")
	}
	if !a.workspaceModalOpen() && !a.commands.panel.open {
		for _, spec := range []struct {
			mods   ui.Modifiers
			key    ui.Key
			target string
		}{{ui.Cmd, ui.Key1, "sidebar"}, {ui.Cmd, ui.Key2, "history"}, {ui.Cmd, ui.Key3, "files"}, {ui.Cmd, ui.Key4, "content"}, {ui.Cmd, ui.KeyF, "history-search"}, {ui.Cmd | ui.Shift, ui.KeyF, "file-filter"}} {
			target := spec.target
			if p := f.page; p != nil {
				if target == "history" {
					if p.kind == pagekind.Blame {
						target = "blame"
					}
					if p.kind == pagekind.Search {
						target = "search-results"
					}
				}
				if p.kind == pagekind.Search {
					if target == "history-search" {
						target = "search-input"
					}
					if target == "content" {
						target = "search-context"
					}
				}
			}
			if target == "history-search" && focusRegion(a.keyboardContext()) == "content" {
				continue
			}
			add(spec.mods, spec.key, "ui.focus", cmdexec.Args{Target: target}, target, "", "")
		}
		searchCommand := "search.navigate"
		if f.page != nil && f.page.hasCommitTable() && (f.page.hasComparisonTable() || f.page.historyFind.Enabled) {
			searchCommand = "history.find"
		}
		definition, _ := findCommand(searchCommand)
		stepBlocked := searchCommand == "history.find" && !f.page.canStepHistoryFind()
		if !stepBlocked && !a.exportJob.Busy && focusRegion(a.keyboardContext()) != "content" && a.commandDisabled(definition) == "" {
			rows := a.shortcutSearchRows(f.page)
			add(0, ui.KeyF3, searchCommand, cmdexec.Args{Direction: "next"}, "", rows, "")
			add(ui.Shift, ui.KeyF3, searchCommand, cmdexec.Args{Direction: "previous"}, "", rows, "")
		}
		shortcuts := a.userShortcutState()
		definitions := cmdkernel.Key(shortcuts)
		for _, binding := range shortcuts {
			_, key, _ := definitionShortcut(binding.Chord)
			target := binding.Target
			if a.commands.panel.id == target {
				target = ""
			}
			add(ui.Cmd|ui.Alt|ui.Shift, key, "commands.open", cmdexec.Args{Target: target}, "", "", definitions)
		}
	}
	f.model = keyboardview.NewShortcuts(entries)
	return f
}
func (a *App) consumeShortcut(f shortcutFrame, key string) bool {
	if a.closing || f.run != a.commandRun() || f.owner != a.current() {
		return false
	}
	if f.owner != nil && (f.page != f.owner.current() || f.page != nil && !f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page))) {
		return false
	}
	binding, ok := f.bindings[key]
	if !ok {
		a.error = "快捷键缺少已登记语义"
		return false
	}
	if binding.focus != "" {
		target, err := a.workspaceFocusKey(binding.focus)
		if err != nil || binding.identity != a.workspaceFocusIdentity(binding.focus, target) {
			return false
		}
	}
	if binding.searchRows != "" && (a.workspaceModalOpen() || a.commands.panel.open || a.exportJob.Busy || focusRegion(a.keyboardContext()) == "content" || binding.searchRows != a.shortcutSearchRows(f.page)) {
		return false
	}
	if binding.definitions != "" && (a.workspaceModalOpen() || a.commands.panel.open || binding.definitions != cmdkernel.Key(a.userShortcutState())) {
		return false
	}
	result := a.ExecuteUICommand(binding.request)
	if result.Error != nil {
		a.error = result.Error.Message
		return false
	}
	return true
}
func (a *App) registerGlobalShortcuts(c *ui.Context) {
	f := a.projectShortcuts()
	client := keyboardcommand.NewClient(func(key string) bool { return a.consumeShortcut(f, key) })
	keyboardui.RegisterShortcuts(c, f.model, client)
}
