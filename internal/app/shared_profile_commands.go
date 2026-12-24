package app

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

type profileSummary struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	Key          string `json:"key"`
	AppliedKey   string `json:"appliedKey,omitempty"`
	Endpoint     string `json:"endpoint,omitempty"`
	ConnectionID string `json:"connectionId,omitempty"`
	Version      string `json:"verifiedVersion,omitempty"`
	Exists       bool   `json:"exists"`
	Completed    int    `json:"completed"`
	Total        int    `json:"total"`
}

var profileFact = cmdkernel.NewFact[profileSummary](140, "profile")

type profileVerification struct {
	connection string
	binding    *gitread.Binding
}
type sharedProfileIntent struct {
	store                           *repocatalog.Store
	id, kind, target, key, panelKey string
	firstGeneration, generation     uint64
	fromPanel, ownsDraft            bool
	before, next                    repocatalog.Catalog
	connection                      repocatalog.ConnectionProfile
	execution                       repocatalog.ExecutionProfile
	steps                           []profileVerification
	completed                       int
	fact                            profileSummary
}

func sharedProfileOf(e *cmdexec.Execution) *sharedProfileIntent {
	return cmdexec.ValueOf[sharedProfileIntent](e)
}

func sharedProfileCommand(id string) bool {
	switch id {
	case "connection.probe", "connection.configure", "connection.remove", "execution.configure", "execution.remove":
		return true
	}
	return false
}
func (a *App) sharedProfileDisabled() string {
	if a.closing {
		return "应用正在关闭"
	}
	if a.catalog.store == nil || a.catalog.err != "" {
		return "仓库目录不可用"
	}
	if a.catalog.job.Busy {
		return "请等待仓库验证结束，或关闭管理窗口取消"
	}
	if a.openJob.Busy || len(a.openQueue) > 0 {
		return "请等待仓库读取结束"
	}
	return ""
}
func (a *App) sharedProfilePanelKey(kind, target string) string {
	// Query/sort/list geometry and drafts of other profiles do not own this work.
	d, exists := a.catalog.panel.ProfileDrafts[profileKey(kind, target)]
	return cmdkernel.Key(struct {
		Open              bool
		Section, Selected string
		Exists            bool
		Draft             *profileDraft
	}{a.catalog.panel.Open, a.catalog.panel.Section, a.catalog.panel.ProfileSelected, exists, d})
}
func (a *App) sharedProfileKey(v *sharedProfileIntent) string {
	revision := uint64(0)
	if a.catalog.store != nil {
		revision = a.catalog.store.Snapshot().Revision
	}
	panel := ""
	if v.fromPanel {
		panel = a.sharedProfilePanelKey(v.kind, v.target)
	}
	return cmdkernel.Key(struct {
		Run, Panel string
		Revision   uint64
	}{a.commandRun(), panel, revision})
}
func sharedProfileFact(c repocatalog.Catalog, kind, id string) profileSummary {
	f := profileSummary{Kind: kind, ID: id}
	if kind == "connection" {
		p, ok := c.Connections[id]
		f.Exists = ok
		if ok {
			f.Key = cmdkernel.Key(p)
			f.AppliedKey = f.Key
			f.Endpoint = p.Endpoint()
		}
	} else {
		p, ok := c.Executions[id]
		f.Exists = ok
		if ok {
			f.Key = cmdkernel.Key(p)
			f.AppliedKey = f.Key
		}
	}
	return f
}
func (a *App) resolveSharedProfile(id string, args cmdexec.Args) (*sharedProfileIntent, error) {
	if !sharedProfileCommand(id) {
		return nil, fmt.Errorf("未知共享配置命令")
	}
	if reason := a.sharedProfileDisabled(); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.catalogPanelToken() {
		return nil, fmt.Errorf("仓库管理状态已变化，请重新查询")
	}
	v := &sharedProfileIntent{id: id, kind: "execution", target: profileTarget(args.Target), fromPanel: a.catalog.panel.Open, before: a.catalog.store.Snapshot(), firstGeneration: a.catalog.job.Seq + 1}
	v.store = a.catalog.store
	v.next = v.before.Clone()
	if id == "connection.configure" || id == "connection.probe" || id == "connection.remove" {
		v.kind = "connection"
	}
	activeKind, activeTarget := a.activeProfileDraft()
	visibleKind := a.catalog.panel.Section == "connections" && v.kind == "connection" || a.catalog.panel.Section == "executions" && v.kind == "execution"
	v.ownsDraft = v.fromPanel && visibleKind && activeKind == v.kind && activeTarget == v.target
	var err error
	switch id {
	case "connection.probe", "connection.configure":
		v.connection, err = a.connectionCandidate(args)
		if err != nil {
			return nil, err
		}
		if v.connection.ID == "" {
			v.connection.ID = "new"
			if id == "connection.configure" {
				v.connection.ID = repocatalog.NewProfileID("connection")
			}
		}
		if id == "connection.configure" {
			if err = v.next.PutConnection(v.connection); err != nil {
				return nil, err
			}
		}
		if id == "connection.probe" || connectionTargetChanged(v.before, v.connection) {
			cfg := gitread.SSHConfig{Host: v.connection.Host, User: v.connection.User, Port: v.connection.Port, Adapter: "ssh-native"}
			v.steps = append(v.steps, profileVerification{connection: v.connection.ID, binding: gitread.NewBinding(gitread.Executor{SSH: cfg})})
		}
	case "execution.configure":
		v.execution, err = a.executionCandidate(args)
		if err != nil {
			return nil, err
		}
		if v.execution.ID == "" {
			v.execution.ID = repocatalog.NewProfileID("execution")
		}
		if err = v.next.PutExecution(v.execution); err != nil {
			return nil, err
		}
		targets, err := v.before.ExecutionProbeTargets(v.execution, args.Connection)
		if err != nil {
			return nil, err
		}
		for _, target := range targets {
			exec := gitread.Executor{Executable: target.Git}
			if target.Host != "" {
				exec = gitread.Executor{SSH: gitread.SSHConfig{Host: target.Host, User: target.User, Port: target.Port, Git: target.Git, Python: target.Python, Adapter: target.Adapter}}
			}
			v.steps = append(v.steps, profileVerification{connection: target.ConnectionID, binding: gitread.NewBinding(exec)})
		}
	case "connection.remove":
		err = v.next.RemoveConnection(args.Target)
	case "execution.remove":
		err = v.next.RemoveExecution(args.Target)
	}
	if err != nil {
		return nil, err
	}
	if len(v.steps) > 0 && a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	idTarget := args.Target
	if v.kind == "connection" && v.connection.ID != "" {
		idTarget = v.connection.ID
	}
	if v.kind == "execution" && v.execution.ID != "" {
		idTarget = v.execution.ID
	}
	v.fact = sharedProfileFact(v.next, v.kind, idTarget)
	if id == "connection.probe" {
		v.fact = profileSummary{Kind: v.kind, ID: idTarget, Endpoint: v.connection.Endpoint(), Key: cmdkernel.Key(v.connection)}
	}
	prior := sharedProfileFact(v.before, v.kind, idTarget)
	v.fact.Exists = prior.Exists
	v.fact.AppliedKey = prior.AppliedKey
	v.fact.Total = len(v.steps)
	v.panelKey = a.sharedProfilePanelKey(v.kind, v.target)
	v.key = a.sharedProfileKey(v)
	return v, nil
}
func sharedProfileFence(v *sharedProfileIntent) cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "shared-profile", Generation: v.firstGeneration}}}
}
func (a *App) sharedProfileGuard(v *sharedProfileIntent) cmdkernel.Guard {
	if v == nil || a.closing || a.catalog.store == nil || a.catalog.store != v.store || a.sharedProfileKey(v) != v.key {
		return cmdkernel.Guard{}
	}
	return sharedProfileFence(v)
}
func (a *App) sharedProfileTaskGuard(v *sharedProfileIntent, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	live := a.sharedProfileGuard(v)
	if len(live.Requests) == 0 || j != &a.catalog.job || generation != v.generation || j.Seq != generation {
		return cmdkernel.Guard{}
	}
	live.Requests = append(live.Requests, cmdkernel.RequestFence{Lane: "shared-profile-job", Generation: generation})
	return live
}
func (a *App) newSharedProfileExecution(result cmdexec.Result, v *sharedProfileIntent) (*cmdexec.Execution, error) {
	var binding *gitread.Binding
	if len(v.steps) > 0 {
		binding = v.steps[0].binding
	}
	c := catalogExecutionFact(v.before)
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: cmdkernel.Target{Facts: cmdkernel.Facts{catalogFact.Of(&c), profileFact.Of(&v.fact)}}, Guard: sharedProfileFence(v), Binding: binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() {
		v.store = nil
		v.steps = nil
		v.before = repocatalog.Catalog{}
		v.next = repocatalog.Catalog{}
		v.connection = repocatalog.ConnectionProfile{}
		v.execution = repocatalog.ExecutionProfile{}
	}
	return e, nil
}
func (a *App) applySharedProfile(e *cmdexec.Execution) error {
	v := sharedProfileOf(e)
	if v == nil || !sharedProfileCommand(e.Result.CommandID) {
		return fmt.Errorf("缺少正式共享配置合同")
	}
	if len(a.sharedProfileGuard(v).Requests) == 0 {
		return fmt.Errorf("共享配置或草稿已变化，请重新查询")
	}
	if len(v.steps) == 0 {
		return a.publishSharedProfile(e)
	}
	a.catalog.check = nil
	a.catalog.fromPanel = v.fromPanel
	return a.startSharedProfileVerification(e)
}
func (a *App) startSharedProfileVerification(e *cmdexec.Execution) error {
	v := sharedProfileOf(e)
	if len(a.sharedProfileGuard(v).Requests) == 0 {
		e.Kernel.Cancel("superseded", "共享配置或草稿已变化")
		return nil
	}
	if v.completed >= len(v.steps) {
		return a.publishSharedProfile(e)
	}
	step := v.steps[v.completed]
	v.generation = a.catalog.job.Seq + 1
	exec := step.binding.Executor()
	location := ""
	if exec.SSH.Host != "" {
		location = exec.SSH.ID()
	}
	a.runTask(e, a.commands.activeTask, &a.catalog.job, location, "profile-verify", taskResources{binding: step.binding, executor: exec}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		version := ""
		if exec.SSH.Host != "" {
			info, err := gitread.ProbeSSH(ctx, exec.SSH)
			if err != nil {
				return nil, err
			}
			version = info.GitVersion
		} else {
			info, err := gitread.ProbeExecutable(ctx, exec.Executable)
			if err != nil {
				return nil, err
			}
			version = info.Version
		}
		return func() {
			live := a.sharedProfileTaskGuard(v, &a.catalog.job, v.generation)
			before := v.fact
			after := before
			after.Version = version
			after.ConnectionID = step.connection
			after.Endpoint = location
			after.Completed = v.completed + 1
			if err := a.commitSharedProfile(e, live, []cmdkernel.Effect{{Kind: v.kind + ".probed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{profileFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{profileFact.Of(&after)}}}}, func() cmdkernel.StateToken {
				v.completed++
				v.fact = after
				a.catalog.check = &profileCheck{Kind: v.kind, Target: after.ID, Version: version}
				return a.uiStateToken()
			}); err != nil {
				a.executionConfigurationFailure(e, &a.catalog.job, err)
				return
			}
			if !e.Kernel.Running() {
				return
			}
			if err := a.startSharedProfileVerification(e); err != nil {
				a.executionConfigurationFailure(e, &a.catalog.job, err)
			}
		}, nil
	})
	return nil
}
func (a *App) commitSharedProfile(e *cmdexec.Execution, live cmdkernel.Guard, effects []cmdkernel.Effect, swap func() cmdkernel.StateToken) error {
	if len(live.Requests) == 0 {
		e.Kernel.Cancel("superseded", "共享配置或草稿已变化")
		return nil
	}
	if task := a.commands.activeTask; task != nil && task.Execution == e {
		return task.Kernel.Commit(live, effects, swap)
	}
	return e.Kernel.Commit(live, effects, swap)
}
func (a *App) publishSharedProfile(e *cmdexec.Execution) error {
	v := sharedProfileOf(e)
	if v.id == "connection.probe" {
		return nil
	}
	live := a.sharedProfileGuard(v)
	if len(live.Requests) == 0 {
		e.Kernel.Cancel("superseded", "共享配置或草稿已变化")
		return nil
	}
	if task := a.commands.activeTask; task != nil && task.Execution == e {
		live = a.sharedProfileTaskGuard(v, &a.catalog.job, v.generation)
	}
	if len(live.Requests) == 0 {
		e.Kernel.Cancel("superseded", "共享配置任务已变化")
		return nil
	}
	beforeCatalog := catalogExecutionFact(v.before)
	if err := a.catalog.store.Update(v.before.Revision, nil, func(c *repocatalog.Catalog) error { *c = v.next.Clone(); return nil }); err != nil {
		failure := &configurationWriteError{code: "catalog_save_failed", cause: err}
		a.executionConfigurationFailure(e, nil, failure)
		return failure
	}
	afterCatalog := catalogExecutionFact(a.catalog.store.Snapshot())
	before := sharedProfileFact(v.before, v.kind, v.fact.ID)
	after := v.fact
	after.Exists = true
	after.AppliedKey = after.Key
	removing := v.id == "connection.remove" || v.id == "execution.remove"
	kind := v.kind + ".configured"
	if removing {
		kind = v.kind + ".removed"
		after = sharedProfileFact(v.next, v.kind, v.target)
	}
	effects := []cmdkernel.Effect{}
	if beforeCatalog != afterCatalog {
		effects = append(effects, cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{catalogFact.Of(&beforeCatalog), profileFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{catalogFact.Of(&afterCatalog), profileFact.Of(&after)}}})
	}
	// Only the captured panel owns draft cleanup/selection. Background commands
	// never submit or discard an unrelated management draft.
	ownPanel := (v.ownsDraft || removing) && a.sharedProfilePanelKey(v.kind, v.target) == v.panelKey
	panelBefore := catalogPanelFact(a.catalog.panel.State, a.catalog.panel.Drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch)
	if ownPanel {
		nextState := a.catalog.panel.State
		drafts := cloneProfileDrafts(a.catalog.panel.ProfileDrafts)
		delete(drafts, profileKey(v.kind, v.target))
		if removing {
			if nextState.ProfileSelected == profileKey(v.kind, v.target) {
				nextState.ProfileSelected = profileKey(v.kind, "new")
			}
		} else {
			nextState.ProfileSelected = profileKey(v.kind, after.ID)
		}
		panelAfter := catalogPanelFact(nextState, a.catalog.panel.Drafts, drafts, a.catalog.panelEpoch+1)
		ownPanel = panelBefore.Key != panelAfter.Key
		if ownPanel {
			effects = append(effects, cmdkernel.Effect{Kind: "catalog.panel.changed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&panelBefore)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&panelAfter)}}})
		}
	}
	if len(effects) == 0 {
		return nil
	}
	return a.commitSharedProfile(e, live, effects, func() cmdkernel.StateToken {
		if ownPanel {
			a.catalog.inputSession++
			delete(a.catalog.panel.ProfileDrafts, profileKey(v.kind, v.target))
			if removing {
				if a.catalog.panel.ProfileSelected == profileKey(v.kind, v.target) {
					a.catalog.panel.ProfileSelected = profileKey(v.kind, "new")
				}
			} else {
				a.catalog.panel.ProfileSelected = profileKey(v.kind, after.ID)
			}
			a.catalog.panelEpoch++
		}
		if removing && a.catalog.check != nil && a.catalog.check.Kind == v.kind && a.catalog.check.Target == v.target {
			a.catalog.check = nil
		}
		a.navigator.dirty = true
		return a.uiStateToken()
	})
}
func (a *App) retireSharedProfiles(current *cmdexec.Execution) {
	for _, e := range a.commands.executions {
		if e == current || sharedProfileOf(e) == nil || !e.Kernel.Running() || len(a.sharedProfileGuard(sharedProfileOf(e)).Requests) > 0 {
			continue
		}
		e.Kernel.Cancel("superseded", "共享配置或草稿已变化")
		if a.catalog.job.Command != nil && a.catalog.job.Command.Execution == e {
			a.catalog.job.Stop()
		}
	}
}
