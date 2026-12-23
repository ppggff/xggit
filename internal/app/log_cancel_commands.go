package app

import "xggit/internal/cmdkernel"

import "fmt"

func (a *App) diagnosticExportOwned() bool {
	j := &a.exportJob
	return j.busy && a.diagnostic.exportGeneration != 0 && a.diagnostic.exportGeneration == j.seq && j.command != nil && j.command.execution != nil && j.command.execution.result.CommandID == "diagnostics.export"
}

func (a *App) diagnosticCancelToken(scope string) string {
	if scope == "export" {
		execution := ""
		if c := a.exportJob.command; c != nil && c.execution != nil {
			execution = c.execution.result.RequestID
		}
		return "log-export:" + a.commandRun() + ":" + cmdkernel.Key(struct {
			Generation, Owned uint64
			Busy              bool
			Execution         string
		}{a.exportJob.seq, a.diagnostic.exportGeneration, a.exportJob.busy, execution})
	}
	if scope == "read" {
		d := &a.diagnostic
		return "log-read:" + a.commandRun() + ":" + cmdkernel.Key(struct {
			Epoch, Read, Follow  uint64
			ReadBusy, FollowBusy bool
		}{d.consoleEpoch, d.job.seq, d.liveJob.seq, d.job.busy, d.liveJob.busy})
	}
	return ""
}

func (a *App) resolveDiagnosticCancel(args uiCommandArgs) (*taskCancelIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if reason := a.diagnosticCommandDisabled("diagnostics.cancel"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.diagnosticConsoleToken() {
		return nil, fmt.Errorf("日志控制台状态已变化，请重新查询")
	}
	if args.TaskToken != "" && args.TaskToken != a.diagnosticCancelToken(args.Target) {
		return nil, fmt.Errorf("日志任务已变化，请重新查询")
	}
	refs := []commandJobRef{}
	switch args.Target {
	case "read":
		if !a.diagnostic.open && !a.diagnostic.detailOpen {
			return nil, fmt.Errorf("请先打开诊断控制台")
		}
		for _, ref := range a.commandJobRefs() {
			if (ref.job == &a.diagnostic.job || ref.job == &a.diagnostic.liveJob) && ref.job.busy {
				refs = append(refs, ref)
			}
		}
	case "export":
		if a.diagnosticExportOwned() {
			refs = append(refs, commandJobRef{job: &a.exportJob, name: "export"})
		}
	default:
		return nil, fmt.Errorf("日志取消范围无效")
	}
	if len(refs) == 0 {
		return nil, fmt.Errorf("当前没有对应的日志任务")
	}
	v, err := a.resolveTaskCancel(a.cancelArguments(refs[0]))
	if err != nil {
		return nil, err
	}
	v.logScope = args.Target
	for _, ref := range refs[1:] {
		v.related = append(v.related, taskCancelTarget{ref: ref, generation: ref.job.seq})
		v.guard.Requests = append(v.guard.Requests, cmdkernel.RequestFence{Lane: "cancel-job:" + ref.name, Generation: ref.job.seq})
	}
	if v.logScope == "read" {
		v.logEpoch, v.logLifetime = a.diagnostic.consoleEpoch, a.diagnostic.lifetime
		v.guard.Requests = append(v.guard.Requests, cmdkernel.RequestFence{Lane: "log-console", Generation: v.logEpoch})
	}
	return v, nil
}

func (a *App) diagnosticCancelValid(v *taskCancelIntent) bool {
	if v == nil || a.closing || v.ref.owner != nil || v.ref.page != nil {
		return false
	}
	switch v.logScope {
	case "export":
		return len(v.related) == 0 && v.ref.job == &a.exportJob && v.ref.name == "export" && v.generation == a.diagnostic.exportGeneration && a.diagnosticExportOwned()
	case "read":
		if v.logEpoch != a.diagnostic.consoleEpoch || v.logLifetime != a.diagnostic.lifetime {
			return false
		}
		targets := append([]taskCancelTarget{{ref: v.ref, generation: v.generation}}, v.related...)
		if len(targets) > 2 {
			return false
		}
		seen := map[*job]bool{}
		for _, target := range targets {
			if target.ref.owner != nil || target.ref.page != nil || (target.ref.job != &a.diagnostic.job && target.ref.job != &a.diagnostic.liveJob) || seen[target.ref.job] {
				return false
			}
			if target.ref.job == &a.diagnostic.job && target.ref.name != "diagnostics" || target.ref.job == &a.diagnostic.liveJob && target.ref.name != "diagnostics-live" {
				return false
			}
			seen[target.ref.job] = true
		}
		return true
	}
	return false
}
