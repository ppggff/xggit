package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/operation"
	"xggit/internal/selfupdate"
	"xggit/internal/viewstate"
)

// Opening a panel prepares its owned draft and its accompanying dismissals as
// one application publication. No opener calls another command or old dispatcher.
type panelOpenIntent struct {
	operationStore                                     *operation.Store
	panel, key, settingsSection                        string
	close                                              []string
	before                                             *feature.PanelSummary
	after                                              feature.PanelSummary
	form                                               *auxiliaryIntent
	settings                                           *readingPrefs
	numbers                                            map[string]*viewstate.NumberInput
	ssh                                                sshOpenState
	manager                                            *selfupdate.Manager
	transaction                                        selfupdate.Transaction
	loadTransaction                                    bool
	cancelDiagnosticRead, cancelDiagnosticLive         bool
	catalogClose                                       *catalogPanelIntent
	diagnosticReadGeneration, diagnosticLiveGeneration uint64
}

func panelOpenCommand(id string) bool {
	switch id {
	case "commands.open", "repo.ssh.dialog", "settings.open", "operations.open", "app.updates", "app.about", "diagnostics.settings", "diagnostics.operations":
		return true
	}
	return false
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
			key.DiagnosticJobs = cmdkernel.Key(struct {
				Read, Live         uint64
				Reading, Following bool
			}{a.diagnostic.job.Seq, a.diagnostic.liveJob.Seq, a.diagnostic.job.Busy, a.diagnostic.liveJob.Busy})
		}
	}
	switch v.panel {
	case "settings":
		key.Draft = a.settingsDraftKey(a.settingsDraft, a.numberDrafts)
		key.Defaults = cmdkernel.Key(a.prefs)
	case "ssh":
		key.Draft = cmdkernel.Key(a.ssh)
	case "commands":
		key.Revision = a.commands.panel.formRevision
		key.Catalog = cmdkernel.Key(struct {
			FromPanel, Busy, Focus, Open, Loaded bool
			Seq                                  uint64
		}{a.catalog.fromPanel, a.catalog.job.Busy, a.versionFiles.focusQuery, a.versionFiles.Open, a.versionFiles.Loaded, a.catalog.job.Seq})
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

func (a *App) resolvePanelOpen(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	v := &panelOpenIntent{close: []string{"commands"}}
	switch id {
	case "commands.open":
		v.panel, v.close = "commands", []string{"command-library", "catalog"}
		p, target := &a.commands.panel, args.Target
		if args.Operation != "" {
			if args.Target != "" || len(args.Fields) != 0 {
				return nil, fmt.Errorf("检查操作记录不能同时指定其它命令或参数")
			}
			id, fields, err := a.recordedCommandForm(args.Operation)
			if err != nil {
				return nil, err
			}
			target = id
			args.Target, args.Fields = id, fields
			v.operationStore = a.actions
			if a.actionView.open {
				v.close = append(v.close, "operations")
			}
		}
		if target == "" {
			if len(args.Fields) != 0 {
				return nil, fmt.Errorf("预填参数需要命令 ID")
			}
			target = p.id
			if target == "" {
				target = "ui.state"
			}
		}
		if args.Target != "" || p.id != target || p.values == nil {
			var err error
			v.form, err = a.resolveAuxiliary("commands.form", cmdexec.Args{Mode: "select", Target: target, Fields: args.Fields})
			if err != nil {
				return nil, err
			}
		}
	case "settings.open", "diagnostics.settings":
		v.panel = "settings"
		if a.git.job.Busy && a.git.mode == "settings" {
			return nil, fmt.Errorf("请等待设置探测完成")
		}
		v.settingsSection = args.Target
		switch v.settingsSection {
		case "":
			v.settingsSection = "settings"
		case "settings", "drafts":
		default:
			return nil, fmt.Errorf("未知管理分类")
		}
		if !a.settings {
			draft := settingsDraftFor(a.prefs)
			v.settings = &draft
			v.numbers = a.prepareSettingsNumbers(draft, nil, false)
		}
	case "operations.open", "diagnostics.operations":
		v.panel = "operations"
	case "repo.ssh.dialog":
		v.panel, v.ssh = "ssh", a.ssh
		v.ssh.Open = true
		if v.ssh.Adapter == "" && v.ssh.Host == "" && v.ssh.Path == "" {
			v.ssh.Adapter = "ssh-native"
		}
		if v.ssh.Git == "" {
			v.ssh.Git = "git"
		}
		if v.ssh.Python == "" {
			v.ssh.Python = "python3"
		}
	case "app.updates":
		v.panel, v.close = "updates", []string{"commands", "activity"}
		v.manager, v.transaction = a.updates.Manager(), a.updates.State.Transaction()
		// A live download/installation owns its transaction. Opening only observes it.
		v.loadTransaction = v.manager != nil && !a.updates.Task().Busy && !a.updates.State.Installing()
	case "app.about":
		v.panel, v.close = "about", nil
	default:
		return nil, fmt.Errorf("未知面板命令")
	}
	if id == "diagnostics.settings" || id == "diagnostics.operations" {
		if reason := a.diagnosticCommandDisabled(id); reason != "" {
			return nil, fmt.Errorf("%s", reason)
		}
		v.close = append(v.close, "diagnostics")
	}
	v.before, _ = a.panelAux(v.panel)
	v.after = *v.before
	v.after.Visible = true
	if v.panel == "settings" {
		v.after.Mode = v.settingsSection
	}
	if v.settings != nil {
		v.after.SettingsSession++
		v.after.Key = a.settingsDraftKey(*v.settings, v.numbers)
	}
	if (v.panel == "operations" || v.panel == "updates" || v.panel == "about" || v.panel == "commands") && !v.before.Visible {
		v.after.Session++
	}
	if v.panel == "ssh" {
		if !v.before.Visible {
			v.after.Session++
		}
		v.after.Key = cmdkernel.Key(v.ssh)
	}
	if v.form != nil {
		v.after = *feature.PanelFact.In(v.form.after)
		v.after.Visible = true
	}
	v.key = a.panelOpenKey(v)
	v.diagnosticReadGeneration, v.diagnosticLiveGeneration = a.diagnostic.job.Seq, a.diagnostic.liveJob.Seq
	for _, panel := range v.close {
		if panel == "catalog" {
			closed, err := a.resolveCatalogPanel("catalog.open", cmdexec.Args{Visible: cmdexec.Bool(false)})
			if err != nil {
				return nil, err
			}
			v.catalogClose = closed.catalogPanel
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
			if v.catalogClose.key != a.catalogPanelKey() || v.catalogClose.jobGeneration != a.catalog.job.Seq {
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
	requestCancel := func(panel string, j *cmdexec.Slot) {
		b := feature.PanelSummary{Panel: panel, TaskGeneration: j.Seq}
		z := b
		z.TaskCancellationRequested = true
		effects = append(effects, cmdkernel.Effect{Kind: "panel.task.cancel.requested", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&z)}}})
	}
	if v.catalogClose != nil && v.catalogClose.stopJob {
		requestCancel("catalog", &a.catalog.job)
	}
	for _, panel := range v.close {
		if panel == "diagnostics" {
			if a.diagnostic.job.Busy {
				requestCancel("diagnostic-read", &a.diagnostic.job)
			}
			if a.diagnostic.liveJob.Busy {
				requestCancel("diagnostic-follow", &a.diagnostic.liveJob)
			}
		}
	}
	if v.panel == "commands" && a.versionFiles.Open && a.versionFiles.Loaded && !a.versionFiles.focusQuery {
		effects = append(effects, cmdkernel.Effect{Kind: "panel.focus.deferred", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "version-files", Visible: true})}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "version-files", Visible: true, FocusRequested: true})}}})
	}
	if v.form != nil && v.form.changed {
		effects = append(effects, cmdkernel.Effect{Kind: "command.form.applied", Before: v.form.before, After: v.form.after})
	}
	before := *v.before
	if v.form != nil {
		before = *feature.PanelFact.In(v.form.after)
	}
	if before != v.after {
		kind := "panel.opened"
		if before.Visible {
			kind = "panel.refreshed"
		}
		effects = append(effects, cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v.after)}}})
	}
	for _, panel := range v.close {
		b, _ := a.panelAux(panel)
		z := *b
		z.Visible, z.DetailVisible = false, false
		if panel == "catalog" && v.catalogClose != nil {
			z = v.catalogClose.afterFact
		}
		if (panel == "activity" || panel == "operations" || panel == "commands" || panel == "command-library") && b.Visible || panel == "diagnostics" && (b.Visible || b.DetailVisible) {
			z.Session++
		}
		if *b != z {
			effects = append(effects, cmdkernel.Effect{Kind: "panel.closed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&z)}}})
		}
	}
	if len(effects) != 0 {
		if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
			for _, panel := range v.close {
				switch panel {
				case "operations":
					a.actionView.open = false
					a.actionView.session++
				case "commands":
					if a.commands.panel.open {
						a.commands.panel.panelSession++
					}
					a.commands.panel.open = false
				case "command-library":
					if a.commands.library.open {
						a.commands.library.open = false
						a.commands.library.panelSession++
						a.commands.library.revision++
					}
				case "catalog":
					a.installCatalogPanelPlan(v.catalogClose)
				case "activity":
					if a.activity.open {
						a.activity.open = false
						a.activity.panelRevision++
					}
				case "diagnostics":
					v.cancelDiagnosticRead, v.cancelDiagnosticLive = a.diagnostic.job.Busy, a.diagnostic.liveJob.Busy
					if a.diagnostic.open || a.diagnostic.detailOpen {
						a.diagnostic.consoleEpoch++
					}
					a.diagnostic.open, a.diagnostic.detailOpen = false, false
				}
			}
			switch v.panel {
			case "commands":
				if !a.commands.panel.open {
					a.commands.panel.inputSession++
				}
				if v.form != nil && v.form.changed {
					v.form.swap()
				}
				a.commands.panel.open = true
				a.commands.panel.panelSession = v.after.Session
				if a.versionFiles.Open && a.versionFiles.Loaded {
					a.versionFiles.focusQuery = true
					a.versionFiles.focusRevision = false
					a.versionFiles.focusSerial++
				}
			case "settings":
				if v.settings != nil {
					a.settingsDraft, a.numberDrafts = *v.settings, v.numbers
				}
				a.settings, a.settingsSession, a.managementSection = true, v.after.SettingsSession, v.settingsSection
			case "ssh":
				a.ssh, a.sshDialogSession = v.ssh, v.after.Session
			case "operations":
				a.actionView.open = true
				a.actionView.session = v.after.Session
			case "updates":
				a.updates.State = a.updates.State.WithTransaction(v.transaction).WithOpen(true, v.after.Session)
			case "about":
				a.about.state = a.about.state.WithOpen(true, v.after.Session)
			}
			return a.uiStateToken()
		}); err != nil {
			return err
		}
	}
	// Release only jobs owned by the dismissed layer, outside the atomic swap.
	a.releaseCatalogPanelTask(v.catalogClose)
	if v.cancelDiagnosticRead && a.diagnostic.job.Seq == v.diagnosticReadGeneration {
		a.diagnostic.job.Stop()
	}
	if v.cancelDiagnosticLive && a.diagnostic.liveJob.Seq == v.diagnosticLiveGeneration {
		a.diagnostic.liveJob.Stop()
	}
	for _, panel := range v.close {
		if panel == "diagnostics" {
			a.releaseDiagnosticLifetime()
		}
	}
	if v.panel == "commands" {
		if a.commands.panel.id == "ui.state" {
			state := a.UIState()
			a.setCommandPanelResult(cmdexec.Result{Version: UICommandSchema, CommandID: "ui.state", Status: "completed", BeforeToken: state.Token, AfterToken: state.Token, OriginContext: commandOrigin(state), Data: state})
		}
	}
	if v.panel == "operations" {
		a.refreshOperationEntries()
	}
	return nil
}
