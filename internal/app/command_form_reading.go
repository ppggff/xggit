package app

// Registration. Declare history, search, file and transfer forms with their live field sources.

import (
	"maps"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/body"
	"xggit/internal/feature/clipboard"
	"xggit/internal/feature/files"
	"xggit/internal/feature/history"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
)

func historyForms(add addForm) {
	commitTarget := withFormPage(func(p *page, v map[string]string) { v["target"] = history.TargetDefault(p.timeline, p.CommitID()) })

	add("history.main", commandForm{page: palette.NoPage})
	add.share(commandForm{rebuildOnly: true}, "history.columns", "history.background")
	add("history.related.open", commandForm{initial: commitTarget})
	add("message.open", commandForm{page: palette.PageRequired, initial: commitTarget})
	add("history.load", commandForm{initial: fixedFields(map[string]string{"mode": "next"})})
	add("history.select", commandForm{
		page:    palette.PageRequired,
		visible: palette.When(palette.ByMode(history.SelectionField)),
		defaults: func(a *App, id string, v map[string]string) {
			p := a.formPage()
			if p == nil {
				history.SelectionDefaults(v, "", nil)
				return
			}
			history.SelectionDefaults(v, p.CommitID(), func() (string, string) { return historyProjectionToken(p), historySelectionToken(p) })
		},
	})
	add("history.locate", commandForm{
		page:    palette.PageRequired,
		initial: revisionInWorktree,
	})
	add("history.order", commandForm{
		initial: func(a *App, id string, v map[string]string) {
			var timeline history.State
			if s := a.current(); s != nil {
				timeline = s.current().timeline
			}
			v["sort"] = history.OrderDefault(timeline)
		},
	})
	add("history.scope", commandForm{
		page:       palette.PageRequired,
		reversible: true,
		visible:    palette.When(palette.ByMode(history.ScopeField)),
		normalize:  history.NormalizeScope,
		initial: func(a *App, id string, v map[string]string) {
			s := a.current()
			if s == nil {
				history.ScopeDefaults(v, "", nil)
				return
			}
			history.ScopeDefaults(v, s.repo.Branch, s.refs)
		},
		suggest: offer("target", ranked(func(a *App, out *palette.Suggestions) {
			if s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: a.commandPanel.Value("repository"), Page: a.commandPanel.Value("page")}, func(p *page) bool { return p != nil }); err == nil {
				history.SuggestScope(p.timeline, s.refs, out.One)
			}
		})),
	})
	add.share(commandForm{reversible: true}, "history.filter.add", "history.filters.clear")
	add("history.condition.remove", commandForm{
		reversible: true,
		initial:    fixedFields(map[string]string{"target": "all"}),
	})
	add("history.fold", commandForm{
		visible: palette.When(palette.ByMode(history.FoldField)),
		defaults: func(a *App, id string, v map[string]string) {
			p := a.formPage()
			history.FoldDefaults(v, p != nil && hasHistory(p), func() string { return historyProjectionToken(p) })
		},
		suggest: offer("target", ranked(func(a *App, out *palette.Suggestions) {
			if _, p, err := a.commandOwnerPage(cmdexec.Address{Repository: a.commandPanel.Value("repository"), Page: a.commandPanel.Value("page")}, func(p *page) bool { return p != nil && hasHistory(p) }); err == nil {
				p.timeline.SuggestFolds(out.Needle(), func() { out.ShowAll() }, out.Add)
			}
		})),
	})
	add("history.search", commandForm{
		reversible: true,
		checkGroup: history.CheckReversibleSearch,
		visible:    palette.When(history.SearchField),
		initial:    withFormPage(func(p *page, v map[string]string) { search.InitialKind(v, p.Kind()) }),
	})
	add("history.find", commandForm{rebuildOnly: true, visible: palette.When(history.FindField)})
	add("file.history.configure", commandForm{
		defaults: withFormPage(func(p *page, v map[string]string) { history.FileDefaults(v, p.OnlyFile(), p.timeline.Follow()) }),
	})
	add("identity.search", commandForm{
		initial: fixedFields(map[string]string{"mode": "new", "kind": "author", "query": "", "name": ""}),
	})
}

func searchForms(add addForm) {
	results := withFormPage(func(p *page, v map[string]string) { maps.Copy(v, p.search.FormValues()) })
	reveal := fixedFields(map[string]string{"reveal": "true"})
	savedSearches := ranked(func(a *App, out *palette.Suggestions) {
		if s := a.preferencePanelOwner(); s != nil {
			for _, v := range a.prefs.Searches[s.repo.Identity()] {
				out.Add(v.ID)
			}
		}
	})

	add("search.input", commandForm{
		rebuildOnly: true,
		visible:     search.InputField,
		defaults:    fillInOrder(results, fixedFields(map[string]string{"target": "text"})),
	})
	add("search.navigate", commandForm{
		defaults: fillInOrder(fixedFields(map[string]string{"direction": "next"}), results, reveal),
	})
	add("search.select", commandForm{
		visible: palette.When(func(field string, v map[string]string) bool { return search.AsksToSelect(field, v["mode"]) }),
		defaults: fillInOrder(results, reveal, func(a *App, id string, v map[string]string) {
			p := a.formPage()
			if p == nil {
				search.SelectionDefaults(v, pagekind.NoList, nil)
				return
			}
			search.SelectionDefaults(v, p.Kind().Traits().List, func() (string, string) { return resultProjectionToken(p), resultSelectionToken(p) })
		}),
	})
	add.share(commandForm{defaults: results}, "search.columns", "search.open")
	add("search.replay", commandForm{defaults: results, suggest: offer("target", savedSearches)})
	add("search.record.manage", commandForm{
		visible: palette.When(search.Asks),
		defaults: fillInOrder(results, func(a *App, id string, v map[string]string) {
			var records []search.Record
			if s := a.current(); s != nil {
				records = a.prefs.Searches[s.repo.Identity()]
			}
			search.RecordDefaults(v, records)
		}),
		suggest: offer("target", savedSearches),
	})
}

func fileForms(add addForm) {
	content := func(a *App, id string, v map[string]string) {
		a.contentPanelValues(v)
	}

	add.share(commandForm{
		initial: func(a *App, id string, v map[string]string) {
			var shown *files.Page
			if s := a.current(); s != nil && s.current() != nil {
				list := a.filesPage(s.current())
				shown = &list
			}
			maps.Copy(v, files.Defaults(id, shown))
		},
	},
		"files.filter", "files.scope", "files.sort",
		"files.layout",
	)
	add("detail.mode", commandForm{defaults: fixedFields(map[string]string{"mode": "tree"})})
	add("file.side", commandForm{
		defaults: func(a *App, id string, v map[string]string) {
			scope := ""
			if p := a.formPage(); p != nil {
				scope = p.Scope()
			}
			v["side"] = pages.SideDefault(scope)
		},
	})
	add("file.view", commandForm{defaults: fixedFields(map[string]string{"mode": "source"})})
	add("file.history", commandForm{initial: fileDefaults(true)})
	add("file.blame", commandForm{initial: fileDefaults(false)})
	add.share(commandForm{
		defaults: func(a *App, id string, v map[string]string) {
			shown := blame.New()
			if s := a.current(); s != nil && s.current() != nil {
				shown = s.current().blame
			}
			maps.Copy(v, shown.FormValues(id))
		},
	},
		"blame.columns", "blame.select", "blame.move",
		"blame.open",
	)
	add("diff.navigate", commandForm{defaults: fixedFields(map[string]string{"direction": "next"})})
	add.share(commandForm{defaults: content},
		"content.find", "content.find.move", "content.find.close",
		"content.goto.apply", "content.goto.close",
	)
	add("content.goto", commandForm{includeEmpty: palette.KeepEmpty, defaults: content})
	add("image.zoom", commandForm{
		visible:  palette.When(body.ZoomField),
		defaults: fixedFields(map[string]string{"direction": "reset", "value": "1"}),
	})
	add("markdown.toc", commandForm{
		defaults: withFormPage(func(p *page, v map[string]string) {
			if outline := p.fileBody.Outline(); outline != nil {
				v["query"], v["target"] = outline.Filter(), ""
			}
		}),
	})
	add("artifact.open", commandForm{initial: fixedFields(map[string]string{"kind": "diff"})})
	add("reader.control", commandForm{page: palette.PageScope, subject: func(p commandInput) commandSubject {
		if p.Scope == "command-output" {
			return outputSubject
		}
		return noSubject
	}})
}

func transferForms(add addForm) {
	var choices palette.Offer[fieldProvider]
	choices = choices.For("target", (*App).clipboardSuggestions).For("revision", (*App).clipboardSuggestions)
	// Export-only version fields deliberately suppress general suggestions.
	noChoices := func(*App, string, string) []string { return nil }
	exportFields := offer("revision", noChoices).For("projectionToken", noChoices).For("selectionToken", noChoices)

	add("clipboard.copy", commandForm{
		explicitContext: true,
		page:            clipboard.NeedsPage,
		visible:         palette.When(clipboard.FormField),
		adjust:          clipboard.AdjustFields,
		subject: func(p commandInput) commandSubject {
			switch clipboard.Describe(p.Kind).Source {
			case clipboard.UsageReport:
				return reportSubject
			case clipboard.Notification:
				return noticeTextSubject
			case clipboard.CommandResult:
				return outputSubject
			case clipboard.Operation:
				return operationSubject
			}
			return noSubject
		},
		initial: func(a *App, id string, v map[string]string) {
			v["scope"], v["kind"], v["revision"] = "page", "hash", ""
			if s := a.current(); s != nil && s.current() != nil {
				v["target"] = s.current().CommitID()
			}
		},
		suggest: fieldOffer(choices),
	})
	add("results.export", commandForm{
		initial: fixedFields(map[string]string{"mode": "all", "format": "csv", "projectionToken": "", "selectionToken": ""}),
		suggest: exportFields,
	})
	add("artifact.export", commandForm{
		initial: fixedFields(map[string]string{"revision": ""}),
		suggest: exportFields,
	})
}
