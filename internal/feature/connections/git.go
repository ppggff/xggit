package connections

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Modes say why a program is verified.
const (
	probeMode     = "probe"
	configureMode = "configure"
	settingsMode  = "settings"
)

// Change is what a command saves once the program it names has been verified.
type Change struct {
	Kind   string // of its effect
	Closes bool   // the settings window closes with it
	Save   func(executable string) (Written, error)
}

type ProgramRequest struct {
	Executable *string `json:"executable,omitempty"`
}

func prepareProbe(h Host, args ProgramRequest) (feature.Intent[Host], error) {
	if reason := unavailable(h, probeCommand); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	value := h.Settings().Git()
	if args.Executable != nil {
		value = *args.Executable
	}
	return verify(h, probeMode, value, nil)
}

func prepareConfigure(h Host, args ProgramRequest) (feature.Intent[Host], error) {
	if reason := unavailable(h, configureCommand); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.Executable == nil {
		return nil, fmt.Errorf("请提供 Git 可执行文件")
	}
	return verify(h, configureMode, *args.Executable, &Change{Kind: "git.configured", Save: h.Settings().SaveGit})
}

func prepareSettings(h Host, _ struct{}) (feature.Intent[Host], error) {
	change, err := h.Settings().Pending()
	if err != nil {
		return nil, err
	}
	return ApplySettings(h, change)
}

// ApplySettings saves the settings that the window shows, after verifying the
// program they name if it is another one.
func ApplySettings(h Host, change Change) (feature.Intent[Host], error) {
	if reason := unavailable(h, SettingsCommand); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return verify(h, settingsMode, h.Settings().Form().Git, &change)
}

// verification is a command that runs a Git program to see whether it works, and
// may then save something that uses it.
type verification struct {
	h          Host
	mode       string
	value      string
	change     *Change
	settings   settingsIdentity
	generation uint64
	tests      bool // the program has to run first
	binding    *gitread.Binding
	before     ProgramSummary
	answer     feature.Answer
}

// settingsIdentity are the settings that a verification is for. Navigation,
// recent items and other preferences may change while it runs; saving merges
// them.
type settingsIdentity struct {
	program, applied string
	form             SettingsForm // when it saves what the window shows
}

func verify(h Host, mode, value string, change *Change) (*verification, error) {
	value, err := gitread.NormalizeExecutable(value)
	if err != nil {
		return nil, err
	}
	v := &verification{h: h, mode: mode, value: value, change: change, before: Describe(h), generation: h.Connections().git.Seq, tests: mode != settingsMode || value != h.Settings().Git()}
	if v.tests {
		v.generation++
	}
	v.binding = gitread.NewBinding(gitread.Executor{Executable: value})
	v.settings = v.identity()
	return v, nil
}

func (v *verification) identity() settingsIdentity {
	settings := v.h.Settings()
	id := settingsIdentity{program: settings.Git(), applied: settings.Key()}
	if v.mode == settingsMode {
		id.form = settings.Form()
	}
	return id
}

func (v *verification) owner() (feature.Answer, *cmdexec.Slot) {
	return v.answer, &v.h.Connections().git
}

func (v *verification) valid() bool     { return v.identity() == v.settings }
func (v *verification) changed() string { return "执行配置或草稿已变化" }

// fence is what the tests of programs and of servers belong to.
func fence(generation uint64) cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "execution-configuration", Generation: generation}}}
}

func (v *verification) Start(h Host) (feature.Start, error) {
	target := v.before
	target.Candidate = v.value
	return feature.Start{Target: programTarget(target), Guard: fence(v.generation), Binding: v.binding, Release: func() {
		h.Connections().ended(v)
		v.binding, v.change = nil, nil
	}}, nil
}

func (v *verification) TaskGuard(generation uint64) cmdkernel.Guard {
	if v.h.Closing() || !v.valid() || generation != v.generation || v.h.Connections().git.Seq != generation {
		return feature.Gone()
	}
	return fence(generation)
}

func (v *verification) Apply(h Host, e *cmdexec.Execution) error {
	c := h.Connections()
	v.answer = h.CommandWork().Answer(e)
	if h.Closing() || !v.valid() {
		return fmt.Errorf("执行配置或草稿已变化，请重新查询")
	}
	if !v.tests {
		err := v.publish(v.answer, e, nil)
		if err != nil {
			fail(v.answer, err)
		}
		return err
	}
	if c.git.Busy || c.git.Seq+1 != v.generation {
		return fmt.Errorf("探测任务已变化，请重新查询")
	}
	c.State = c.State.trying(v.mode, v.value)
	c.began(v)
	value := v.value
	h.CommandWork().Worker(e, &c.git)(feature.Work{Name: "probe-git", Binding: v.binding, Do: func(ctx context.Context) (func(feature.Answer), error) {
		info, err := gitread.ProbeExecutable(ctx, value)
		if err != nil {
			return nil, err
		}
		return func(answer feature.Answer) {
			if err := v.publish(answer, e, &info); err != nil {
				fail(answer, err)
			}
		}, nil
	}})
	return nil
}

// publish records what the test found, and then saves the change. What was found
// stays even if the change cannot be saved: it does not say that the program is
// in use.
func (v *verification) publish(answer feature.Answer, e *cmdexec.Execution, info *gitread.Executor) error {
	h, c := v.h, v.h.Connections()
	if h.Closing() || !v.valid() || c.git.Seq != v.generation {
		answer.Cancel("superseded", v.changed())
		return nil
	}
	seen := currentSettings(h)
	before := c.State.program(seen)
	if info != nil {
		next := c.State.tried(*info, seen.program)
		found := next.program(seen)
		if err := answer.Commit([]cmdkernel.Effect{{Kind: "git.probed", Before: programTarget(before), After: programTarget(found)}}, func() {
			c.State = next
		}); err != nil {
			return err
		}
		answer.Report(*info)
		before = found
	}
	change := v.change
	if change == nil {
		return nil
	}
	required := []string{change.Kind}
	if change.Closes {
		required = append(required, "settings.closed")
	}
	catalog := h.Catalog()
	if catalog.Store() != nil {
		required = append(required, "catalog.execution.synced")
	}
	if err := e.Kernel.RequireEffects(required...); err != nil {
		return err
	}
	settings, err := change.Save(v.value)
	if err != nil {
		return &failure{code: "settings_save_failed", cause: fmt.Errorf("保存设置失败：%w", err)}
	}
	applied := seen
	applied.program, applied.applied = v.value, settings.Key
	if change.Closes {
		applied.form = applied.form.Closed()
	}
	next := c.State
	if info != nil {
		next = next.tried(*info, applied.program)
	}
	after := next.program(applied)
	effects := []cmdkernel.Effect{{Kind: change.Kind, Before: programTarget(before), After: programTarget(after)}}
	if change.Closes {
		effects = append(effects, cmdkernel.Effect{Kind: "settings.closed", Before: settingsWindow(before.SettingsVisible, before.SettingsSession), After: settingsWindow(after.SettingsVisible, after.SettingsSession)})
	}
	if err := answer.Commit(effects, func() {
		settings.Install()
		if info != nil {
			c.State = next
		}
	}); err != nil {
		return err
	}
	if settings.Settled != nil {
		settings.Settled()
	}
	// The settings are now the ones this command has saved.
	v.settings = v.identity()
	if catalog.Store() == nil {
		return nil
	}
	old, now, err := catalog.SyncGit(v.value)
	if err != nil {
		return &failure{code: "catalog_save_failed", cause: err}
	}
	if old.Revision == now.Revision {
		return nil
	}
	return answer.Commit([]cmdkernel.Effect{{Kind: "catalog.execution.synced", Before: catalogTarget(old), After: catalogTarget(now)}}, func() {})
}

func settingsWindow(open bool, session uint64) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "settings", Visible: open, SettingsSession: session})}}
}
