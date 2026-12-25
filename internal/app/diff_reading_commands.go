package app

import (
	"fmt"
	"strconv"
	"xggit/internal/diffreading"
	"xggit/internal/feature"
	"xggit/internal/filebodyview"
	"xggit/internal/preferences"

	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filereading"
)

type diffReadingIntent struct {
	before, after feature.PresentationSummary
	state         diffreading.State
	token         string
	model         *filereading.Model
	regionStart   int
}

func diffReadingCommand(id string) bool { return id == "diff.context" || id == "diff.expand" }

func diffReadingState(p *page) diffreading.State {
	return diffreading.State{Context: p.diffContext, Full: p.fullContext, Revealed: p.fileBodyReadingValue().Diff.Revealed}
}

func (a *App) diffReadingIdentity(p *page) string {
	return cmdkernel.Key([]any{a.commandRun(), p.id, p.currentPath, p.sourceRev, p.Comparison, p.bodyDocumentVersion, fmt.Sprintf("%p", p.body), p.fileJob.Seq, p.detailJob.Seq, p.mode, p.Side})
}

func (a *App) diffReadingPresentation(p *page, state diffreading.State) feature.PresentationSummary {
	return feature.PresentationSummary{Kind: "diff-reading", Field: a.diffReadingIdentity(p), Path: p.currentPath, Revision: p.sourceRev, Value: state.EffectiveContext(preferences.DiffContext(a.prefs.DiffContext)), Visible: state.EffectiveContext(preferences.DiffContext(a.prefs.DiffContext)) == "full", TextKey: cmdkernel.Key(state), Target: len(state.Revealed)}
}

func (a *App) diffReadingToken(p *page) string {
	return "diff:" + cmdkernel.Key(a.diffReadingPresentation(p, diffReadingState(p)))
}

func (a *App) prepareDiffReading(id string, args cmdexec.Args, p *page) (*diffReadingIntent, error) {
	if p == nil || !p.hasDiff() || p.preview != 0 || p.fileJob.Busy || p.detailJob.Busy || p.restoreUnfinished() {
		return nil, fmt.Errorf("请先打开文本Diff并等待读取完成")
	}
	token := a.diffReadingToken(p)
	if args.ProjectionToken != "" && args.ProjectionToken != token {
		return nil, fmt.Errorf("Diff内容或展开状态已变化，请重新查询")
	}
	state := diffReadingState(p)
	regions := []diffreading.Region{}
	derived, err := p.body.DiffView(p.fileBodyReadingValue(), a.fileBodyDiffOptions(p))
	if err != nil {
		return nil, err
	}
	for _, r := range derived.Regions {
		regions = append(regions, diffreading.Region{Start: r.Start, HiddenStart: r.HiddenStart, HiddenLines: r.HiddenLines})
	}
	req := diffreading.Request{Direction: args.Direction, Region: args.Region, Edge: args.Edge}
	if id == "diff.context" {
		if validDiffContext(args.Context) == "" {
			return nil, fmt.Errorf("无效的Diff上下文")
		}
		req = diffreading.Request{Context: args.Context}
	}
	after, err := diffreading.Prepare(state, preferences.DiffContext(a.prefs.DiffContext), regions, req)
	if err != nil {
		return nil, err
	}
	start, _ := strconv.Atoi(args.Region)
	return &diffReadingIntent{before: a.diffReadingPresentation(p, state), after: a.diffReadingPresentation(p, after), state: after, token: token, model: p.body, regionStart: start}, nil
}

func (a *App) applyDiffReading(v *readLifecycleIntent) error {
	plan, p := v.diff, v.origin
	if plan == nil || a.closing || !v.guard.Matches(a.liveOpenPageGuard(v.owner, p)) || p.body != plan.model || p.fileJob.Busy || p.detailJob.Busy || p.preview != 0 || a.diffReadingToken(p) != plan.token {
		return fmt.Errorf("Diff阅读目标已变化，请重新选择")
	}
	if plan.before == plan.after {
		return nil
	}
	if !a.publishReadModel(a.commands.active, "reading.diff.applied", cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&plan.before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&plan.after)}}, func() {
		value := p.fileBodyReadingValue()
		value.Diff.Revealed = slices.Clone(plan.state.Revealed)
		p.body.Install(value)
		p.diffContext, p.fullContext = plan.state.Context, plan.state.Full
		from := p.bodyReadingVersion
		p.bodyReadingVersion++
		p.bodyDelivery = filebodyview.Delivery{}
		if v.args.Region != "" && v.args.Edge != "" {
			p.bodyDelivery = filebodyview.Delivery{Kind: "expand", FromVersion: from, Version: p.bodyReadingVersion, Region: plan.regionStart, Direction: v.args.Direction, Edge: v.args.Edge}
		}
		a.configurePageDiff(p)
	}) {
		return fmt.Errorf("Diff阅读操作已失效")
	}
	return nil
}

func (a *App) invokeDiffReading(p *page, id, source string, args cmdexec.Args) cmdexec.Result {
	args.ProjectionToken = a.diffReadingToken(p)
	return a.invokeReadingPresentation(p, id, source, args)
}
