package history

import (
	"fmt"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/historyview"
)

const SpacingSaved = "settings.graph.spacing.saved"

type SpacingRequest struct {
	Value string `json:"value"`
}
type Spacing struct{ from, to int }

func (v Spacing) Before() int { return v.from }
func (v Spacing) After() int  { return v.to }
func GraphSpacing(value string, text func(string) string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < historyview.MinGraphLaneSpacing || n > historyview.MaxGraphLaneSpacing {
		return 0, fmt.Errorf(text("分支图间距必须是 %d–%d 点之间的整数"), historyview.MinGraphLaneSpacing, historyview.MaxGraphLaneSpacing)
	}
	return n, nil
}
func spacing(h Host, args SpacingRequest) (feature.Intent[Host], error) {
	n, err := GraphSpacing(args.Value, h.Text)
	if err != nil {
		return nil, err
	}
	return &Spacing{historyview.NormalizeGraphLaneSpacing(h.LaneSpacing()), n}, nil
}
func (v Spacing) Targets() (cmdkernel.Target, cmdkernel.Target) {
	value := func(n int) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "history-graph", Key: strconv.Itoa(n)})}}
	}
	return value(v.from), value(v.to)
}
func (v *Spacing) Start(h Host) (feature.Start, error) {
	_, after := v.Targets()
	return feature.Start{Target: after}, nil
}
func (v *Spacing) Apply(h Host, e *cmdexec.Execution) error {
	if err := e.Kernel.RequireEffects(SpacingSaved); err != nil {
		return err
	}
	if historyview.NormalizeGraphLaneSpacing(h.LaneSpacing()) != v.from {
		return fmt.Errorf("%s", h.Text("分支图间距已变化，请重新选择"))
	}
	return h.SetSpacing(e, *v)
}
