package app

// Cross-feature coordination. Publish the prepared panel changes on the initiating execution.

import (
	"xggit/internal/feature/panels"

	"fmt"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/logs"
)

type auxiliaryIntent struct {
	messageRead    *historyMetadataRequest
	step           *feature.Step // instead of kind and swap
	catalogClosure *catalogClosureIntent
	panelOpen      *panelOpenIntent
	before, after  cmdkernel.Target
	kind           string
	changed        bool
	swap           func()
	validate       func() error
	afterApply     func()
	persist        func() error
}

func auxiliaryOf(e *cmdexec.Execution) *auxiliaryIntent { return cmdexec.ValueOf[auxiliaryIntent](e) }

func (a *App) commandFormState() UICommandFormState { return a.commandPanel.Summary(a.commandRun()) }
func (a *App) panelAux(panel string) (*feature.PanelSummary, error) {
	v := &feature.PanelSummary{Panel: panel}
	switch panel {
	case "activity":
		x := a.activity.State.PanelSummary()
		v = &x
	case "command-library":
		v = a.commandLibrary.Fact()
	case "commands":
		v = a.commandPanel.Fact()
	case "catalog":
		x := a.catalog.State.Summary()
		v = &x
	case "diagnostics":
		x := a.logs.PanelSummary()
		v = &x
	case "settings":
		s := a.settings.State
		v.Visible, v.Mode, v.Key, v.SettingsSession = s.Open(), a.management.Section(), s.Key(a.tr), s.Session()
		v.ProbeGeneration, v.ProbeRunning = a.connections.SettingsProbe()
	case "ssh":
		s := a.connections.State
		v.Visible, v.Session, v.Key = s.Open(), s.Session(), cmdkernel.Key(s.Form())
	case "message":
		x := a.messagePanel.Fact()
		v = &x
	case "operations":
		v.Visible, v.Session = a.operations.State.Open(), a.operations.State.Session()
	case "updates":
		v.Visible, v.Session = a.updates.State.Open(), a.updates.State.Session()
		v.Key = cmdkernel.Key(a.updates.State.Transaction())
	case "about":
		v.Visible, v.Session = a.about.state.Open(), a.about.state.Session()
	case "navigator":
		v.Visible = a.navigator.Open()
	case "notification":
		active := a.notices.Active(time.Now())
		v.Key, v.Visible = active.ID, active.ID != ""
	case "export-notice":
		v.Visible = a.exports.State.Path() != ""
		v.Key = cmdkernel.Key(a.exports.State.Path())
		v.Bytes = len(a.exports.State.Path())
	default:
		return nil, fmt.Errorf("辅助面板无效")
	}
	return v, nil
}
func (a *App) resolvePanelClose(args panels.CloseRequest) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if args.Panel == "diagnostics" {
		h := a.logsHost()
		closing, err := logs.CloseConsole(h, args.ProjectionToken)
		if err != nil {
			return nil, err
		}
		step, err := feature.NewStep(h, closing)
		if err != nil {
			return nil, err
		}
		return &auxiliaryIntent{step: step, after: step.Target}, nil
	}
	if args.Panel == "catalog" {
		h := a.catalogHost()
		closing, err := catalog.Close(h, args.ProjectionToken)
		if err != nil {
			return nil, err
		}
		step, err := feature.NewStep(h, closing)
		if err != nil {
			return nil, err
		}
		return &auxiliaryIntent{step: step, after: step.Target}, nil
	}
	v := &auxiliaryIntent{swap: func() {}}

	if args.Panel == "message" {
		a.captureMessageComponentPose()
	}
	before, err := a.panelAux(args.Panel)
	if err != nil {
		return nil, err
	}
	if args.Panel == "notification" && (!before.Visible || args.ProjectionToken == "" || args.ProjectionToken != before.Key) {
		return nil, fmt.Errorf("原通知已变化")
	}
	if args.Panel == "about" && args.ProjectionToken != "" && args.ProjectionToken != a.aboutToken() {
		return nil, fmt.Errorf("%s", a.tr("原关于面板已变化"))
	}
	if args.Panel == "export-notice" && args.ProjectionToken != "" {
		if active := a.notices.Active(time.Now()); active.Kind != "exported" || active.ID != args.ProjectionToken {
			return nil, fmt.Errorf("原通知已变化")
		}
	}
	sshKey := ""
	if args.Panel == "ssh" && before.Visible {
		form := a.connections.State.Form()
		form.Open = false
		sshKey = cmdkernel.Key(form)
	}
	after := args.Closed(*before, sshKey)
	feature.PanelFact.Set(&v.before, before)
	feature.PanelFact.Set(&v.after, &after)
	v.kind, v.changed = "panel.closed", *before != after
	v.swap = func() {
		switch args.Panel {
		case "activity":
			a.setActivityWindow(false, after.Session)
		case "command-library", "commands":
			a.dismissCommandWindow(args.Panel, after.Session)
		case "ssh":
			a.stopSSHWindow()
			form := a.connections.State.Form()
			form.Open = false
			a.setSSHWindow(form, after.Session)
		case "settings":
			a.connections.StopSettings()
			a.dismissSettingsWindow(after.SettingsSession)
		case "message":
			a.installMessagePanel(a.messagePanel.WithOpen(false))
			a.installMessagePanel(a.messagePanel.WithSession(after.Session))
		case "operations":
			a.setOperationsWindow(false, after.Session)
		case "updates":
			a.setUpdateWindow(false, after.Session)
		case "about":
			a.setAboutWindow(false, after.Session)
		case "navigator":
			a.closeNavigatorPanel()
		case "notification":
			a.dismissNotice(before.Key)
		case "export-notice":
			if args.ProjectionToken != "" {
				a.readNotice(args.ProjectionToken)
			}
			a.acknowledgeExport()
			a.exported("")
		}
	}
	return v, nil
}
func (a *App) beginAuxiliary(v *auxiliaryIntent) (feature.Start, error) {
	plan := feature.Start{Target: v.after}
	if v.step != nil {
		plan.Guard = v.step.Guard
	}
	plan.Release = func() {
		v.swap = nil
		v.messageRead = nil
		v.validate = nil
		v.afterApply = nil
		v.persist = nil
		v.panelOpen = nil
		if v.step != nil && v.step.Release != nil {
			v.step.Release()
		}
		v.step = nil
		if p := v.catalogClosure; p != nil {
			p.change = nil
			p.targets = nil
		}
		v.catalogClosure = nil
		// A target may point at a field inside a prepared plan. Clear both
		// descriptors too; interior pointers must not retain draft maps/closures.
		v.before, v.after = cmdkernel.Target{}, cmdkernel.Target{}
	}
	return plan, nil
}
func (a *App) applyAuxiliary(e *cmdexec.Execution) error {
	if catalogClosureCommand(e.Result.CommandID) && (auxiliaryOf(e) == nil || auxiliaryOf(e).catalogClosure == nil) {
		return fmt.Errorf("缺少正式目录关闭合同")
	}
	if !e.Kernel.Running() {
		return fmt.Errorf("命令已结束")
	}
	if v := auxiliaryOf(e); v.step != nil {
		return applyStep(e, v)
	}
	if v := auxiliaryOf(e).catalogClosure; v != nil {
		return a.applyCatalogClosure(e, v)
	}
	if v := auxiliaryOf(e).panelOpen; v != nil {
		return a.applyPanelOpen(e, v)
	}
	if auxiliaryOf(e).messageRead != nil {
		return a.loadMessageIntent(e, auxiliaryOf(e))
	}
	if err := a.publishAuxiliary(e, auxiliaryOf(e)); err != nil {
		return err
	}
	form := commandFormFor(e.Result.CommandID)
	if form.closesCommands {
		if err := a.coordinatePanelClose(e, "commands"); err != nil {
			return err
		}
	}
	if form.opensNavigator {
		if err := a.coordinatePanelClose(e, "command-library"); err != nil {
			return err
		}
	}
	if start := auxiliaryOf(e).afterApply; start != nil {
		start()
	}
	return nil
}

// Internal coordination contributes application effects to the existing
// execution, without creating another intent or replacing its operation ID.
func (a *App) publishAuxiliary(e *cmdexec.Execution, v *auxiliaryIntent) error {
	if e == nil || e.Kernel == nil || v == nil || a.closing || !e.Kernel.Running() || e.Result.RequestID != e.Kernel.Result.ExecutionID || e.Result.CommandID != e.Kernel.Result.CommandID {
		return fmt.Errorf("辅助状态发布缺少有效原执行")
	}
	if v.step != nil {
		return applyStep(e, v)
	}
	if v.kind == "" || v.swap == nil {
		return fmt.Errorf("辅助状态发布缺少准备合同")
	}
	if v.validate != nil {
		if err := v.validate(); err != nil {
			return err
		}
	}
	if !v.changed {
		return nil
	}
	if v.persist != nil {
		if err := v.persist(); err != nil {
			return err
		}
	}
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: v.kind, Before: v.before, After: v.after}}, func() cmdkernel.StateToken { v.swap(); return a.uiStateToken() })
}
func applyStep(e *cmdexec.Execution, v *auxiliaryIntent) error {
	if v.validate != nil {
		if err := v.validate(); err != nil {
			return err
		}
	}
	return v.step.Apply(e)
}

func (a *App) coordinatePanelClose(e *cmdexec.Execution, panel string) error {
	v, err := a.resolvePanelClose(panels.CloseRequest{Panel: panel})
	if err == nil {
		err = a.publishAuxiliary(e, v)
	}
	if err != nil && e != nil {
		e.Fail("coordination_failed", err.Error())
	}
	return err
}
