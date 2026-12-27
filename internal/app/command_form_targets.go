package app

// Registration. Bind target requirements, direct launch and sequence eligibility.

import (
	"xggit/internal/feature/clipboard"
	"xggit/internal/feature/history"
	"xggit/internal/feature/sequence"
)

func registerTargets(forms commandForms) {
	forms.register(func(f *commandForm) { f.opensNavigator, f.closesCommands = true, true }, "navigation.open")
	forms.register(func(f *commandForm) { f.closesCommands = true }, "commands.library.open", "commands.definition.new", "commands.definition.edit")
	forms.register(func(f *commandForm) { f.cancelPage = true }, "page.cancel")
	forms.register(func(f *commandForm) { f.rebuildOnly = true }, "history.columns", "layout.resize", "layout.reset", "editor.configure", "layout.panel", "search.input", "history.background", "history.find", "page.top")
	forms.register(func(f *commandForm) { f.previewState = true }, "ui.state")
	forms.register(func(f *commandForm) { f.navigatorDirect = true }, "commands.open", "settings.open", "commands.library.open", "page.cancel", "repo.close", "page.close", "page.refresh", "page.query.retry")
	forms.register(func(f *commandForm) { f.keepOutput = true }, "commands.output")
	forms.register(func(f *commandForm) { f.replay = sequence.Undo }, "history.undo")
	forms.register(func(f *commandForm) { f.replay = sequence.Redo }, "history.redo")
	forms.register(func(f *commandForm) { f.page = func(string, string, string) bool { return false } }, "navigation.back", "navigation.forward", "history.main", "worktree.activate", "navigation.recent.open")
	forms.register(func(f *commandForm) {
		f.explicitContext = true
		f.page = func(panel, _, _ string) bool { return panel != "" && panel != "sidebar" }
	}, "layout.panel")
	forms.register(func(f *commandForm) { f.explicitContext = true }, "editor.configure")
	forms.register(func(f *commandForm) { f.page = func(_, scope, _ string) bool { return scope == "page" } }, "editor.configure", "reader.control")
	forms.register(func(f *commandForm) {
		f.explicitContext = true
		f.page = clipboard.NeedsPage
	}, "clipboard.copy")
	forms.register(func(f *commandForm) { f.page = func(string, string, string) bool { return true } }, "tree.expand", "history.select", "history.locate", "tag.open", "history.scope", "workspace.open", "sidebar.configure", "sidebar.navigate", "message.open")
	// Environment and lifetime coordinators do not participate in a sequence.
	forms.register(func(f *commandForm) { f.standalone = true }, "history.undo", "history.redo", "app.restart", "repo.open", "repo.ssh.open", "catalog.activate", "worktree.activate", "navigation.recent.open", "commands.sequence.cancel", "updates.check", "updates.install", "updates.cancel", "updates.recovery.reveal")
	forms.register(func(f *commandForm) { f.reversible = true }, "favorite.set", "history.search", "history.scope", "history.filters.clear", "history.filter.add", "history.condition.remove", "page.close")
	forms.register(func(f *commandForm) { f.checkGroup = history.CheckReversibleSearch }, "history.search")
	forms.register(func(f *commandForm) { f.direct = true }, "navigation.files.open")
	forms.register(func(f *commandForm) { f.hideVersion = true; f.hideTask = true }, "updates.cancel")
	forms.register(func(f *commandForm) { f.hideVersion = true }, "history.undo", "history.redo", "app.restart", "updates.recovery.reveal", "updates.install", "updates.check", "diagnostics.open", "theme.filter", "theme.role.select", "theme.role.move", "theme.group", "theme.editor", "theme.duplicate", "theme.edit", "theme.draft", "theme.preview", "theme.save", "theme.cancel", "theme.reset", "theme.select", "theme.apply", "theme.delete", "theme.import", "theme.export", "diagnostics.close", "diagnostics.refresh", "diagnostics.cancel", "diagnostics.filter", "diagnostics.filters.clear", "diagnostics.follow", "diagnostics.select", "diagnostics.task", "diagnostics.detail.close", "diagnostics.section", "diagnostics.wrap", "diagnostics.find", "diagnostics.find.move", "diagnostics.find.close", "diagnostics.copy", "diagnostics.export", "diagnostics.clean", "diagnostics.settings", "diagnostics.operations", "navigation.files.open", "navigation.files.configure", "navigation.files.load", "navigation.files.filter", "navigation.files.select", "navigation.files.activate", "navigation.files.cancel", "navigation.files.close")
}
