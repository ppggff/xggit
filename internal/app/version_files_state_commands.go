package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/stdwidgets"
	"xggit/internal/versionfiles"
)

type versionFilesSummary struct {
	Common        string `json:"repository"`
	Worktree      string `json:"worktree"`
	Source        string `json:"sourceId"`
	RevisionDraft string `json:"revisionDraft"`
	Query         string `json:"query"`
	Kind          string `json:"kind"`
	Selected      string `json:"selectedPath"`
	Revision      string `json:"revision"`
	Snapshot      string `json:"snapshot"`
	Open          bool   `json:"open"`
	Loaded        bool   `json:"loaded"`
	Restoring     bool   `json:"restoring"`
	Count         int    `json:"pathCount"`
	Matched       int    `json:"matchedCount"`
	Row           int    `json:"row"`
	Epoch         uint64 `json:"epoch"`
	ReadEpoch     uint64 `json:"readEpoch"`
}

var versionFilesFact = cmdkernel.NewFact[versionFilesSummary](170, "versionFiles")

type versionFilesStateIntent struct {
	plan             versionfiles.Plan
	before, after    versionFilesSummary
	key              string
	owner, stopOwner *session
	stopGeneration   uint64
	stopRunning      bool
}

func versionFilesStateCommand(id string) bool {
	switch id {
	case "navigation.files.open", "navigation.files.configure", "navigation.files.filter", "navigation.files.select", "navigation.files.cancel", "navigation.files.close":
		return true
	}
	return false
}

func (a *App) versionFilesFact() versionFilesSummary {
	return versionFilesDataFact(a.versionFiles)
}

func (a *App) versionFilesToken() string {
	return fmt.Sprintf("version-files:%s:%d:%s", a.commandRun(), a.versionFiles.epoch, a.versionFilesIdentity())
}

func (a *App) versionFilesIdentity() string {
	v := &a.versionFiles
	guard := cmdkernel.Guard{}
	generation := uint64(0)
	if v.owner != nil {
		guard = a.liveOpenPageGuard(v.owner, v.owner.current())
		generation = v.owner.versionFilesJob.Seq
	}
	return cmdkernel.Key(struct {
		Run           string
		Fact          versionFilesSummary
		Guard         cmdkernel.Guard
		Generation    uint64
		Configuration string
	}{a.commandRun(), a.versionFilesFact(), guard, generation, a.filePickerExecutionKey()})
}

func (a *App) resolveVersionFilesState(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	if reason := a.versionFileCommandDisabled(id); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.versionFilesToken() {
		return nil, fmt.Errorf("版本文件选择已变化，请重新查询")
	}
	v := &a.versionFiles
	s := a.current()
	if id == "navigation.files.open" && (args.Repository != "" && !a.catalogSessionMatches(s, args.Repository) || args.Worktree != "" && s.repo.Path != args.Worktree) {
		return nil, fmt.Errorf("仓库来源或工作区已变化，请重新打开版本文件选择")
	}
	env := versionfiles.Environment{ContextMatches: a.versionFileContext(s)}
	if s != nil && s.repo != nil {
		env.Current = versionfiles.Identity{Common: s.repo.Identity(), Worktree: s.repo.Path, Source: a.versionFileSource(s)}
		env.DefaultRevision = versionFileDefaultRevision(s)
	}
	req := versionfiles.Request{ID: id, Revision: args.Revision, Kind: args.Kind, Path: args.Path, HasRevision: args.Present["revision"], HasKind: args.Present["kind"]}
	if args.Query != nil {
		req.HasQuery, req.Query = true, *args.Query
	}
	plan, err := versionfiles.Prepare(v.State, env, req)
	if err != nil {
		return nil, err
	}
	p := &versionFilesStateIntent{plan: plan, before: a.versionFilesFact(), key: a.versionFilesIdentity(), owner: v.owner}
	if id == "navigation.files.open" {
		p.owner = s
	}
	if plan.StopRead && v.owner != nil {
		p.stopOwner = v.owner
		p.stopGeneration = v.owner.versionFilesJob.Seq
		p.stopRunning = v.owner.versionFilesJob.Busy
	}
	p.after = p.before
	candidate := versionFileState{State: plan.State, restoreList: v.restoreList, epoch: v.epoch, readEpoch: v.readEpoch}
	if plan.ResetPosition || plan.NewSession {
		candidate.restoreList = false
	}
	if p.plan.NewSession || p.stopRunning || p.before.RevisionDraft != plan.State.RevisionDraft {
		candidate.readEpoch++
	}
	p.after = versionFilesDataFact(candidate)
	if p.before != p.after || plan.NewSession || p.stopRunning {
		p.after.Epoch++
	}
	return &auxiliaryIntent{before: cmdkernel.Target{Facts: cmdkernel.Facts{versionFilesFact.Of(&p.before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{versionFilesFact.Of(&p.after)}}, versionFiles: p}, nil
}

func versionFilesDataFact(v versionFileState) versionFilesSummary {
	return versionFilesSummary{Common: v.Common, Worktree: v.Worktree, Source: v.Source, RevisionDraft: v.RevisionDraft, Query: v.Query, Kind: v.Kind, Selected: v.Selected, Revision: v.Revision, Snapshot: v.Snapshot, Open: v.Open, Loaded: v.Loaded, Restoring: v.restoreList, Count: v.CandidateCount(), Matched: v.Total, Row: v.Row, Epoch: v.epoch, ReadEpoch: v.readEpoch}
}

func (a *App) applyVersionFilesState(e *cmdexec.Execution, p *versionFilesStateIntent) error {
	if a.closing || !e.Kernel.Running() || a.versionFilesIdentity() != p.key {
		return fmt.Errorf("版本文件选择已变化，请重新查询")
	}
	if p.before == p.after && !p.stopRunning {
		if e.Result.CommandID == "navigation.files.open" {
			a.coordinatePanelClose(e, "navigator")
			a.coordinatePanelClose(e, "commands")
		}
		return nil
	}
	effects := []cmdkernel.Effect{{Kind: "version-files.changed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{versionFilesFact.Of(&p.before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{versionFilesFact.Of(&p.after)}}}}
	if p.stopRunning {
		before := cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&feature.TaskSummary{Name: "version-files", Generation: p.stopGeneration})}}
		if c := p.stopOwner.versionFilesJob.Command; c != nil {
			feature.TaskFact.In(before).ExecutionID = c.Execution.Result.RequestID
		}
		after := before.Clone()
		feature.TaskFact.In(after).Requested = true
		effects = append(effects, cmdkernel.Effect{Kind: "task.cancel.requested", Before: before, After: after})
	}
	err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
		if p.stopRunning && p.stopOwner.versionFilesJob.Seq == p.stopGeneration {
			p.stopOwner.versionFilesJob.Stop()
		}
		a.captureFilePickerReading()
		v := &a.versionFiles
		if p.plan.NewSession || v.Open != p.plan.State.Open || v.owner != p.owner {
			v.inputSession++
		}
		v.State, v.owner, v.epoch, v.readEpoch = p.plan.State, p.owner, p.after.Epoch, p.after.ReadEpoch
		v.restoreList = p.after.Restoring
		if p.plan.NewSession || p.plan.ResetPosition {
			v.readingVersion++
			v.position = stdwidgets.ListPosition{}
		}
		if e.Result.CommandID == "navigation.files.open" {
			v.focusQuery = v.Loaded
			v.focusRevision = !v.Loaded
			v.focusSerial++
		}
		if p.plan.RevealRow && v.Row >= 0 {
			v.revealSerial++
			v.revealIndex = v.Row
		}
		return a.uiStateToken()
	})
	if err != nil {
		return err
	}
	if e.Result.CommandID == "navigation.files.open" {
		a.coordinatePanelClose(e, "navigator")
		a.coordinatePanelClose(e, "commands")
	}
	return nil
}
