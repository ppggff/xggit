package app

// Cross-feature coordination. Stage the stores and mounted views required by a panel
// transition.

import (
	"fmt"
	"slices"
	"xggit/internal/feature/panels"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
	"xggit/internal/operation"
	"xggit/internal/preferences"
	"xggit/internal/selfupdate"
)

// Opening a panel prepares its owned draft and its accompanying dismissals as
// one application publication. No opener calls another command or old dispatcher.
type panelOpenIntent struct {
	operationStore              *operation.Store
	panel, key, settingsSection string
	close                       []string
	before                      *feature.PanelSummary
	after                       feature.PanelSummary
	form                        *auxiliaryIntent
	settings                    *preferences.Values // for a form that starts anew
	ssh                         connections.Form
	manager                     *selfupdate.Manager
	transaction                 selfupdate.Transaction
	loadTransaction             bool
	catalogClose                *catalog.Change
}

func (a *App) observedPanel(name string) feature.PanelSummary {
	p, _ := a.panelAux(name)
	return *p
}
func (a *App) diagnosticJobs() panels.DiagnosticJobs {
	task, follow := a.logs.Slots()
	return panels.DiagnosticJobs{Read: task.Seq, Live: follow.Seq, Reading: task.Busy, Following: follow.Busy}
}
func (a *App) commandSite() panels.CommandSite {
	return panels.CommandSite{FromPanel: a.catalog.Stoppable(), Focus: a.versions.State.SeeksQuery(), Open: a.versions.State.Open(), Loaded: a.versions.State.Loaded()}
}
func (a *App) panelOpenKey(v *panelOpenIntent) string {
	var store string
	if v.operationStore != nil {
		store = fmt.Sprintf("%p", v.operationStore)
	}
	observation := panels.OpenContext{
		Panel: a.observedPanel, Diagnostic: a.diagnosticJobs,
		Settings: func() (string, string) { return a.settings.State.Key(a.tr), cmdkernel.Key(a.prefs) },
		SSH:      func() string { return cmdkernel.Key(a.connections.State.Form()) },
		Commands: func() (uint64, panels.CommandSite, string) {
			var source string
			if s := a.current(); s != nil && s.repo != nil {
				source = fmt.Sprintf("%p:%d:%s", s, s.commandEpoch, cmdkernel.Key(a.liveOpenPageGuard(s, s.current())))
			}
			return a.commandPanel.Revision(), a.commandSite(), source
		},
		Updates: func() string { return a.updates.OpeningKey() },
	}
	return observation.Key(v.panel, v.close, store, a.actions == v.operationStore)
}

type panelsHost struct{ featureHost }

func (h panelsHost) Checking() (program, settings bool) {
	return h.a.connections.VerifiesProgram(), h.a.connections.VerifiesSettings()
}
func (h panelsHost) Open(plan panels.Opening) (feature.Intent[panels.Host], error) {
	a := h.a
	v := &panelOpenIntent{panel: plan.Panel(), settingsSection: plan.Section(), close: plan.Dismiss()}
	if plan.FillSettings(a.settings.State.Open()) {
		values := a.prefs.Values
		v.settings = &values
	}
	switch v.panel {
	case "ssh":
		v.ssh = a.connections.State.Prepared()
	case "updates":
		v.manager = a.updates.Manager()
		v.transaction, v.loadTransaction = a.updates.Opening()
	}
	if source := plan.Diagnostic(); source != "" {
		if reason := a.logs.Unavailable(a.logsHost(), source); reason != "" {
			return nil, fmt.Errorf("%s", reason)
		}
	}
	change, err := a.finishPanelOpen(v)
	if err != nil {
		return nil, err
	}
	return coordinateAuxiliary[panels.Host](a, change), nil
}
func (h panelsHost) Close(args panels.CloseRequest) (feature.Intent[panels.Host], error) {
	v, err := h.a.resolvePanelClose(args)
	if err != nil {
		return nil, err
	}
	return coordinateAuxiliary[panels.Host](h.a, v), nil
}
func (a *App) finishPanelOpen(v *panelOpenIntent) (*auxiliaryIntent, error) {
	v.before, _ = a.panelAux(v.panel)
	opening := panels.OpenState{Panel: v.panel, Section: v.settingsSection}
	if v.settings != nil {
		opening.SettingsKey = a.settings.State.Filled(*v.settings, a.tr).Key(a.tr)
	}
	if v.panel == "ssh" {
		opening.SSHKey = cmdkernel.Key(v.ssh)
	}
	if v.form != nil {
		opening.Form = feature.PanelFact.In(v.form.after)
	}
	v.after = opening.Shown(*v.before)
	v.key = a.panelOpenKey(v)
	for _, panel := range v.close {
		if panel == "catalog" {
			closing, err := catalog.Close(a.catalogHost(), "")
			if err != nil {
				return nil, err
			}
			v.catalogClose = closing
		}
	}
	return &auxiliaryIntent{before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(v.before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v.after)}}, panelOpen: v}, nil
}

func (a *App) applyPanelOpen(e *cmdexec.Execution, v *panelOpenIntent) error {
	valid := func() bool { return !a.closing && e.Kernel.Running() && v.key == a.panelOpenKey(v) }
	if !valid() {
		return fmt.Errorf("面板目标或草稿已变化，请重新选择")
	}
	for _, panel := range v.close {
		if panel == "catalog" {
			if v.catalogClose == nil {
				return fmt.Errorf("缺少目录关闭合同")
			}
			if !v.catalogClose.Valid(a.catalogHost()) {
				return fmt.Errorf("目录关闭目标已变化，请重新选择")
			}
		}
	}
	if v.loadTransaction {
		t, err := v.manager.Load()
		if err != nil {
			return fmt.Errorf("更新恢复记录无法读取：%w", err)
		}
		v.transaction = t
		v.after.Key = cmdkernel.Key(t)
	}
	if !valid() {
		return fmt.Errorf("面板目标或草稿已变化，请重新选择")
	}
	publication := panels.OpenEffects{Before: *v.before, After: v.after}
	if v.catalogClose != nil {
		summary := v.catalogClose.Result()
		publication.Catalog = &summary
		publication.StopCatalog = v.catalogClose.Stops()
		publication.Generation = a.catalog.Slot().Seq
	}
	if slices.Contains(v.close, "diagnostics") {
		publication.Diagnostics = a.diagnosticJobs()
	}
	if v.panel == "commands" {
		publication.Site = a.commandSite()
	}
	if v.form != nil {
		publication.Form = &cmdkernel.Effect{Kind: "command.form.applied", Before: v.form.before, After: v.form.after}
		publication.ApplyForm = v.form.changed
	}
	plan := publication.Publication(v.close, a.observedPanel)
	if len(plan.Effects) != 0 {
		if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, plan.Effects, func() cmdkernel.StateToken {
			for _, panel := range v.close {
				switch panel {
				case "operations":
					a.setOperationsWindow(false, a.operations.State.Session()+1)
				case "commands", "command-library":
					a.yieldCommandWindow(panel)
				case "catalog":
					v.catalogClose.Install(a.catalogHost())
				case "activity":
					if s := a.activity.State; s.Open() {
						a.setActivityWindow(false, s.Session()+1)
					}
				case "diagnostics":
					a.logs.Close()
				}
			}
			switch v.panel {
			case "commands":
				if plan.InstallForm {
					v.form.swap()
				}
				a.showCommandPanel(v.after.Session)
				if plan.FocusVersions {
					a.deferVersionFocus()
				}
			case "settings":
				a.showSettingsWindow(v.settings, v.after.SettingsSession)
				a.management = a.management.Show(v.settingsSection)
			case "ssh":
				a.setSSHWindow(v.ssh, v.after.Session)
			case "operations":
				a.setOperationsWindow(true, v.after.Session)
			case "updates":
				a.showUpdateWindow(v.transaction, v.after.Session)
			case "about":
				a.setAboutWindow(true, v.after.Session)
			}
			return a.uiStateToken()
		}); err != nil {
			return err
		}
	}
	// Release only jobs owned by the dismissed layer, outside the atomic swap.
	if v.catalogClose != nil {
		v.catalogClose.Settle(a.catalogHost())
	}
	if plan.StopDiagnostics {
		a.logs.StopReading()
	}
	if v.panel == "commands" {
		if id := a.commandPanel.ID(); commandFormFor(id).previewState {
			state := a.UIState()
			a.setCommandPanelResult(cmdexec.Result{Version: UICommandSchema, CommandID: id, Status: "completed", BeforeToken: state.Token, AfterToken: state.Token, OriginContext: commandOrigin(state), Data: state})
		}
	}
	if plan.RefreshOperations {
		a.operations.Refresh(a.operationsHost())
	}
	return nil
}
