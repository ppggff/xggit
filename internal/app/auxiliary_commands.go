package app

import (
	"context"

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

func auxiliaryCommand(id string) bool {
	if id == "notification.history" {
		return true
	}
	return catalogClosureCommand(id) || panelOpenCommand(id) || id == "panel.close" || draftCommand(id)
}
func (a *App) commandFormState() UICommandFormState { return a.commands.panel.Summary(a.commandRun()) }
func (a *App) panelAux(panel string) (*feature.PanelSummary, error) {
	v := &feature.PanelSummary{Panel: panel}
	switch panel {
	case "activity":
		x := a.activity.State.PanelSummary()
		v = &x
	case "command-library":
		v = a.commands.library.Fact()
	case "commands":
		v = a.commands.panel.Fact()
	case "catalog":
		x := a.catalog.State.Summary()
		v = &x
	case "diagnostics":
		x := a.logs.PanelSummary()
		v = &x
	case "settings":
		s := a.settings.State
		v.Visible, v.Mode, v.Key, v.SettingsSession = s.Open(), a.managementSection, s.Key(a.tr), s.Session()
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
		active := a.notices.active(time.Now())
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
func (a *App) resolveAuxiliary(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if id == "panel.close" && args.Panel == "diagnostics" {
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
	if id == "panel.close" && args.Panel == "catalog" {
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
	if catalogClosureCommand(id) {
		return a.resolveCatalogClosure(id, args)
	}
	if panelOpenCommand(id) {
		return a.resolvePanelOpen(id, args)
	}
	if draftCommand(id) {
		return a.resolveDraft(id, args)
	}
	if id == "notification.history" {
		return a.resolveNoticeHistory(args)
	}
	v := &auxiliaryIntent{swap: func() {}}
	if id == "panel.close" {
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
			if active := a.notices.active(time.Now()); active.Kind != "exported" || active.ID != args.ProjectionToken {
				return nil, fmt.Errorf("原通知已变化")
			}
		}
		after := *before
		after.Visible = false
		if args.Panel == "notification" {
			after.Key = ""
		}
		if (args.Panel == "activity" || args.Panel == "operations" || args.Panel == "updates" || args.Panel == "about" || args.Panel == "commands" || args.Panel == "command-library" || args.Panel == "message") && before.Visible {
			after.Session++
		}
		if args.Panel == "export-notice" {
			after.Key = cmdkernel.Key("")
			after.Bytes = 0
		}
		if args.Panel == "settings" && (before.Visible || before.ProbeRunning) {
			after.SettingsSession++
			if before.ProbeRunning {
				after.ProbeRunning = false
				after.ProbeGeneration++
			}
		}
		if args.Panel == "ssh" && before.Visible {
			after.Session++
			closed := a.connections.State.Form()
			closed.Open = false
			after.Key = cmdkernel.Key(closed)
		}
		feature.PanelFact.Set(&v.before, before)
		feature.PanelFact.Set(&v.after, &after)
		v.kind, v.changed = "panel.closed", *before != after
		v.swap = func() {
			switch args.Panel {
			case "activity":
				a.activity.State = a.activity.State.WithOpen(false, after.Session)
			case "command-library":
				a.captureCommandLayout()
				a.commands.library = a.commands.library.Close(after.Session)
			case "commands":
				a.captureCommandLayout()
				a.commands.panel.State = a.commands.panel.WithVisibility(false, after.Session)
			case "ssh":
				a.stopSSHWindow()
				form := a.connections.State.Form()
				form.Open = false
				a.connections.State = a.connections.State.WithWindow(form, after.Session)
			case "settings":
				a.connections.StopSettings()
				a.settings.State = a.settings.State.WithWindow(false, after.SettingsSession)
			case "message":
				a.messagePanel = a.messagePanel.WithOpen(false)
				a.messagePanel = a.messagePanel.WithSession(after.Session)
			case "operations":
				a.operations.State = a.operations.State.WithOpen(false, after.Session)
			case "updates":
				a.updates.State = a.updates.State.WithOpen(false, after.Session)
			case "about":
				a.about.state = a.about.state.WithOpen(false, after.Session)
			case "navigator":
				a.navigator = a.navigator.Closed()
			case "notification":
				a.notices.dismiss(before.Key)
			case "export-notice":
				if args.ProjectionToken != "" {
					a.notices.read(args.ProjectionToken)
				}
				a.exports.State = a.exports.State.Seen()
				a.notices.observeExport("", time.Now())
			}
		}
		return v, nil
	}
	return nil, fmt.Errorf("未知面板命令")
}
func (a *App) newAuxiliaryExecution(result cmdexec.Result, v *auxiliaryIntent) (*cmdexec.Execution, error) {
	plan, err := a.beginAuxiliary(v)
	if err != nil {
		return nil, err
	}
	start := cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: plan.Target, Guard: plan.Guard}
	k, err := cmdkernel.New(context.Background(), start)
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = plan.Release
	return e, nil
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
	closeCommands := e.Result.CommandID == "navigation.open" || e.Result.CommandID == "commands.library.open" || e.Result.CommandID == "commands.definition.new" || e.Result.CommandID == "commands.definition.edit"
	if closeCommands {
		if err := a.coordinatePanelClose(e, "commands"); err != nil {
			return err
		}
	}
	if e.Result.CommandID == "navigation.open" {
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
	v, err := a.resolveAuxiliary("panel.close", cmdexec.Args{Panel: panel})
	if err == nil {
		err = a.publishAuxiliary(e, v)
	}
	if err != nil && e != nil {
		e.Fail("coordination_failed", err.Error())
	}
	return err
}

func featureDismissCommand(id string, args cmdexec.Args) bool {
	switch id {
	case "theme.cancel", "diagnostics.close", "diagnostics.detail.close":
		return true
	case "catalog.open":
		return args.Visible != nil && !*args.Visible
	}
	return false
}
