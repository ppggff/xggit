// Cross-feature coordination. Bind palette submissions and sequence results to the captured target and execution.
package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/sequence"
)

func (a *App) selectPanelCommand(id string) {
	// Defaults may inspect the active command as well as the foreground page.
	p := &a.commands.panel
	p.State = p.WithForm(id, p.Values())
	p.State = p.Select(id, a.commandFormDefaults(id))
	a.bindPanelPage()
}

func (a *App) executePanelRequest(req UICommandRequest) {
	d, ok := findCommand(req.ID)
	if ok {
		args, err := parseCommandArguments(d, req.Arguments)
		if err == nil && commandNeedsPage(d, args) && a.commands.panel.PageTarget() != 0 {
			_, p, e := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
			if e != nil || p.commandInstance != a.commands.panel.PageTarget() {
				a.setCommandPanelResult(cmdexec.Result{Version: UICommandSchema, CommandID: req.ID, Status: "rejected", Error: &cmdkernel.Error{Code: "invalid_target", Message: "原页面已关闭或重建，请重新选择命令目标"}})
				return
			}
		}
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
	if !ok {
		return a.tr("所选命令已不可用")
	}
	useDraft := featureOwned(d.ID) && !definition.pageForm
	named := a.commands.panel.Value("page") != "" || useDraft && a.commands.panel.Value("repository") != ""
	if definition.admission != feature.AdmitForeground && named && !a.restarts.Pending() {
		args, err := parseCommandArguments(definition, a.panelCommandArguments(d))
		if err != nil {
			return a.tr(err.Error())
		}
		if commandNeedsPage(definition, args) {
			owner, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
			if err != nil {
				return a.tr(err.Error())
			}
			if target := a.commands.panel.PageTarget(); target != 0 && p.commandInstance != target {
				return a.tr("原页面已关闭或重建，请重新选择命令目标")
			}
			return (availabilityContext{App: a, owner: owner, page: p, args: args}).reason(definition)
		}
		if useDraft {
			target, err := a.commandTarget(definition.repository, args)
			if err != nil {
				return a.tr(err.Error())
			}
			return target.reason(definition)
		}
	}
	if useDraft {
		return a.commandDisabledWith(definition, cmdexec.Args{DomainRaw: a.panelCommandArguments(d)})
	}
	return a.commandDisabled(definition)
}

func (a *App) commandResultCaption(result cmdexec.Result) string {
	name := result.CommandID
	d, known := findCommand(result.CommandID)
	if known {
		name = a.tr(d.Title)
	}
	if run, ok := result.Data.(UISequenceRun); ok {
		if label := d.form.sequenceLabel; label != "" {
			name = a.tr(label) + " · " + run.Name
		} else if sequence.UserCommand(result.CommandID) {
			name = run.Name
		}
	}
	status := sequence.StatusLabel(result.Status)
	if result.Status == "rejected" {
		status = "未执行"
	}
	if status == "" {
		status = result.Status
	}
	return name + " · " + a.tr(status)
}

func (a *App) sequenceCurrentStep(run UISequenceRun) string {
	return run.CurrentStep(func(id string) (string, bool) { d, ok := findCommand(id); return d.Title, ok }, a.tr)
}

// Candidate projection uses the same explicit page as command execution.
func (a *App) panelOwnerContext() *session {
	v := a.commands.panel.Values()
	if v["page"] != "" {
		s, p, err := a.commandOwnerPage(cmdexec.Args{Page: v["page"], Repository: v["repository"]}, func(p *page) bool { return p != nil })
		if err != nil {
			return nil
		}
		view := sidebarContext(s, p)
		return &view
	}
	if d, ok := findCommand(a.commands.panel.ID()); ok && commandNeedsPage(d, cmdexec.Args{Scope: v["scope"]}) {
		return nil
	}
	for _, s := range a.sessions.All() {
		if a.catalogSessionMatches(s, v["repository"]) {
			return s
		}
	}
	return nil
}

func (a *App) bindPanelPage() {
	a.commands.panel.State = a.commands.panel.WithPageTarget(0)
	id := a.commands.panel.Value("page")
	if id == "" {
		return
	}
	s, p, err := a.commandOwnerPage(cmdexec.Args{Page: id, Repository: a.commands.panel.Value("repository")}, func(p *page) bool { return p != nil })
	if err == nil {
		a.historyOwnerGuard(s, p)
		a.commands.panel.State = a.commands.panel.WithPageTarget(p.commandInstance)
	}
}

// Form candidates follow its chosen owner, including a background repository.
func (a *App) preferencePanelOwner() *session {
	if commandFormFor(a.commands.panel.ID()).preferPage {
		return a.panelOwnerContext()
	}
	key := a.commands.panel.Value("repository")
	if key == "" {
		return a.current()
	}
	var owner *session
	for _, s := range a.sessions.All() {
		if a.catalogSessionMatches(s, key) {
			if owner != nil {
				return nil
			}
			owner = s
		}
	}
	return owner
}
