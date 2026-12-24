package app

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

type activityPanelRequest struct {
	Visible *bool `json:"visible,omitempty"`
}

func activityPanelRoute() commandRoute {
	return requestCommandRoute(commandIDs("activity.panel"), []feature.ResultID{feature.ResultAuxiliary},
		(*App).resolveActivityPanel,
		(*App).newAuxiliaryExecution, (*App).applyAuxiliary,
		func(*auxiliaryIntent, activityPanelRequest) commandInvocation { return commandInvocation{} })
}
func (a *App) resolveActivityPanel(_ string, args activityPanelRequest) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if args.Visible == nil {
		return nil, fmt.Errorf("请指定显示状态")
	}
	before, _ := a.panelAux("activity")
	after := *before
	after.Visible = *args.Visible
	if before.Visible != after.Visible {
		after.Session++
	}
	return &auxiliaryIntent{before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&after)}}, kind: "panel.changed", changed: before.Visible != after.Visible, swap: func() {
		a.activity.open = after.Visible
		a.activity.panelRevision = after.Session
	}}, nil
}

func (a *App) submitActivityPanel(source string, args activityPanelRequest) cmdexec.Result {
	raw, _ := json.Marshal(args)
	return a.invokeRawCommand("activity.panel", source, raw)
}

func activityPanelDefinition() commandDefinition {
	boolean := func(name, title string) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "boolean", Required: true}
	}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title, action string, repo, page, async bool, args ...feature.Parameter) commandDefinition {
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: args}, repository: repo, page: page, async: async, action: action}
	}
	return def("activity.panel", handleActivityPanel, feature.AdmitResolved, undoNone, contract(availableBase, stateSettings, feature.ResultAuxiliary), "活动与最近浏览", "open-panel", false, false, false, boolean("visible", "显示"))
}
