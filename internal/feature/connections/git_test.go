package connections

import (
	"fmt"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func executable(value string) string { return fmt.Sprintf(`{"executable":%q}`, value) }

func TestProbeLearnsAboutAProgramWithoutUsingIt(t *testing.T) {
	h := newHost(t)
	h.settings.git = gitProgram(t, "1.0")
	other := gitProgram(t, "2.0")
	e := h.run(t, "git.probe", executable(" "+other+" "))
	if got := h.engine.Program(h.settings.git); !got.Loading || got.Candidate != other || got.Mode != "probe" || got.Probe != nil {
		t.Error("while it runs", got)
	}
	if !h.engine.VerifiesProgram() || h.engine.VerifiesSettings() {
		t.Error("the settings wait for a probe")
	}
	started := Describe(h)
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "git.probed")
	got := h.engine.Program(h.settings.git)
	if got.Loading || got.Verified || got.Probe == nil || got.Probe.Version != "git version 2.0" || got.Active != (gitread.Executor{Executable: h.settings.git}) || h.settings.writes != 0 {
		t.Error("after it", got)
	}
	if info, ok := h.Result.Data.(gitread.Executor); !ok || info != *got.Probe {
		t.Error("reported", h.Result.Data)
	}
	effect := featuretest.Effects(e)[0]
	before, after := ProgramFact.In(effect.Before), ProgramFact.In(effect.After)
	if *before != started || *after != Describe(h) {
		t.Error("probe receipt does not describe the published state", before, after)
	}
	if before.Version != "" || before.Candidate != other || after.Version != "git version 2.0" || after.Path != other || after.Configured != h.settings.git || after.AppliedKey != before.AppliedKey {
		t.Error("receipt", before, after)
	}
	if target := ProgramFact.In(*e.Result.Target); target.Candidate != other || target.Version != "" {
		t.Error("target", target)
	}
	got.Probe.Version = "changed by a caller"
	if h.engine.Program("").Probe.Version != "git version 2.0" {
		t.Error("the state was handed out")
	}
	// Without an argument it tests the one in use.
	e = h.run(t, "git.probe", `{}`)
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "git.probed")
	if got := h.engine.Program(h.settings.git); !got.Verified || got.Active.Version != "git version 1.0" || h.engine.State.Executor(h.settings.git) != got.Active {
		t.Error("the program in use", got)
	}
	if got := h.engine.State.Executor("another"); got != (gitread.Executor{Executable: "another"}) {
		t.Error("knows a program that was not tested", got)
	}
}

func TestProgramThatDoesNotRunChangesNothing(t *testing.T) {
	h := newHost(t)
	missing := t.TempDir() + "/missing"
	e := h.run(t, "git.configure", executable(missing))
	h.Finish(t)
	h.Failed(t, "task_failed", false)
	featuretest.ExpectKinds(t, e)
	if got := h.engine.Program(""); got.Error == "" || got.Probe != nil || got.Candidate != missing || h.settings.writes != 0 {
		t.Error(got)
	}
	h.engine.ForgetProgram()
	if got := h.engine.Program(""); got.Error != "" {
		t.Error("the old failure is still told", got)
	}
}

func TestConfigureSavesTheProgramAndTheCatalogFollows(t *testing.T) {
	h := newHost(t)
	value := gitProgram(t, "3.1")
	e := h.run(t, "git.configure", executable(value))
	if h.settings.writes != 0 {
		t.Fatal("saved before the program has run")
	}
	h.Finish(t)
	h.Failed(t, "", false)
	featuretest.ExpectKinds(t, e, "git.probed", "git.configured", "catalog.execution.synced")
	all := featuretest.Effects(e)
	before, after := ProgramFact.In(all[1].Before), ProgramFact.In(all[1].After)
	if before.Configured != "" || before.Version != "git version 3.1" || after.Configured != value || after.AppliedKey != h.settings.Key() || after.AppliedKey == before.AppliedKey {
		t.Error("receipt", before, after)
	}
	old, now := feature.CatalogFact.In(all[2].Before), feature.CatalogFact.In(all[2].After)
	if old.Revision >= now.Revision || h.catalog.store.Snapshot().Executions[repocatalog.LocalDefaultExecution].Git != value {
		t.Error("catalog", old, now)
	}
	if got := h.engine.Program(value); h.settings.git != value || !got.Verified {
		t.Error("not in use", got)
	}
	// The same program again: the settings are written, the catalog is not.
	e = h.run(t, "git.configure", executable(value))
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "git.probed", "git.configured")
	h.catalog.store = nil
	e = h.run(t, "git.configure", executable(value))
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "git.probed", "git.configured")
}

func TestFailedSavesKeepWhatWasDone(t *testing.T) {
	h := newHost(t)
	value := gitProgram(t, "3.1")
	h.settings.refuses = errDisk
	e := h.run(t, "git.configure", executable(value))
	h.Finish(t)
	h.Failed(t, "settings_save_failed", false)
	featuretest.ExpectKinds(t, e, "git.probed")
	if got := h.engine.Program(""); got.Probe == nil || got.Verified || h.settings.git != "" {
		t.Error(got)
	}
	h.settings.refuses, h.catalog.refuses = nil, errDisk
	e = h.run(t, "git.configure", executable(value))
	h.Finish(t)
	h.Failed(t, "catalog_save_failed", false)
	featuretest.ExpectKinds(t, e, "git.probed", "git.configured")
	if h.settings.git != value {
		t.Error("the saved settings were lost")
	}
}

func TestVerificationIsForTheSettingsItBeganWith(t *testing.T) {
	for name, change := range map[string]func(*fakeHost){
		"another program":  func(h *fakeHost) { h.settings.git = "/other" },
		"another setting":  func(h *fakeHost) { h.settings.other = "+font" },
		"the end of xggit": func(h *fakeHost) { h.Closes = true },
	} {
		h := newHost(t)
		e := h.run(t, "git.configure", executable(gitProgram(t, "3.1")))
		publish := h.Next(t)
		change(h)
		h.engine.Retire("another command")
		if !h.Closes {
			h.Failed(t, "superseded", true)
			if h.engine.VerifiesProgram() {
				t.Error(name, "leaves the work running")
			}
		}
		publish()
		featuretest.ExpectKinds(t, e)
		if h.settings.writes != 0 || h.engine.Program("").Probe != nil {
			t.Error(name, "was ignored")
		}
	}
	// What the window shows does not matter to a command that does not save it,
	// and a command does not retire itself.
	h := newHost(t)
	h.run(t, "git.probe", executable(gitProgram(t, "3.1")))
	h.settings.form = SettingsForm{Open: true, Session: 4, Key: "typed"}
	h.engine.Retire("another command")
	h.settings.other = "+font"
	h.engine.Retire("git.probe+")
	h.Failed(t, "", false)
	h.engine.Retire("another command")
	h.Failed(t, "superseded", true)
}

func TestVerificationRefusesWhatHasChangedBeforeItRuns(t *testing.T) {
	h := newHost(t)
	v, err := h.prepare("git.probe", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	e := h.start(t, "git.probe", v)
	h.settings.other = "+font"
	if err := v.Apply(h, e); err == nil || h.Waiting() != 0 || h.engine.Program("").Mode != "" {
		t.Error("ran for other settings", err)
	}
	h.settings.other = ""
	slot, _ := h.engine.Slots()
	slot.Seq++
	if err := v.Apply(h, e); err == nil || h.Waiting() != 0 || h.engine.Program("").Mode != "" {
		t.Error("ran after another test", err)
	}
	slot.Seq--
	slot.Busy = true
	if err := v.Apply(h, e); err == nil || h.Waiting() != 0 {
		t.Error("ran beside another test", err)
	}
	h.refuses(t, "git.probe", `{}`, "请等待 Git 探测结束")
	h.refuses(t, "git.configure", executable("/git"), "请等待 Git 探测结束")
	slot.Busy = false
	h.refuses(t, "git.probe", executable("relative/git"), "绝对路径")
	h.refuses(t, "git.configure", `{}`, "请提供 Git 可执行文件")
	h.windowless = true
	h.refuses(t, "git.probe", `{}`, "需要应用窗口")
	h.refuses(t, "repo.ssh.probe", `{"host":"a"}`, "需要应用窗口")
}

func applying(h *fakeHost, save func(string) (Written, error)) (feature.Intent[Host], error) {
	if save == nil {
		save = h.settings.SaveGit
	}
	return ApplySettings(h, Change{Kind: "settings.applied", Closes: true, Save: func(executable string) (Written, error) {
		w, err := save(executable)
		install := w.Install
		w.Install = func() {
			install()
			h.settings.form.Open = false
			h.settings.form.Session++
		}
		return w, err
	}})
}

func (h *fakeHost) apply(t *testing.T, v feature.Intent[Host]) (*cmdexec.Execution, error) {
	t.Helper()
	e := h.start(t, SettingsCommand, v)
	return e, v.Apply(h, e)
}

func TestSettingsWithTheSameProgramApplyAtOnce(t *testing.T) {
	h := newHost(t)
	if _, err := applying(h, nil); err == nil {
		t.Fatal("applied settings that nobody edits")
	}
	h.windowless = true
	h.settings.form = SettingsForm{Open: true, Session: 7, Key: "typed", Git: "git"}
	settled := 0
	v, err := applying(h, func(executable string) (Written, error) {
		h.settings.other = ""
		w, err := h.settings.SaveGit(executable)
		w.Settled = func() {
			settled++
			if h.settings.form.Open {
				t.Error("settled before the settings are in use")
			}
		}
		return w, err
	})
	if err != nil {
		t.Fatal(err)
	}
	generation, _ := h.engine.Slots()
	e, err := h.apply(t, v)
	if err != nil || h.Waiting() != 0 || settled != 1 || generation.Seq != 0 {
		t.Fatal(err, h.Waiting(), settled)
	}
	featuretest.ExpectKinds(t, e, "settings.applied", "settings.closed")
	all := featuretest.Effects(e)
	after := ProgramFact.In(all[0].After)
	if after.SettingsVisible || after.SettingsSession != 8 || *after != withDraftKey(Describe(h), after.DraftKey) {
		t.Error("receipt", after, Describe(h))
	}
	closed := feature.PanelFact.In(all[1].After)
	if opened := feature.PanelFact.In(all[1].Before); !opened.Visible || opened.SettingsSession != 7 || closed.Visible || closed.SettingsSession != 8 || closed.Panel != "settings" {
		t.Error("window", opened, closed)
	}
	h.settings.form = SettingsForm{Open: true, Session: 9}
	h.settings.refuses = errDisk
	if v, err = applying(h, nil); err != nil {
		t.Fatal(err)
	}
	if e, err = h.apply(t, v); err == nil {
		t.Error("a failed save was not told")
	}
	h.Failed(t, "settings_save_failed", false)
	featuretest.ExpectKinds(t, e)
	if !h.settings.form.Open {
		t.Error("closed the window with unsaved settings")
	}
}

func withDraftKey(v ProgramSummary, key string) ProgramSummary { v.DraftKey = key; return v }

func TestSettingsWithAnotherProgramWaitForIt(t *testing.T) {
	h := newHost(t)
	value := gitProgram(t, "3.1")
	h.settings.form = SettingsForm{Open: true, Session: 7, Key: "typed", Git: value}
	begin := func() *cmdexec.Execution {
		t.Helper()
		v, err := applying(h, nil)
		if err != nil {
			t.Fatal(err)
		}
		e, err := h.apply(t, v)
		if err != nil || !h.engine.VerifiesSettings() {
			t.Fatal(err)
		}
		return e
	}
	e := begin()
	slot, _ := h.engine.Slots()
	if seq, running := h.engine.SettingsProbe(); seq != slot.Seq || !running {
		t.Error("probe", seq, running)
	}
	if _, err := applying(h, nil); err == nil {
		t.Error("applied twice")
	}
	h.engine.ForgetProgram()
	if h.engine.Program("").Candidate != value {
		t.Error("forgot a running test")
	}
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "git.probed", "settings.applied", "settings.closed", "catalog.execution.synced")

	// Typing on ends it.
	other := gitProgram(t, "3.2")
	h.settings.form = SettingsForm{Open: true, Session: 9, Key: "typed", Git: other}
	e = begin()
	h.settings.form.Key = "typed more"
	h.engine.Retire("")
	h.Finish(t)
	h.Failed(t, "superseded", true)
	featuretest.ExpectKinds(t, e)

	// Closing the window ends it, and nothing else.
	begin()
	h.engine.StopSettings()
	if slot.Busy {
		t.Error("still running")
	}
	if _, running := h.engine.SettingsProbe(); running {
		t.Error("still told")
	}
	h.Finish(t)
	h.run(t, "git.probe", `{}`)
	h.engine.StopSettings()
	if !slot.Busy {
		t.Error("ended a probe")
	}
	if seq, running := h.engine.SettingsProbe(); seq != 0 || running {
		t.Error("told a probe as one of the settings", seq, running)
	}
	h.engine.Stop()
	if slot.Busy {
		t.Error("runs on after the end")
	}
}

func TestStartupLearnsAboutTheProgramWithoutACommand(t *testing.T) {
	h := newHost(t)
	h.settings.git = gitProgram(t, "1.0")
	h.engine.VerifyStartup(h)
	if h.Unasked != "verify-startup-git" || h.engine.Program("").Mode != "startup" {
		t.Error(h.Unasked)
	}
	h.Finish(t)
	if got := h.engine.Program(h.settings.git); !got.Verified || got.Probe == nil || got.Active.Version != "git version 1.0" {
		t.Error(got)
	}
	for _, change := range []func(){func() { h.settings.git = "/other" }, func() { h.Closes = true }} {
		h.settings.git = gitProgram(t, "2.0")
		h.engine.VerifyStartup(h)
		publish := h.Next(t)
		change()
		publish()
		if h.engine.Program("").Probe != nil {
			t.Error("used a late result")
		}
		h.Closes = false
	}
	h.settings.git = "/missing/git"
	h.engine.VerifyStartup(h)
	h.Finish(t)
	if got := h.engine.Program("/missing/git"); got.Verified || got.Error == "" {
		t.Error(got)
	}
}

func TestFinishedCommandLetsGo(t *testing.T) {
	h := newHost(t)
	v, err := h.prepare("git.configure", executable(gitProgram(t, "1.0")))
	if err != nil {
		t.Fatal(err)
	}
	e := h.start(t, "git.configure", v)
	if err := v.Apply(h, e); err != nil {
		t.Fatal(err)
	}
	e.Kernel.FinishBody(nil)
	if len(h.engine.running) != 1 {
		t.Fatal("not counted among the running commands")
	}
	h.Finish(t)
	if w := v.(*verification); w.binding != nil || w.change != nil || len(h.engine.running) != 0 {
		t.Error("kept", w.binding, w.change, len(h.engine.running))
	}
	guard := v.(feature.Reader).TaskGuard
	slot, _ := h.engine.Slots()
	if fmt.Sprint(guard(slot.Seq+1)) != fmt.Sprint(feature.Gone()) {
		t.Error("accepts work that is not its own")
	}
}

func TestFormerFindingsStayUntilTheyAreReplaced(t *testing.T) {
	h := newHost(t)
	h.settings.git = gitProgram(t, "1.0")
	h.run(t, "git.probe", `{}`)
	h.Finish(t)
	h.engine.ForgetProgram()
	if got := h.engine.Program(h.settings.git); got.Probe != nil || !got.Verified {
		t.Error("only the last answer is forgotten", got)
	}
	h.run(t, "git.probe", executable(gitProgram(t, "2.0")))
	slot, _ := h.engine.Slots()
	slot.Err = "told while it runs"
	h.engine.ForgetProgram()
	if slot.Err == "" {
		t.Error("a running test was forgotten")
	}
	h.Finish(t)
	if got := h.engine.Program(h.settings.git); !got.Verified || got.Active.Version != "git version 1.0" || got.Probe.Version != "git version 2.0" {
		t.Error("another program replaced the one in use", got)
	}
}

func TestLateAnswerOfAProgram(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*fakeHost, *cmdexec.Slot)
		late   bool
	}{
		"another test":     {func(_ *fakeHost, slot *cmdexec.Slot) { slot.Seq++ }, true},
		"another setting":  {func(h *fakeHost, _ *cmdexec.Slot) { h.settings.other = "+font" }, true},
		"the end of xggit": {func(h *fakeHost, _ *cmdexec.Slot) { h.Closes = true }, true},
		"nothing":          {func(*fakeHost, *cmdexec.Slot) {}, false},
	} {
		h := newHost(t)
		v, err := h.prepare("git.configure", executable(gitProgram(t, "1.0")))
		if err != nil {
			t.Fatal(err)
		}
		e, w := h.start(t, "git.configure", v), v.(*verification)
		slot, _ := h.engine.Slots()
		slot.Seq = w.generation
		c.change(h, slot)
		if gone := fmt.Sprint(w.TaskGuard(slot.Seq)) == fmt.Sprint(feature.Gone()); gone != c.late {
			t.Error(name, "accepts its work", !gone)
		}
		err = w.publish(h.Answer(e), e, &gitread.Executor{Executable: w.value, Version: "1"})
		if err != nil || h.Canceled != c.late || (h.settings.writes == 0) != c.late || (h.engine.State.git.found == nil) != c.late {
			t.Error(name, err, h.Canceled, h.settings.writes)
		}
		if !c.late && !w.valid() {
			t.Error("its own change of the settings counts as one of another")
		}
	}
}

func TestRetiringLeavesTheWorkOfOthers(t *testing.T) {
	h := newHost(t)
	h.run(t, "git.probe", executable(gitProgram(t, "1.0")))
	slot, _ := h.engine.Slots()
	other := h.start(t, "another", &guide{})
	slot.Command = &cmdexec.Task{Execution: other, Slot: slot, Generation: slot.Seq}
	h.settings.other = "+font"
	h.engine.Retire("")
	if h.Failed(t, "superseded", true); !slot.Busy {
		t.Error("stopped the work of another command")
	}
	slot.Command = nil
}

// Nothing is saved for a command that may not tell about it.
func TestEffectsHaveToBeAllowed(t *testing.T) {
	useFakeSSH(t)
	for _, c := range []struct{ id, arguments, missing string }{
		{"git.configure", executable(gitProgram(t, "1.0")), "git.configured"},
		{"git.configure", executable(gitProgram(t, "1.0")), "catalog.execution.synced"},
		{SettingsCommand, "", "settings.closed"},
		{"repo.ssh.help", `{}`, "ssh.help.opened"},
	} {
		h := newHost(t)
		h.window(true, connectionform.Address{})
		h.settings.form = SettingsForm{Open: true, Git: "git"}
		opened := false
		h.browser = func(string) error { opened = true; return nil }
		v, err := applying(h, nil)
		if c.id != SettingsCommand {
			v, err = h.prepare(c.id, c.arguments)
		}
		if err != nil {
			t.Fatal(err)
		}
		e := h.start(t, c.id, v)
		contract := cmdkernel.ResultContract{ID: "test", TaskPolicies: []string{"typed"}}
		for _, kind := range []string{"git.probed", "git.configured", "settings.applied", "settings.closed", "catalog.execution.synced", "ssh.help.opened"} {
			if kind != c.missing {
				contract.Effects = append(contract.Effects, kind)
			}
		}
		e.Kernel.EffectContract = &contract
		err = v.Apply(h, e)
		e.Kernel.FinishBody(err)
		h.Finish(t)
		if (err == nil && h.Result.Error == nil) || h.settings.writes != 0 || opened {
			t.Error(c.id, c.missing, err, h.Result.Error, h.settings.writes, opened)
		}
	}
}
