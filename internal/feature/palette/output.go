package palette

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
)

func (w Window) OutputToken() string { return w.Panel.OutputToken(w.Run, w.OutputID, w.Output != nil) }
func output(h Host, args OutputArgs) (feature.Intent[Host], error) {
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	w := h.Window()
	p := &w.Panel
	if args.Expanded == nil || w.Output == nil || !p.outputLimited || p.resultJSON == "" || p.resultKey == "" {
		return nil, fmt.Errorf("当前结果无需展开")
	}
	if !json.Valid([]byte(p.resultJSON)) {
		return nil, fmt.Errorf("命令结果不是有效JSON")
	}
	token := w.OutputToken()
	if args.ProjectionToken != "" && args.ProjectionToken != token {
		return nil, fmt.Errorf("命令结果已变化，请重新查询")
	}
	if err := h.Capture("command-output"); err != nil {
		return nil, err
	}
	before := &feature.PanelSummary{Panel: "command-output", Visible: p.open, Key: p.resultKey, Bytes: len(p.resultJSON), OutputExpanded: p.outputExpanded, OutputBytes: w.Output.Len()}
	after := *before
	after.OutputExpanded = *args.Expanded
	reading := ReadingValue(h.Window().Panel.outputReading)
	readingKey := cmdkernel.Key(reading)
	v := &Change{before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&after)}}, kind: "command.output.applied", changed: p.outputExpanded != after.OutputExpanded}

	v.outputToken, v.readingKey = token, readingKey
	if v.changed {
		v.output = readingcontrol.NewCodeText(OutputDocument(p.resultJSON, after.OutputExpanded))
		reading = v.output.View(reading).Reading
		after.OutputBytes = v.output.Len()
		v.panel = func(p State) State {
			p.outputExpanded = after.OutputExpanded
			return p.WithReading(&reading)
		}
	}
	return h.Coordinate(v)
}
