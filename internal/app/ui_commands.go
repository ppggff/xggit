package app

// Registration. List each built-in once in its public order and attach its page and form
// requirements.

import (
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/feature/navigator"
)

type commandDefinition struct {
	navigationWords string
	form            commandForm
	handler         commandHandler
	formalRoute     commandRoute
	contract        commandContract
	admission       feature.Admission
	undo            commandUndo
	UICommandSpec
	repository, page, async, pageForm bool
	action                            string
	argumentLimit                     int
}

// Bind the order to one installation. Schema adjustments for the form must
// not modify the feature's original parameters or a sibling command.
func buildCommandDefinitions(features []registeredFeature) []commandDefinition {
	byID := make(map[string]commandDefinition)
	for _, f := range features {
		for _, c := range f.commands {
			if _, exists := byID[c.ID]; exists {
				panic("duplicate feature command: " + c.ID)
			}
			byID[c.ID] = c.command()
		}
	}
	order := []string{
		"markdown.diagram",
		"layout.resize", "layout.reset",
		"reader.control",
		"automation.configure", "automation.report", "automation.context", "automation.status",
		"commands.sequence.cancel", "commands.sequence.result",
		"history.select", "history.graph.spacing",
		"interface.zoom",
		"history.columns",
		"files.columns",
		"blame.columns",
		"search.columns",
		"commands.library.open", "commands.library.filter", "commands.library.select",
		"settings.edit",
		"navigation.open", "navigation.input", "navigation.select",
		"commands.form",
		"panel.close",
		"notification.history",
		"message.open",
		"results.export",
		"artifact.export",
		"clipboard.copy",
		"favorite.set", "favorite.move",
		"search.record.manage",
		"sidebar.configure",
		"history.fold",
		"activity.panel", "activity.configure",
		"ui.state", "ui.commands", "ui.result",
		"sidebar.navigate",
		"ui.show",
		"todo.item.open",
		"ui.mark.set", "ui.mark.clear", "ui.focus",
		"commands.output",
		"toolbar.configure",
		"commands.open",
		"repo.ssh.dialog", "repo.ssh.help", "repo.ssh.probe", "repo.ssh.open", "repo.open", "repo.browse",
		"repo.draft", "repo.close", "repo.activate",
		"page.activate", "page.close",
		"task.cancel",
		"worktree.activate",
		"history.latest", "history.locate", "history.search", "history.background", "history.find",
		"code.search",
		"page.top",
		"history.filter.add", "history.filters.clear", "history.scope", "history.order", "history.load",
		"comparison.inspect", "comparison.swap",
		"history.condition.remove",
		"comparison.configure",
		"history.main",
		"workspace.open",
		"page.refresh", "page.query.retry", "page.cancel",
		"navigation.back", "navigation.forward", "navigation.recent.open",
		"file.history", "file.blame",
		"blame.select", "blame.move", "blame.open",
		"search.select", "search.navigate", "search.open",
		"layout.detail",
		"detail.mode",
		"file.side", "file.view", "file.select",
		"files.filter", "files.scope", "files.sort", "files.layout",
		"tag.open",
		"diff.context", "diff.expand",
		"editor.configure",
		"layout.panel",
		"search.input",
		"image.zoom",
		"markdown.toc",
		"diff.navigate",
		"file.history.configure", "file.load",
		"tree.retry", "tree.expand",
		"diagnostics.open",
		"operations.open",
		"git.probe", "git.configure",
		"theme.filter", "theme.role.select", "theme.role.move", "theme.group", "theme.editor",
		"theme.duplicate", "theme.edit", "theme.draft", "theme.preview", "theme.save", "theme.cancel",
		"theme.reset", "theme.select", "theme.apply", "theme.delete", "theme.import", "theme.export",
		"settings.apply", "settings.open",
		"app.updates",
		"updates.check",
		"app.about",
		"about.link",
		"updates.install", "updates.cancel", "updates.recovery.reveal",
		"app.restart",
		"history.undo", "history.redo",
		"todo.list", "todo.get",
		"thread.list", "thread.get",
		"todo.create", "todo.update", "todo.status", "todo.archive", "todo.restore",
		"todo.create-from-thread",
		"thread.create", "thread.resolve", "thread.reopen", "thread.delete",
		"comment.reply", "comment.edit", "comment.retract", "comment.restore",
		"collaboration.draft", "collaboration.draft.discard", "collaboration.view", "collaboration.client",
		"collaboration.management", "collaboration.grant", "collaboration.revoke",
		"catalog.open", "catalog.filter", "catalog.select", "catalog.draft", "catalog.add", "catalog.edit",
		"catalog.activate", "catalog.close", "catalog.remove", "catalog.restore", "catalog.section",
		"catalog.profile.select", "catalog.profile.draft",
		"repo.source.configure", "repo.source.select",
		"connection.probe", "connection.configure", "connection.remove",
		"execution.configure", "execution.remove",
		"diagnostics.close", "diagnostics.refresh", "diagnostics.cancel", "diagnostics.filter",
		"diagnostics.filters.clear", "diagnostics.follow", "diagnostics.select", "diagnostics.task",
		"diagnostics.detail.close", "diagnostics.section", "diagnostics.wrap", "diagnostics.find",
		"diagnostics.find.move", "diagnostics.find.close", "diagnostics.copy", "diagnostics.export",
		"diagnostics.clean", "diagnostics.settings", "diagnostics.operations",
		"content.find", "content.find.move", "content.find.close", "content.goto", "content.goto.apply",
		"content.goto.close",
		"navigation.files.open", "navigation.files.configure", "navigation.files.load",
		"navigation.files.filter", "navigation.files.select", "navigation.files.activate",
		"navigation.files.cancel", "navigation.files.close",
		"comment.locate",
		"todo.open",
		"history.related.open",
		"stash.open",
		"submodule.open",
		"comparison.pin",
		"artifact.open",
		"results.open",
		"identity.search",
		"search.replay",
		"operations.receipts", "operations.filter", "operations.select", "operations.clear",
		"operations.diagnostics",
		"commands.definition.new", "commands.definition.edit", "commands.definition.draft",
		"commands.definition.editor", "commands.definition.input", "commands.definition.step",
		"commands.definition.binding", "commands.definition.validate", "commands.definition.save",
		"commands.definition.discard", "commands.definition.archive",
	}
	out := make([]commandDefinition, 0, len(order))
	for _, id := range order {
		d, ok := byID[id]
		if !ok {
			panic("missing or repeated feature command: " + id)
		}
		delete(byID, id)
		d.Parameters = commandschema.CloneParameters(d.Parameters)
		d.navigationWords = navigator.CommandKeywords(d.ID, d.Title, localize("en", d.Title))
		out = append(out, d)
	}
	for id := range byID {
		panic("feature command missing from public order: " + id)
	}
	buildCommandForms().attach(out)
	for i := range out {
		d := &out[i]
		if d.form.explicitContext || !commandNeedsPage(*d, commandInput{}) {
			continue
		}
		d.page = true
		d.repository = true
		repoField := false
		for _, param := range d.Parameters {
			repoField = repoField || param.Name == "repository"
		}
		if !repoField {
			d.Parameters = append(d.Parameters, feature.Parameter{Name: "repository", Title: "仓库身份", Type: "string"})
		}
		found := false
		for j := range d.Parameters {
			if d.Parameters[j].Name == "page" {
				d.Parameters[j].Required = true
				found = true
			}
		}
		if !found {
			d.Parameters = append(d.Parameters, feature.Parameter{Name: "page", Title: "页面 ID", Type: "string", Required: true})
		}
	}
	return out
}
func commandAction(id string) string { d, _ := findCommand(id); return d.action }
