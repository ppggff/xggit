package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/stdwidgets"
	"xggit/internal/versionfiles"
)

type versionFilesLoadIntent struct {
	owner                            *session
	origin                           *page
	guard                            cmdkernel.Guard
	key                              string
	initial                          versionfiles.State
	before, requested                versionFilesSummary
	generation                       uint64
	restoreRevision, restoreSelected string
}

func (a *App) resolveVersionFilesLoad(args cmdexec.Args) (*readLifecycleIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if reason := a.versionFileCommandDisabled("navigation.files.load"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.versionFilesToken() {
		return nil, fmt.Errorf("版本文件选择已变化，请重新查询")
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	s := a.versionFiles.owner
	p := s.current()
	state, err := versionfiles.PrepareRead(a.versionFiles.State)
	if err != nil {
		return nil, err
	}
	binding, err := a.bindingForTask(a.executionForLocation(s.repo.Location()))
	if err != nil {
		return nil, err
	}
	guard := a.historyOwnerGuard(s, p)
	v := &versionFilesLoadIntent{owner: s, origin: p, guard: guard, key: a.versionFilesIdentity(), initial: state, before: a.versionFilesFact(), generation: s.versionFilesJob.Seq + 1, restoreRevision: a.versionFiles.Revision, restoreSelected: a.versionFiles.Selected}
	v.requested = versionFilesDataFact(versionFileState{State: state, restoreList: a.versionFiles.restoreList, epoch: a.versionFiles.epoch + 1, readEpoch: a.versionFiles.readEpoch + 1})
	return &readLifecycleIntent{id: "navigation.files.load", route: "navigation.files.load", args: args, location: s.repo.Location(), owner: s, origin: p, guard: guard, originGuard: guard, binding: binding, versionFilesLoad: v, state: feature.LifecycleSummary{Operation: "navigation.files.load", Phase: "requested", Location: s.repo.Location()}}, nil
}

func (a *App) versionFilesLoadGuard(v *versionFilesLoadIntent, generation uint64) cmdkernel.Guard {
	if v == nil || v.owner == nil || v.origin == nil || a.closing || generation != v.generation || v.owner.versionFilesJob.Seq != generation || !a.versionFiles.Open || !a.versionFileContext(v.owner) || a.versionFiles.readEpoch != v.requested.ReadEpoch || a.versionFiles.RevisionDraft != v.initial.RevisionDraft {
		return invalidLifecycleGuard()
	}
	live := a.liveOpenPageGuard(v.owner, v.origin)
	if !v.guard.Matches(live) {
		return invalidLifecycleGuard()
	}
	live.Requests = []cmdkernel.RequestFence{{Lane: "version-files-load", Generation: generation}, {Lane: "version-files-data", Generation: a.versionFiles.readEpoch}}
	return live
}

func (a *App) applyVersionFilesLoad(e *cmdexec.Execution) error {
	v := lifecycleOf(e).versionFilesLoad
	if a.versionFilesIdentity() != v.key || !v.guard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) {
		return fmt.Errorf("版本文件选择已变化，请重新查询")
	}
	before := cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{versionFilesFact.Of(&v.before)}}
	after := cmdkernel.Target{Owner: v.guard.Owner, Facts: cmdkernel.Facts{versionFilesFact.Of(&v.requested)}}
	if err := e.Kernel.Commit(a.liveOpenPageGuard(v.owner, v.origin), []cmdkernel.Effect{{Kind: "version-files.read.requested", Before: before, After: after}}, func() cmdkernel.StateToken {
		a.versionFiles.State = v.initial
		a.versionFiles.epoch, a.versionFiles.readEpoch = v.requested.Epoch, v.requested.ReadEpoch
		return a.uiStateToken()
	}); err != nil {
		return err
	}
	r := v.owner.repo
	draft, common, work, source := v.initial.RevisionDraft, v.initial.Common, v.initial.Worktree, v.initial.Source
	a.taskRepo(&v.owner.versionFilesJob, r, "load-version-files", func(ctx context.Context) (func(), error) {
		revision, err := r.Resolve(ctx, draft)
		if err != nil {
			return nil, err
		}
		files, err := r.Tree(ctx, revision)
		if err != nil {
			return nil, err
		}
		candidates, key, err := prepareVersionFilesSnapshot(ctx, files, common, work, source, revision)
		if err != nil {
			return nil, err
		}
		snapshot := versionfiles.Snapshot{Revision: revision, Key: key, Candidates: candidates}
		return func() { a.commitVersionFilesLoad(e, snapshot) }, nil
	})
	return nil
}

func (a *App) commitVersionFilesLoad(e *cmdexec.Execution, snapshot versionfiles.Snapshot) {
	v, task := lifecycleOf(e).versionFilesLoad, a.commands.activeTask
	if task == nil || task.Execution != e {
		return
	}
	live := a.versionFilesLoadGuard(v, v.generation)
	if !task.Kernel.Guard.Matches(live) {
		task.Override = "canceled"
		return
	}
	// Query/kind are reading preferences, not the immutable Git request. Typing
	// them while the tree is read applies the new filter to the same fixed tree.
	prepared := versionfiles.Install(a.versionFiles.State, snapshot)
	before := a.versionFilesFact()
	after := versionFilesDataFact(versionFileState{State: prepared, epoch: a.versionFiles.epoch + 1, readEpoch: a.versionFiles.readEpoch})
	err := task.Kernel.Commit(live, []cmdkernel.Effect{{Kind: "version-files.loaded", Before: cmdkernel.Target{Owner: live.Owner, Facts: cmdkernel.Facts{versionFilesFact.Of(&before)}}, After: cmdkernel.Target{Owner: live.Owner, Facts: cmdkernel.Facts{versionFilesFact.Of(&after)}}}}, func() cmdkernel.StateToken {
		picker := &a.versionFiles
		picker.State, picker.epoch = prepared, after.Epoch
		picker.focusQuery = true
		picker.focusRevision = false
		picker.focusSerial++
		picker.readingVersion++
		if !(picker.restoreList && snapshot.Revision == v.restoreRevision && picker.Selected == v.restoreSelected) {
			picker.position = stdwidgets.ListPosition{}
			if picker.Row >= 0 {
				picker.revealSerial++
				picker.revealIndex = picker.Row
			}
		}
		picker.restoreList = false
		return a.uiStateToken()
	})
	if err != nil {
		a.commandContentFailure(err)
	}
}
