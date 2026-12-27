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

func (a *App) panelOpenKey(v *panelOpenIntent) string {
	panels := []feature.PanelSummary{}
	for _, name := range append([]string{v.panel}, v.close...) {
		p, _ := a.panelAux(name)
		panels = append(panels, *p)
	}
	key := struct {
		Panels                           []feature.PanelSummary
		Draft, Defaults, Source, Catalog string
		Revision                         uint64
		DiagnosticJobs                   string
	}{Panels: panels}
	for _, name := range v.close {
		if name == "diagnostics" {
			task, follow := a.logs.Slots()
			key.DiagnosticJobs = cmdkernel.Key(struct {
				Read, Live         uint64
				Reading, Following bool
			}{task.Seq, follow.Seq, task.Busy, follow.Busy})
		}
	}
	switch v.panel {
	case "settings":
		key.Draft = a.settings.State.Key(a.tr)
		key.Defaults = cmdkernel.Key(a.prefs)
	case "ssh":
		key.Draft = cmdkernel.Key(a.connections.State.Form())
	case "commands":
		key.Revision = a.commandPanel.Revision()
		key.Catalog = cmdkernel.Key(struct {
			FromPanel, Focus, Open, Loaded bool
		}{a.catalog.Stoppable(), a.versions.State.SeeksQuery(), a.versions.State.Open(), a.versions.State.Loaded()})
		if s := a.current(); s != nil && s.repo != nil {
			key.Source = fmt.Sprintf("%p:%d:%s", s, s.commandEpoch, cmdkernel.Key(a.liveOpenPageGuard(s, s.current())))
		}
	case "updates":
		key.Defaults = cmdkernel.Key(struct {
			Manager          string
			Transaction      selfupdate.Transaction
			Seq              uint64
			Busy, Installing bool
		}{fmt.Sprintf("%p", a.updates.Manager()), a.updates.State.Transaction(), a.updates.Task().Seq, a.updates.Task().Busy, a.updates.State.Installing()})
	}
	if v.operationStore != nil {
		key.Catalog += fmt.Sprintf(":operation-store:%p:%t", v.operationStore, a.actions == v.operationStore)
	}
	return cmdkernel.Key(key)
}

type panelsHost struct{ featureHost }

func (h panelsHost) Checking() (program, settings bool) {
	return h.a.connections.VerifiesProgram(), h.a.connections.VerifiesSettings()
}
func (h panelsHost) Open(plan panels.Opening) (feature.Intent[panels.Host], error) {
	a := h.a
	v := &panelOpenIntent{panel: plan.Panel(), settingsSection: plan.Section(), close: plan.Dismiss()}
	switch v.panel {
	case "settings":
		if !a.settings.State.Open() {
			values := a.prefs.Values
			v.settings = &values
		}
	case "ssh":
		v.ssh = a.connections.State.Prepared()
	case "updates":
		v.manager, v.transaction = a.updates.Manager(), a.updates.State.Transaction()
		// A live download owns its transaction. Opening only observes it.
		v.loadTransaction = v.manager != nil && !a.updates.Task().Busy && !a.updates.State.Installing()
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
	effects := []cmdkernel.Effect{}
	if v.catalogClose != nil && v.catalogClose.Stops() {
		effects = append(effects, panels.RequestCancellation("catalog", a.catalog.Slot().Seq))
	}
	for _, panel := range v.close {
		if panel == "diagnostics" {
			task, follow := a.logs.Slots()
			if task.Busy {
				effects = append(effects, panels.RequestCancellation("diagnostic-read", task.Seq))
			}
			if follow.Busy {
				effects = append(effects, panels.RequestCancellation("diagnostic-follow", follow.Seq))
			}
		}
	}
	if v.panel == "commands" && a.versions.State.Open() && a.versions.State.Loaded() && !a.versions.State.SeeksQuery() {
		effects = append(effects, panels.DeferVersionFocus())
	}
	if v.form != nil && v.form.changed {
		effects = append(effects, cmdkernel.Effect{Kind: "command.form.applied", Before: v.form.before, After: v.form.after})
	}
	before := *v.before
	if v.form != nil {
		before = *feature.PanelFact.In(v.form.after)
	}
	if effect, changed := panels.Show(before, v.after); changed {
		effects = append(effects, effect)
	}
	for _, panel := range v.close {
		current, _ := a.panelAux(panel)
		var replacement *feature.PanelSummary
		if panel == "catalog" && v.catalogClose != nil {
			summary := v.catalogClose.Result()
			replacement = &summary
		}
		if effect, changed := panels.Yield(*current, replacement); changed {
			effects = append(effects, effect)
		}
	}
	if len(effects) != 0 {
		if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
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
				if v.form != nil && v.form.changed {
					v.form.swap()
				}
				a.showCommandPanel(v.after.Session)
				if a.versions.State.Open() && a.versions.State.Loaded() {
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
	if slices.Contains(v.close, "diagnostics") {
		a.logs.StopReading()
	}
	if v.panel == "commands" {
		if id := a.commandPanel.ID(); commandFormFor(id).previewState {
			state := a.UIState()
			a.setCommandPanelResult(cmdexec.Result{Version: UICommandSchema, CommandID: id, Status: "completed", BeforeToken: state.Token, AfterToken: state.Token, OriginContext: commandOrigin(state), Data: state})
		}
	}
	if v.panel == "operations" {
		a.operations.Refresh(a.operationsHost())
	}
	return nil
}
