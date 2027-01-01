package app

// Cross-feature coordination. Publish the prepared panel changes on the initiating execution.

import (
	"fmt"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/panels"
)

type auxiliaryIntent struct {
	messageRead    *historyMetadataRequest
	step           *feature.Step // instead of kind and swap
	catalogClosure *catalogClosureIntent
	panelOpen      *panelOpenIntent
	before, after  cmdkernel.Target
	kind           string
	source         string
	changed        bool
	swap           func()
	validate       func() error
	persist        func() error
}

func auxiliaryOf(e *cmdexec.Execution) *auxiliaryIntent { return cmdexec.ValueOf[auxiliaryIntent](e) }

func (a *App) commandFormState() UICommandFormState { return a.commandPanel.Summary(a.commandRun()) }
func (a *App) panelAux(panel string) (*feature.PanelSummary, error) {
	var v *feature.PanelSummary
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
		generation, running := a.connections.SettingsProbe()
		v = a.settings.State.WindowFact(a.management.Section(), a.tr, generation, running)
	case "ssh":
		v = a.connections.State.WindowFact()
	case "message":
		x := a.messagePanel.Fact()
		v = &x
	case "operations":
		v = a.operations.State.WindowFact()
	case "updates":
		v = a.updates.State.WindowFact()
	case "about":
		v = a.about.state.WindowFact()
	case "navigator":
		v = a.navigator.WindowFact()
	case "notification":
		v = a.notices.NoticeSummary(time.Now())
	case "export-notice":
		v = panels.ExportSummary(a.exports.State.Path())
	default:
		return nil, fmt.Errorf("辅助面板无效")
	}
	return v, nil
}
func (a *App) resolvePanelClose(args panels.CloseRequest, companion bool) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	switch args.Panel {
	case "diagnostics":
		h := a.logsHost()
		change, err := logs.CloseConsole(h, args.ProjectionToken, companion)
		return panelStep[logs.Host](h, change, err)
	case "catalog":
		h := a.catalogHost()
		if companion {
			change, err := catalog.CloseAfterActivation(h)
			return panelStep[catalog.Host](h, change, err)
		}
		change, err := catalog.Close(h, args.ProjectionToken)
		return panelStep[catalog.Host](h, change, err)
	}
	if args.Panel == "message" {
		a.captureMessageComponentPose()
	}
	before, err := a.panelAux(args.Panel)
	if err != nil {
		return nil, err
	}
	plan, err := args.Prepare(before, panels.CloseContext{
		Active: func() panels.Record { return a.notices.Active(time.Now()) }, AboutToken: a.aboutToken,
		ClosedSSH: func() string { return a.connections.State.ClosedKey() }, Text: a.tr,
	})
	if err != nil {
		return nil, err
	}
	after := plan.Next
	v := &auxiliaryIntent{before: plan.Before, after: plan.After, kind: "panel.closed", changed: plan.Modified}
	if companion {
		v.source = args.Panel
	}
	v.swap = func() {
		switch args.Panel {
		case "activity":
			a.setActivityWindow(false, after.Session)
		case "command-library", "commands":
			a.dismissCommandWindow(args.Panel, after.Session)
		case "ssh":
			a.stopSSHWindow()
			a.setSSHWindow(a.connections.State.ClosedForm(), after.Session)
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
			if plan.ReadNotice != "" {
				a.readNotice(plan.ReadNotice)
			}
			a.acknowledgeExport()
			a.exported("")
		}
	}
	return v, nil
}
func (a *App) beginAuxiliary(v *auxiliaryIntent) (feature.Start, error) {
	plan := v.step.Companion(v.after, func() {
		if p := v.catalogClosure; p != nil {
			p.change = nil
			p.targets = nil
		}
		// Clear interior pointers as well as callbacks and all live owners.
		*v = auxiliaryIntent{kind: v.kind, changed: v.changed}
	})
	return plan, nil
}
func (a *App) applyAuxiliary(e *cmdexec.Execution) error {
	v := auxiliaryOf(e)
	if catalog.ClosureCommand(e.Result.CommandID) && (v == nil || v.catalogClosure == nil) {
		return fmt.Errorf("缺少正式目录关闭合同")
	}
	if !e.Kernel.Running() {
		return fmt.Errorf("命令已结束")
	}
	switch {
	case v.step != nil:
		return applyStep(e, v)
	case v.catalogClosure != nil:
		return a.applyCatalogClosure(e, v.catalogClosure)
	case v.panelOpen != nil:
		return a.applyPanelOpen(e, v.panelOpen)
	}
	return a.applyWindowIntent(e, v)
}

// Both a direct opening and a search result may need the full commit.
// The window policy belongs to their original command, even after a read.
func (a *App) applyWindowIntent(e *cmdexec.Execution, v *auxiliaryIntent) error {
	if v.messageRead != nil {
		return a.loadMessageIntent(e, v)
	}
	return a.publishWindowIntent(e, v)
}

func (a *App) publishWindowIntent(e *cmdexec.Execution, v *auxiliaryIntent) error {
	if err := a.publishAuxiliary(e, v); err != nil {
		return err
	}
	return panels.CloseAfter(commandWindows(e.Result.CommandID), func(panel string) error { return a.coordinatePanelClose(e, panel) })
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
	if v.source != "" {
		if v.persist != nil {
			return fmt.Errorf("窗口交接不能代替持久化命令")
		}
		return e.Kernel.CommitRelated(v.source, cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: v.kind, Before: v.before, After: v.after}}, func() cmdkernel.StateToken { v.swap(); return a.uiStateToken() })
	}
	if err := e.Kernel.RequireEffects(v.kind); err != nil {
		return err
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
	v, err := a.resolvePanelClose(panels.CloseRequest{Panel: panel}, true)
	if err == nil {
		err = a.publishAuxiliary(e, v)
	}
	if err != nil && e != nil {
		e.Fail("coordination_failed", err.Error())
	}
	return err
}

// panelStep keeps the owning feature's typed preparation, guard and
// release on the original execution. No independent close is submitted.
func panelStep[H feature.Host](host H, change feature.Intent[H], err error) (*auxiliaryIntent, error) {
	if err != nil {
		return nil, err
	}
	step, err := feature.NewStep(host, change)
	if err != nil {
		return nil, err
	}
	return &auxiliaryIntent{step: step, after: step.Target}, nil
}
