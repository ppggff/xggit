package app

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func (a *App) commandOutputToken() string {
	p := &a.commands.panel
	if p.output == nil || p.output.index == nil || p.resultKey == "" {
		return ""
	}
	return "output:" + cmdkernel.Key(struct {
		Run, Result, Buffer string
		Expanded            bool
	}{a.commandRun(), p.resultKey, p.output.identity, p.outputExpanded})
}

func (a *App) resolveCommandOutput(args cmdexec.Args) (*auxiliaryIntent, error) {
	p := &a.commands.panel
	if args.Expanded == nil || p.output == nil || !p.outputLimited || p.resultJSON == "" || p.resultKey == "" {
		return nil, fmt.Errorf("当前结果无需展开")
	}
	if !json.Valid([]byte(p.resultJSON)) {
		return nil, fmt.Errorf("命令结果不是有效JSON")
	}
	token := a.commandOutputToken()
	if args.ProjectionToken != "" && args.ProjectionToken != token {
		return nil, fmt.Errorf("命令结果已变化，请重新查询")
	}
	if err := a.captureCommandNativeReading("command-output"); err != nil {
		return nil, err
	}
	before := &feature.PanelSummary{Panel: "command-output", Visible: p.open, Key: p.resultKey, Bytes: len(p.resultJSON), OutputExpanded: p.outputExpanded, OutputBytes: p.output.index.Len()}
	after := *before
	after.OutputExpanded = *args.Expanded
	reading := commandReadingValue(p.outputReading)
	readingKey := cmdkernel.Key(reading)
	v := &auxiliaryIntent{before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&after)}}, kind: "command.output.applied", changed: p.outputExpanded != after.OutputExpanded}
	v.validate = func() error {
		if a.closing || a.commandOutputToken() != token || cmdkernel.Key(commandReadingValue(p.outputReading)) != readingKey {
			return fmt.Errorf("命令结果已变化，请重新查询")
		}
		return nil
	}
	if v.changed {
		output := commandOutputDocument(p.resultJSON, after.OutputExpanded)
		reading = output.index.View(reading).Reading
		after.OutputBytes = output.index.Len()
		v.swap = func() {
			p.outputExpanded, p.output = after.OutputExpanded, output
			p.outputReading = cloneCommandReading(&reading)
		}
	} else {
		v.swap = func() {}
	}
	return v, nil
}
