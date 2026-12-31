package app

// Registration. Declare command, window, theme and diagnostic forms with their live field sources.

import (
	"maps"
	"strconv"

	"xggit/internal/feature"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/presentation"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/theme"
)

func panelForms(add addForm) {
	// The installer already verified the complete public order. This field
	// needs only its IDs, not a second traversal of every command summary.
	commands := func(*App, string, string) []string { return feature.PublicOrder() }
	selected := func(a *App, id string, v map[string]string) { v["target"] = a.commandLibrary.Save().Selected }

	add("commands.open", commandForm{
		navigatorDirect: true,
		defaults:        fixedFields(map[string]string{"target": "", "fields": "[]"}),
		suggest:         offer("target", commands),
	})
	add("commands.form", commandForm{
		visible: palette.When(palette.FormField),
		initial: fixedFields(map[string]string{"mode": "select", "target": "ui.state", "fields": "[]", "projectionToken": ""}),
		suggest: offer("target", commands),
	})
	add("commands.output", commandForm{keepOutput: true, subject: outputSubject.fixed})
	add("commands.library.open", commandForm{
		closesCommands:  true,
		navigatorDirect: true,
		initial:         fillInOrder(selected, func(a *App, id string, v map[string]string) { palette.LibraryDefaults(v, a.commandLibrary, false) }),
	})
	add("commands.library.select", commandForm{initial: selected})
	add("commands.library.filter", commandForm{
		initial: func(a *App, id string, v map[string]string) { palette.LibraryDefaults(v, a.commandLibrary, true) },
	})
	add.share(commandForm{closesCommands: true}, "commands.definition.new", "commands.definition.edit")
	add("commands.sequence.cancel", commandForm{standalone: true, subject: sequenceSubject.fixed})
	add("settings.open", commandForm{navigatorDirect: true})
	add("settings.edit", commandForm{
		defaults: fixedFields(map[string]string{"fields": "[]", "projectionToken": ""}),
	})
	add("ui.focus", commandForm{defaults: fixedFields(map[string]string{"target": "history-search"})})
	add("ui.state", commandForm{previewState: true})
	add("panel.close", commandForm{
		initial: fixedFields(map[string]string{"panel": "commands"}),
		subject: func(p commandInput) commandSubject {
			switch p.Panel {
			case "notification":
				return noticeSubject
			case "export-notice":
				return exportSubject
			}
			return noSubject
		},
	})
	add("notification.history", commandForm{subject: historySubject.fixed})
	add("automation.report", commandForm{explicitContext: true, subject: func(p commandInput) commandSubject {
		if p.Kind == "clear" {
			return reportSubject
		}
		return noSubject
	}})
	add("editor.configure", commandForm{
		rebuildOnly:     true,
		explicitContext: true,
		page:            palette.PageScope,
		visible:         palette.When(presentation.EditorField),
		defaults: func(a *App, id string, v map[string]string) {
			presentation.EditorDefaults(v, a.prefs.Layout, a.prefs.Wrap, a.prefs.DiffContext)
		},
	})
	add("layout.detail", commandForm{
		defaults: withFormPage(func(p *page, v map[string]string) { v["expanded"] = strconv.FormatBool(!p.info.Focused()) }),
	})
	add("layout.panel", commandForm{rebuildOnly: true, explicitContext: true, page: presentation.PanelNeedsPage})
	add.share(commandForm{rebuildOnly: true}, "layout.resize", "layout.reset")
}

func themeForms(add addForm) {
	themeFields := func(useDraft bool) formDefaults {
		return func(a *App, _ string, v map[string]string) {
			theme.CommandDefaults(v, a.themes.State, a.prefs.Theme, useDraft)
		}
	}

	add.share(commandForm{hideVersion: true, defaults: themeFields(false)},
		"theme.filter", "theme.role.select", "theme.role.move",
		"theme.group", "theme.editor", "theme.duplicate",
		"theme.edit", "theme.preview", "theme.save",
		"theme.cancel", "theme.reset", "theme.select",
		"theme.apply", "theme.import",
	)
	add("theme.draft", commandForm{
		hideVersion: true,
		defaults:    fillInOrder(fixedFields(map[string]string{"fields": "[]", "projectionToken": ""}), themeFields(false)),
	})
	add.share(commandForm{hideVersion: true, defaults: themeFields(true)}, "theme.delete", "theme.export")
}

func operationForms(add addForm) {
	add("operations.filter", commandForm{
		defaults: func(a *App, id string, v map[string]string) { operations.FilterDefaults(v, a.operations.State) },
	})
	add("operations.select", commandForm{
		subject:  operationSubject.fixed,
		defaults: func(a *App, id string, v map[string]string) { operations.TargetDefaults(v, a.operations.State, true) },
	})
	add("operations.clear", commandForm{subject: operationSubject.fixed})
	add.share(commandForm{
		subject:  operationSubject.fixed,
		defaults: func(a *App, id string, v map[string]string) { operations.TargetDefaults(v, a.operations.State, false) },
	},
		"operations.diagnostics", "operations.receipts",
	)
	add("history.undo", commandForm{replay: sequence.Undo, standalone: true, hideVersion: true})
	add("history.redo", commandForm{replay: sequence.Redo, standalone: true, hideVersion: true})
	add.share(commandForm{standalone: true, hideVersion: true},
		"app.restart", "updates.check", "updates.install",
		"updates.recovery.reveal",
	)
	add("updates.cancel", commandForm{standalone: true, hideVersion: true, hideTask: true})
}

func diagnosticForms(add addForm) {
	values := func(a *App, id string, v map[string]string) {
		maps.Copy(v, a.logs.FormValues(a.logsHost(), id))
	}
	suggestions := func(string) (fieldProvider, bool) {
		return func(a *App, id, name string) palette.Candidates {
			return palette.Candidates{IDs: a.logs.Suggestions(id, name)}
		}, true
	}

	base := commandForm{hideVersion: true, defaults: values, suggest: suggestions}
	add.share(base,
		"diagnostics.open", "diagnostics.close", "diagnostics.refresh",
		"diagnostics.cancel", "diagnostics.filters.clear", "diagnostics.follow",
		"diagnostics.select", "diagnostics.task", "diagnostics.detail.close",
		"diagnostics.section", "diagnostics.wrap", "diagnostics.find",
		"diagnostics.find.move", "diagnostics.find.close", "diagnostics.copy",
		"diagnostics.export", "diagnostics.clean", "diagnostics.settings",
		"diagnostics.operations",
	)
	filter := base
	filter.includeEmpty = palette.KeepEmpty
	add("diagnostics.filter", filter)
}
