package app

// Cross-feature coordination. Bind palette submissions and sequence results to the captured
// target and execution.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/sequence"
)

func (a *App) selectPanelCommand(id string) {
	// Defaults may inspect the active command as well as the foreground page.
	p := &a.commandPanel
	p.State = p.WithForm(id, p.Values())
	p.State = p.Select(id, a.commandFormDefaults(id))
	a.bindPanelPage()
}

func (a *App) executePanelRequest(req UICommandRequest) {
	d, ok := findCommand(req.ID)
	if ok {
		args, err := parseCommandArguments(d, req.Arguments)
		if err == nil && args.Page != "" && d.target.TracksAddress(args) {
			_, p, e := a.commandOwnerPage(args.Address(), func(p *page) bool { return p != nil })
			if e != nil || !a.commandPanel.MatchesPage(p.commandInstance) {
				a.setCommandPanelResult(cmdexec.Result{Version: UICommandSchema, CommandID: req.ID, Status: "rejected", Error: &cmdkernel.Error{Code: "invalid_target", Message: "原页面已关闭或重建，请重新选择命令目标"}})
				return
			}
		}
	}
	if d.target.IntentKey != "" {
		req = req.asUserIntent()
	}
	result := a.ExecuteUICommand(req)
	// A successful presentation-only request retains its current document.
	if !d.form.keepOutput || result.Error != nil {
		a.setCommandPanelResult(result)
	}
}

func (a *App) commandFormDisabled(d UICommandSpec) string {
	if sequence.UserCommand(d.ID) {
		return a.sequenceDisabled(d.ID)
	}
	definition, ok := findCommand(d.ID)
	access := palette.FormAccess[commandInput]{
		Known: ok, PageForm: definition.pageForm, Foreground: definition.admission == feature.AdmitForeground,
		Restarting: func() bool { return a.restarts.Pending() },
		Decode:     func() (commandInput, error) { return parseCommandArguments(definition, a.panelCommandArguments(d)) },
		NeedsPage: func(args commandInput) bool {
			return definition.target.UsesPage(args) || args.Page != "" && definition.target.TracksAddress(args)
		},
		Page: func(args commandInput) (uint64, func() string, error) {
			owner, p, err := a.commandOwnerPage(args.Address(), func(p *page) bool { return p != nil })
			if err != nil {
				return 0, nil, err
			}
			return p.commandInstance, func() string {
				return a.availabilityFor(owner, p, args).reason(definition.summary())
			}, nil
		},
		Repository: func(args commandInput) (string, error) {
			target, err := a.commandTarget(definition.repository, args)
			if err != nil {
				return "", err
			}
			return target.reason(definition.summary()), nil
		},
		Current: func(draft bool) string {
			if draft {
				return a.commandDisabledWith(definition, commandInput{DomainRaw: a.panelCommandArguments(d)})
			}
			return a.commandDisabled(definition)
		},
	}
	return access.Disabled(a.commandPanel.State, a.tr)
}

func (a *App) commandResultCaption(result cmdexec.Result) string {
	d, known := findCommand(result.CommandID)
	return sequence.ResultCaption(result, d.Title, known, d.form.replay, a.tr)
}
func registeredStepTitle(id string) (string, bool) { d, ok := findCommand(id); return d.Title, ok }

// Candidate projection uses the same explicit page as command execution.
func (a *App) panelOwnerContext() *session {
	return a.panelOwners().Context(a.commandPanel.State, commandTargetPolicy(a.commandPanel.ID()), func(key, id string) *session {
		s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: key, Page: id}, func(p *page) bool { return p != nil })
		if err != nil {
			return nil
		}
		view := sidebarContext(s, p)
		return &view
	})
}
func (a *App) panelOwners() palette.Owners[*session] {
	return palette.Owners[*session]{Count: a.sessions.Len(), At: a.sessions.At, Matches: a.catalogSessionMatches}
}

func (a *App) bindPanelPage() {
	a.commandPanel.State = a.commandPanel.WithPageTarget(0)
	id := a.commandPanel.Value("page")
	if id == "" {
		return
	}
	s, p, err := a.commandOwnerPage(cmdexec.Address{Page: id, Repository: a.commandPanel.Value("repository")}, func(p *page) bool { return p != nil })
	if err == nil {
		a.historyOwnerGuard(s, p)
		a.commandPanel.State = a.commandPanel.WithPageTarget(p.commandInstance)
	}
}

// Form candidates follow its chosen owner, including a background repository.
func (a *App) preferencePanelOwner() *session {
	return a.panelOwners().Preference(a.commandPanel.State, commandTargetPolicy(a.commandPanel.ID()).Page == feature.BoundPage, a.current, a.panelOwnerContext)
}
