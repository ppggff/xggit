package history

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/navigationview"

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

// RevealLane takes an already synchronized native offset. Only the
// additional movement requested here advances the reading version.
func (s State) RevealLane(width float32, spacing int) (float32, bool) {
	before := s.GraphX()
	if s.Row() < 0 || s.Row() >= s.Visible() {
		return before, false
	}

	if width <= 0 {
		width = 140
	}

	x := historyview.GraphLaneX(s.Lane(s.Row()), spacing)
	if x < s.GraphX()+historyview.GraphInset {
		s = s.WithGraphX(max(0, x-historyview.GraphInset))
	}
	if x > s.GraphX()+width-historyview.GraphTail {
		s = s.WithGraphX(max(0, x-width+historyview.GraphTail))
	}
	s = s.WithGraphX(min(s.GraphX(), max(0, historyview.GraphCanvasWidth(s.Lanes(), spacing)-width)))
	return s.GraphX(), s.GraphX() != before
}

func SpacingMenu(current int, tr func(string) string, item func(string, int, bool, bool) navigationview.MenuItem) historyview.MenuItem {
	spacings := []int{historyview.MinGraphLaneSpacing, historyview.DefaultGraphLaneSpacing, 32, 40, historyview.MaxGraphLaneSpacing}
	if !slices.Contains(spacings, current) {
		spacings = append(spacings, current)
		slices.Sort(spacings)
	}
	var children []navigationview.MenuItem
	for _, spacing := range spacings {
		label := tr("%d 点")
		if spacing == historyview.DefaultGraphLaneSpacing {
			label = tr("%d 点（默认）")
		}
		children = append(children, item(fmt.Sprintf(label, spacing), spacing, false, spacing == current))
	}
	children = append(children, navigationview.MenuItem{Separator: true},
		item(tr("缩小 1 点"), current-1, current <= historyview.MinGraphLaneSpacing, false),
		item(tr("增大 1 点"), current+1, current >= historyview.MaxGraphLaneSpacing, false))
	items := MenuValues(children)
	items = append(items, historyview.MenuItem{Separator: true}, historyview.MenuItem{
		Key: historyview.GraphSpacingInputKey, Label: tr("自定义间距…"), InputValue: strconv.Itoa(current),
	})
	return historyview.MenuItem{Label: tr("分支图间距"), Children: items}
}

func (v Spacing) NeedsWrite() bool { return v.from != v.to }
func (v Spacing) Persist(write func(int) error, text func(string) string) error {
	if err := write(v.to); err != nil {
		return fmt.Errorf("%s: %w", text("保存分支图间距失败"), err)
	}
	return nil
}
