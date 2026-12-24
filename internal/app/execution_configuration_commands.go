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

type catalogSummary struct {
	EntryName          string `json:"entryName,omitempty"`
	EntryGroup         string `json:"entryGroup,omitempty"`
	EntryFavorite      bool   `json:"entryFavorite,omitempty"`
	ExecutionProfileID string `json:"executionProfileId,omitempty"`
	EntryID            string `json:"entryId,omitempty"`
	SourceID           string `json:"sourceId,omitempty"`
	Archived           bool   `json:"archived,omitempty"`
	Key                string `json:"key"`
	Revision           uint64 `json:"revision"`
	ApplicationGit     string `json:"applicationGit"`
	Sort               string `json:"sort"`
}

var catalogFact = cmdkernel.NewFact[catalogSummary](150, "catalog")

type executionConfigurationSummary struct {
	Configured      string `json:"configuredExecutable"`
	Candidate       string `json:"candidateExecutable"`
	Path            string `json:"verifiedPath,omitempty"`
	Version         string `json:"verifiedVersion,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	AppliedKey      string `json:"appliedSettingsKey,omitempty"`
	DraftKey        string `json:"draftKey,omitempty"`
	SettingsSession uint64 `json:"settingsSession"`
	DialogSession   uint64 `json:"dialogSession"`
	SettingsVisible bool   `json:"settingsVisible"`
}

var executionConfigurationFact = cmdkernel.NewFact[executionConfigurationSummary](160, "executionConfiguration")

// Configuration verification owns an application task, independent of whatever
// repository happens to be foreground when a result arrives.
type executionConfigurationIntent struct {
	id, value, key   string
	generation       uint64
	settings, dialog bool
	draft            readingPrefs
	cfg              gitread.SSHConfig
	binding          *gitread.Binding
	before           executionConfigurationSummary
}

func configurationOf(e *cmdexec.Execution) *executionConfigurationIntent {
	return cmdexec.ValueOf[executionConfigurationIntent](e)
}

type configurationWriteError struct {
	code  string
	cause error
}

func (e *configurationWriteError) Error() string { return e.cause.Error() }

func catalogExecutionFact(c repocatalog.Catalog) catalogSummary {
	return catalogSummary{Key: cmdkernel.Key(c), Revision: c.Revision, ApplicationGit: c.Executions[repocatalog.LocalDefaultExecution].Git, Sort: c.Sort}
}

func executionConfigurationCommand(id string) bool {
	switch id {
	case "git.probe", "git.configure", "settings.apply", "repo.ssh.probe":
		return true
	}
	return false
}
func (a *App) executionConfigurationDisabled(id string) string {
	if a.closing {
		return "应用正在关闭"
	}
	if id == "repo.ssh.probe" {
		if a.sshProbe.Busy {
			return "请等待 SSH 测试结束，或先取消"
		}
	} else if a.git.job.Busy {
		return "请等待 Git 探测结束，或先取消"
	}
	if id == "settings.apply" && !a.settings {
		return "请先打开设置"
	}
	needsWindow := id != "settings.apply"
	if id == "settings.apply" {
		value, err := gitread.NormalizeExecutable(a.settingsDraft.GitExecutable)
		needsWindow = err != nil || value != a.prefs.GitExecutable
	}
	if needsWindow && a.win == nil && a.uiPost == nil {
		return "此命令需要应用窗口"
	}
	return ""
}
func (a *App) executionConfigurationFact() executionConfigurationSummary {
	f := executionConfigurationSummary{Configured: a.prefs.GitExecutable, Candidate: a.git.candidate, AppliedKey: cmdkernel.Key(settingsDraftFor(a.prefs)), DraftKey: a.settingsDraftKey(a.settingsDraft, a.numberDrafts), SettingsSession: a.settingsSession, DialogSession: a.sshDialogSession, SettingsVisible: a.settings}
	if a.git.probe != nil {
		f.Path, f.Version = a.git.probe.Path, a.git.probe.Version
	}
	return f
}
func (a *App) executionConfigurationKey(v *executionConfigurationIntent) string {
	if v.id == "repo.ssh.probe" {
		if v.dialog {
			return cmdkernel.Key(struct {
				Run     string
				Session uint64
				Draft   sshOpenState
			}{a.commandRun(), a.sshDialogSession, a.ssh})
		}
		return a.commandRun()
	}
	// Navigation, MRU and unrelated non-reading preferences can change while a
	// probe runs. They are merged from the current owner at installation.
	f := a.executionConfigurationFact()
	if !v.settings {
		f.DraftKey = ""
		f.SettingsSession = 0
		f.SettingsVisible = false
	}
	f.DialogSession = 0
	f.Candidate, f.Path, f.Version = "", "", ""
	return cmdkernel.Key(struct {
		Run  string
		Fact executionConfigurationSummary
	}{a.commandRun(), f})
}
func (a *App) resolveExecutionConfiguration(id string, args cmdexec.Args) (*executionConfigurationIntent, error) {
	if reason := a.executionConfigurationDisabled(id); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if id == "settings.apply" {
		if _, ok := parseAutoLimit(a.settingsDraft.autoLimitText, a.prefs.Language); !ok {
			return nil, fmt.Errorf("提交上限格式无效")
		}
		if !a.settingsDraft.avatars().DirectoryValid() {
			return nil, fmt.Errorf("请填写头像文件夹的绝对路径")
		}
		for _, number := range a.numberDrafts {
			if number != nil && number.Initialized && !number.Valid {
				return nil, fmt.Errorf("请完成数字输入，并保持在允许范围内")
			}
		}
	}
	v := &executionConfigurationIntent{id: id, before: a.executionConfigurationFact()}
	if id == "repo.ssh.probe" {
		var err error
		v.cfg, _, err = sshArguments(args)
		if err != nil {
			return nil, err
		}
		v.dialog = a.ssh.Open
		v.generation = a.sshProbe.Seq + 1
		x := a.gitExecutor()
		x.SSH = v.cfg
		v.binding, err = a.bindingForTask(x)
		if err != nil {
			return nil, err
		}
		v.before.Endpoint, v.before.Candidate, v.before.Path, v.before.Version = "", "", "", ""
		if a.sshProbeFor.Host != "" {
			v.before.Endpoint = a.sshProbeFor.ID()
		}
		if a.sshProbeInfo != nil {
			v.before.Version = a.sshProbeInfo.GitVersion
		}
	} else {
		v.settings = id == "settings.apply"
		v.value = a.prefs.GitExecutable
		if id == "settings.apply" {
			v.draft = cloneReadingPrefs(a.settingsDraft)
			v.value = v.draft.GitExecutable
		}
		if args.Executable != nil {
			v.value = *args.Executable
		}
		if id == "git.configure" && args.Executable == nil {
			return nil, fmt.Errorf("请提供 Git 可执行文件")
		}
		var err error
		v.value, err = gitread.NormalizeExecutable(v.value)
		if err != nil {
			return nil, err
		}
		v.generation = a.git.job.Seq + 1
		if id == "settings.apply" && v.value == a.prefs.GitExecutable {
			v.generation = a.git.job.Seq
		}
		v.binding = gitread.NewBinding(gitread.Executor{Executable: v.value})
	}
	if (id != "settings.apply" || v.value != a.prefs.GitExecutable) && a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	v.key = a.executionConfigurationKey(v)
	return v, nil
}
func (a *App) executionConfigurationGuard(v *executionConfigurationIntent) cmdkernel.Guard {
	if v == nil || a.closing || a.executionConfigurationKey(v) != v.key {
		return cmdkernel.Guard{}
	}
	j := &a.git.job
	if v.id == "repo.ssh.probe" {
		j = &a.sshProbe
	}
	if j.Seq != v.generation {
		return cmdkernel.Guard{}
	}
	return executionConfigurationFence(v.generation)
}
func executionConfigurationFence(generation uint64) cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "execution-configuration", Generation: generation}}}
}
func (a *App) newExecutionConfigurationExecution(result cmdexec.Result, v *executionConfigurationIntent) (*cmdexec.Execution, error) {
	target := v.before
	if v.id != "repo.ssh.probe" {
		target.Candidate = v.value
	} else {
		target.Endpoint = v.cfg.ID()
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: cmdkernel.Target{Facts: cmdkernel.Facts{executionConfigurationFact.Of(&target)}}, Guard: executionConfigurationFence(v.generation), Binding: v.binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.draft = readingPrefs{}; v.binding = nil; v.cfg = gitread.SSHConfig{} }
	return e, nil
}
func (a *App) applyExecutionConfiguration(e *cmdexec.Execution) error {
	v := configurationOf(e)
	if a.executionConfigurationKey(v) != v.key || a.closing {
		return fmt.Errorf("执行配置或草稿已变化，请重新查询")
	}
	if v.id == "settings.apply" && v.value == a.prefs.GitExecutable {
		// No process is required, but the same formal publication contract is.
		err := a.publishExecutionConfiguration(e, nil, nil)
		if err != nil {
			a.executionConfigurationFailure(e, nil, err)
		}
		return err
	}
	j := &a.git.job
	operation, location := "probe-git", ""
	if v.id == "repo.ssh.probe" {
		j = &a.sshProbe
		operation, location = "probe-ssh", v.cfg.ID()
		a.sshProbeInfo = nil
		a.sshProbeFor = v.cfg
		a.sshProbeFromDialog = v.dialog
	} else {
		a.git.candidate, a.git.mode, a.git.probe = v.value, "probe", nil
		if v.id == "git.configure" {
			a.git.mode = "configure"
		}
		if v.id == "settings.apply" {
			a.git.mode = "settings"
		}
	}
	if j.Busy || j.Seq+1 != v.generation {
		return fmt.Errorf("探测任务已变化，请重新查询")
	}
	binding, value, cfg := v.binding, v.value, v.cfg
	a.runTask(e, a.commands.activeTask, j, location, operation, taskResources{binding: binding, executor: binding.Executor()}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		if v.id == "repo.ssh.probe" {
			info, err := gitread.ProbeSSH(ctx, cfg)
			if err != nil {
				return nil, err
			}
			return func() {
				if err := a.publishExecutionConfiguration(e, nil, &info); err != nil {
					a.executionConfigurationFailure(e, j, err)
				}
			}, nil
		}
		info, err := gitread.ProbeExecutable(ctx, value)
		if err != nil {
			return nil, err
		}
		return func() {
			if err := a.publishExecutionConfiguration(e, &info, nil); err != nil {
				a.executionConfigurationFailure(e, j, err)
			}
		}, nil
	})
	return nil
}
func (a *App) executionConfigurationFailure(e *cmdexec.Execution, j *cmdexec.Slot, err error) {
	if j != nil {
		j.Completed, j.Result, j.Err = false, "error", err.Error()
	}
	if task := a.commands.activeTask; task != nil && task.Execution == e {
		task.Override = "error"
	}
	code := "execution_failed"
	if failure, ok := err.(*configurationWriteError); ok {
		code = failure.code
	}
	e.Fail(code, err.Error())
}

// A successful probe is a real prefix even if a later settings write fails.
// Publishing it never implies that the candidate configuration was applied.
func (a *App) publishExecutionConfiguration(e *cmdexec.Execution, info *gitread.Executor, remote *gitread.Capabilities) error {
	v := configurationOf(e)
	live := a.executionConfigurationGuard(v)
	if len(live.Requests) == 0 {
		e.Kernel.Cancel("superseded", "执行配置或草稿已变化")
		return nil
	}
	before := a.executionConfigurationFact()
	if v.id == "repo.ssh.probe" {
		before.Candidate, before.Path, before.Version = "", "", ""
		before.Endpoint = a.sshProbeFor.ID()
		if a.sshProbeInfo != nil {
			before.Version = a.sshProbeInfo.GitVersion
		}
	}
	observed := before
	if info != nil {
		observed.Candidate = v.value
	}
	if info != nil || remote != nil {
		kind := "git.probed"
		if info != nil {
			observed.Path, observed.Version = info.Path, info.Version
		}
		if remote != nil {
			kind = "ssh.probed"
			observed.Endpoint, observed.Version = v.cfg.ID(), remote.GitVersion
		}
		err := a.commitExecutionConfiguration(e, live, []cmdkernel.Effect{{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{executionConfigurationFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{executionConfigurationFact.Of(&observed)}}}}, func() cmdkernel.StateToken {
			if info != nil {
				x := *info
				a.git.probe = &x
				if info.Executable == a.prefs.GitExecutable {
					y := *info
					a.git.active = &y
				}
			}
			if remote != nil {
				x := *remote
				a.sshProbeInfo = &x
			}
			return a.uiStateToken()
		})
		if err != nil {
			return err
		}
		if info != nil {
			e.Result.Data = *info
		}
		if remote != nil {
			e.Result.Data = *remote
		}
	}
	if v.id != "git.configure" && v.id != "settings.apply" {
		return nil
	}
	candidate := a.prefs
	kind := "git.configured"
	if v.id == "settings.apply" {
		candidate = readingSettings(candidate, v.draft)
		kind = "settings.applied"
	}
	candidate.GitExecutable = v.value
	required := []string{kind}
	if v.id == "settings.apply" {
		required = append(required, "settings.closed")
	}
	if a.catalog.store != nil {
		required = append(required, "catalog.execution.synced")
	}
	if err := e.Kernel.RequireEffects(required...); err != nil {
		return err
	}
	if err := a.persistPrefs(candidate); err != nil {
		return &configurationWriteError{code: "settings_save_failed", cause: fmt.Errorf("保存设置失败：%w", err)}
	}
	after := observed
	after.Configured = v.value
	after.AppliedKey = cmdkernel.Key(settingsDraftFor(candidate))
	if v.id == "settings.apply" {
		after.SettingsVisible = false
		after.SettingsSession++
	}
	effects := []cmdkernel.Effect{{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{executionConfigurationFact.Of(&observed)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{executionConfigurationFact.Of(&after)}}}}
	if v.id == "settings.apply" {
		effects = append(effects, cmdkernel.Effect{Kind: "settings.closed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "settings", Visible: true, SettingsSession: v.before.SettingsSession})}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "settings", Visible: false, SettingsSession: after.SettingsSession})}}})
	}
	err := a.commitExecutionConfiguration(e, live, effects, func() cmdkernel.StateToken {
		if v.id == "settings.apply" {
			for _, s := range a.sessions.All() {
				a.initializeSessionReadingOptions(s)
			}
		}
		a.prefs = candidate
		if info != nil {
			x := *info
			a.git.active = &x
		}
		if v.id == "settings.apply" {
			a.settings = false
			a.settingsSession = after.SettingsSession
		}
		return a.uiStateToken()
	})
	if err != nil {
		return err
	}
	if v.id == "settings.apply" {
		a.syncReadingSettings()
	}
	if a.catalog.store != nil {
		beforeCatalog := a.catalog.store.Snapshot()
		currentDefault, exists := beforeCatalog.Executions[repocatalog.LocalDefaultExecution]
		if exists && currentDefault.Git == v.value {
			return nil
		}
		if err := a.catalog.store.Update(beforeCatalog.Revision, nil, func(c *repocatalog.Catalog) error { return c.SetApplicationGit(v.value) }); err != nil {
			a.catalogFailure(err)
			return &configurationWriteError{code: "catalog_save_failed", cause: err}
		}
		if a.error == a.catalog.message {
			a.error = ""
		}
		a.catalog.message, a.catalog.err = "", ""
		afterCatalog := a.catalog.store.Snapshot()
		if beforeCatalog.Revision != afterCatalog.Revision {
			b, z := catalogExecutionFact(beforeCatalog), catalogExecutionFact(afterCatalog)
			// This completion follows our own saved preference swap. Its target is the
			// same task lane; it must not re-evaluate the pre-swap settings identity.
			if err := a.commitExecutionConfiguration(e, live, []cmdkernel.Effect{{Kind: "catalog.execution.synced", Before: cmdkernel.Target{Facts: cmdkernel.Facts{catalogFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{catalogFact.Of(&z)}}}}, func() cmdkernel.StateToken { return a.uiStateToken() }); err != nil {
				return err
			}
		}
	}

	return nil
}
func (a *App) commitExecutionConfiguration(e *cmdexec.Execution, live cmdkernel.Guard, effects []cmdkernel.Effect, swap func() cmdkernel.StateToken) error {
	if task := a.commands.activeTask; task != nil && task.Execution == e {
		return task.Kernel.Commit(live, effects, swap)
	}
	return e.Kernel.Commit(live, effects, swap)
}
func (a *App) retireExecutionConfiguration(current *cmdexec.Execution) {
	for _, e := range a.commands.executions {
		if e == current || configurationOf(e) == nil || !e.Kernel.Running() || a.executionConfigurationKey(configurationOf(e)) == configurationOf(e).key {
			continue
		}
		e.Kernel.Cancel("superseded", "执行配置或草稿已变化")
		for _, ref := range a.commandJobRefs() {
			if ref.job.Command != nil && ref.job.Command.Execution == e {
				ref.job.Stop()
			}
		}
	}
}

// Startup verification is a system read of the applied executable, never a
// restored user command or a pending settings draft submission.
func (a *App) verifyStartupGit() {
	value := a.prefs.GitExecutable
	a.git.candidate, a.git.mode, a.git.probe = value, "startup", nil
	a.fileTask(&a.git.job, "verify-startup-git", func(ctx context.Context) (func(), error) {
		info, err := gitread.ProbeExecutable(ctx, value)
		if err != nil {
			return nil, err
		}
		return func() {
			if !a.closing && a.prefs.GitExecutable == value {
				a.git.active = &info
				a.git.probe = &info
			}
		}, nil
	})
}
