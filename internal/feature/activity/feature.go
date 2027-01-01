package activity

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

const panelCommand = "activity.panel"
const statePanel feature.StateID = "activity-panel"

func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{
		Name: "activity",
		States: []feature.StateContract{{ID: string(statePanel), Owners: []string{"workspace", "current-run"}, Fields: []string{"activity.open"},
			Default: "面板关闭，不影响活动动画", Save: "工作区 Panels.Activity 只保存面板可见性",
			SaveFailure: "保留原工作区快照和当前可见状态", Restore: "安装可见性。新运行不沿用面板会话、待关闭请求和任务"}},
		Parts: []feature.Part{feature.NewPart("AppSavedPanels", Restore)},
		Commands: []feature.Command[Host]{
			feature.NewCommand(feature.Definition{
				ID: "activity.panel", Outcomes: feature.Publishes("panel.changed").Closes("commands"), Title: "活动与最近浏览", Action: "open-panel",
				Parameters: []feature.Parameter{{Name: "visible", Title: "显示", Type: "boolean", Required: true}},
				Admission:  feature.AdmitResolved, Availability: feature.AvailableBase, State: statePanel, Result: feature.ResultAuxiliary,
			}, preparePanel),
		},
	}
}

type PanelRequest struct {
	Visible *bool `json:"visible,omitempty"`
}

type toggle struct{ before, after State }

func preparePanel(h Host, args PanelRequest) (feature.Intent[Host], error) {
	if args.Visible == nil {
		return nil, fmt.Errorf("请指定显示状态")
	}
	before := h.Activity().State
	return &toggle{before, before.toggled(*args.Visible)}, nil
}

func panel(s State) cmdkernel.Target {
	v := s.PanelSummary()
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v)}}
}

func (v *toggle) Start(Host) (feature.Start, error) {
	return feature.Start{Target: panel(v.after)}, nil
}

func (v *toggle) Apply(h Host, e *cmdexec.Execution) error {
	if h.Closing() || h.Activity().State != v.before {
		return fmt.Errorf("活动面板目标已变化，请重新选择")
	}
	if v.before != v.after {
		if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "panel.changed", Before: panel(v.before), After: panel(v.after)}}, func() cmdkernel.StateToken {
			h.Activity().State = v.after
			return h.StateToken()
		}); err != nil {
			return err
		}
	}
	if v.after.open {
		return h.Raise(e)
	}
	return nil
}
