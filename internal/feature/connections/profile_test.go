package connections

import (
	"fmt"
	"strings"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/repocatalog"
)

// withProfiles has two connections and one execution profile that a source on
// the first connection uses.
func withProfiles(t *testing.T) *fakeHost {
	t.Helper()
	useFakeSSH(t)
	h := newHost(t)
	h.edit(t, func(c *repocatalog.Catalog) error {
		for _, p := range []repocatalog.ConnectionProfile{{ID: "alpha", Name: "Alpha", Host: "alpha"}, {ID: "beta", Name: "Beta", Host: "beta", User: "me", Port: 22}} {
			if err := c.PutConnection(p); err != nil {
				return err
			}
		}
		if err := c.PutExecution(repocatalog.ExecutionProfile{ID: "remote", Name: "Remote", Backend: repocatalog.SSHGit, Git: "git", Adapter: "ssh-native"}); err != nil {
			return err
		}
		return observe(c, "alpha")
	})
	return h
}

// observe records a repository on a connection that the execution profile opens.
func observe(c *repocatalog.Catalog, connection string) error {
	_, err := c.RegisterObserved(repocatalog.Source{Kind: repocatalog.SSHGit, ExecutionID: "remote", CanonicalIdentity: connection, TargetObserved: true, SSH: &repocatalog.SSHLocation{ConnectionID: connection, Path: "/repo"}}, []string{connection + ":/repo"})
	return err
}

func (h *fakeHost) profiles() repocatalog.Catalog { return h.catalog.store.Snapshot() }

func TestProbingAConnectionChangesNoProfile(t *testing.T) {
	h := withProfiles(t)
	revision := h.profiles().Revision
	e := h.run(t, "connection.probe", `{"target":"alpha","user":"other"}`)
	if h.engine.State.Check() != nil || !h.catalog.slot.Busy || h.catalog.fromWindow {
		t.Error("while it runs", h.engine.State.Check())
	}
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "connection.probed")
	before, after := ProfileFact.In(featuretest.Effects(e)[0].Before), ProfileFact.In(featuretest.Effects(e)[0].After)
	if before.Version != "" || before.Completed != 0 || before.Total != 1 || !before.Exists || after.Completed != 1 || after.ConnectionID != "alpha" || !strings.Contains(after.Endpoint, "other") || !strings.HasPrefix(after.Version, "git version ") || after.AppliedKey == after.Key {
		t.Error("receipt", before, after)
	}
	if check := h.engine.State.Check(); check == nil || *check != (Check{Connection, "alpha", after.Version}) {
		t.Error(check)
	}
	if h.profiles().Revision != revision || len(h.catalog.settled) != 0 {
		t.Error("saved a probe")
	}
	h.catalog.open = true
	h.run(t, "connection.probe", `{"host":"gamma"}`)
	if !h.catalog.fromWindow || h.engine.State.Check() != nil {
		t.Error("the window was not told", h.engine.State.Check())
	}
	h.Finish(t)
	if check := h.engine.State.Check(); check == nil || check.Target != "new" {
		t.Error("new profile", check)
	}
	h.run(t, "connection.probe", `{"host":"down"}`)
	h.Finish(t)
	h.Failed(t, "task_failed", false)
	if h.engine.State.Check() != nil {
		t.Error("the check of another profile stays")
	}
}

func TestConnectionIsSavedOnceItsServerAnswers(t *testing.T) {
	h := withProfiles(t)
	h.catalog.open, h.catalog.shown = true, true
	e := h.run(t, "connection.configure", `{"name":"New","host":"gamma","port":"2200","projectionToken":"panel:"}`)
	if len(h.profiles().Connections) != 2 {
		t.Fatal("saved before the server has answered")
	}
	h.catalog.changes = true
	h.Finish(t)
	h.Failed(t, "", false)
	featuretest.ExpectKinds(t, e, "connection.probed", "connection.configured", "catalog.panel.changed")
	saved := featuretest.Effects(e)[1]
	after := ProfileFact.In(saved.After)
	id := after.ID
	if p := h.profiles().Connections[id]; p.Name != "New" || p.Host != "gamma" || p.Port != 2200 {
		t.Error(p)
	}
	if ProfileFact.In(saved.Before).Exists || !after.Exists || after.AppliedKey != after.Key || feature.CatalogFact.In(saved.Before).Revision >= feature.CatalogFact.In(saved.After).Revision {
		t.Error("receipt", ProfileFact.In(saved.Before), after)
	}
	if len(h.catalog.settled) != 1 || h.catalog.settled[0] != (Settlement{Kind: Connection, Target: "new", Saved: id, Owned: true}) {
		t.Error("settled", h.catalog.settled)
	}
	// Another name needs no test, and a command from elsewhere leaves the draft.
	h.catalog.settled, h.catalog.changes, h.catalog.shown = nil, false, false
	e = h.run(t, "connection.configure", `{"target":"`+id+`","name":"Renamed"}`)
	if h.Waiting() != 0 {
		t.Error("tested a server that is the same")
	}
	featuretest.ExpectKinds(t, e, "connection.configured")
	if len(h.catalog.settled) != 1 || h.catalog.settled[0].Owned || h.profiles().Connections[id].Name != "Renamed" {
		t.Error("settled", h.catalog.settled)
	}
	e = h.run(t, "connection.configure", `{"target":"`+id+`","port":""}`)
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "connection.probed", "connection.configured")
	if h.profiles().Connections[id].Port != 0 {
		t.Error("the port was not cleared")
	}
	h.windowless = true
	h.refuses(t, "connection.configure", `{"target":"beta","host":"other"}`, "需要应用窗口")
	h.run(t, "connection.configure", `{"target":"alpha","name":"No window"}`)
}

// use adds a source on a second connection, so that the profile has to work on
// both.
func (h *fakeHost) use(t *testing.T, connection string) {
	t.Helper()
	h.edit(t, func(c *repocatalog.Catalog) error {
		return observe(c, connection)
	})
}

func TestExecutionProfileWorksForAllItsSourcesOrIsNotSaved(t *testing.T) {
	h := withProfiles(t)
	h.use(t, "beta")
	program := gitProgram(t, "9.1")
	e := h.run(t, "execution.configure", `{"target":"remote","git":"`+program+`"}`)
	h.Next(t)()
	if check := h.engine.State.Check(); h.Waiting() != 1 || check == nil || check.Target != "remote" || h.profiles().Executions["remote"].Git != "git" {
		t.Fatal("after the first server", h.Waiting(), check)
	}
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "execution.probed", "execution.probed", "execution.configured")
	servers := map[string]bool{}
	for i, effect := range featuretest.Effects(e)[:2] {
		before, after := ProfileFact.In(effect.Before), ProfileFact.In(effect.After)
		servers[after.ConnectionID] = true
		if before.Completed != i || after.Completed != i+1 || after.Total != 2 {
			t.Error("step", before, after)
		}
	}
	if !servers["alpha"] || !servers["beta"] || h.profiles().Executions["remote"].Git != program {
		t.Error(servers, h.profiles().Executions["remote"])
	}

	// What the first server answered stays when the second one does not.
	h = withProfiles(t)
	h.edit(t, func(c *repocatalog.Catalog) error {
		return c.PutConnection(repocatalog.ConnectionProfile{ID: "zeta", Name: "Down", Host: "down"})
	})
	revision := h.profiles().Revision
	e = h.run(t, "execution.configure", `{"target":"remote","git":"`+program+`","connection":"zeta"}`)
	h.Finish(t)
	h.Failed(t, "task_failed", false)
	featuretest.ExpectKinds(t, e, "execution.probed")
	if after := ProfileFact.In(featuretest.Effects(e)[0].After); after.Completed != 1 || after.Total != 2 || after.ConnectionID != "alpha" {
		t.Error("receipt", after)
	}
	if h.profiles().Revision != revision || len(h.catalog.settled) != 0 {
		t.Error("saved a profile that does not work everywhere")
	}
}

func TestExecutionProfileIsCompletedByItsBackend(t *testing.T) {
	h := withProfiles(t)
	h.edit(t, func(c *repocatalog.Catalog) error { return c.SetApplicationGit("") })
	for _, c := range []struct{ arguments, reason string }{
		{`{"target":"missing"}`, "执行配置不存在"},
		{`{"kind":"svn"}`, "不支持的执行后端"},
		{`{"git":"relative/git"}`, "绝对路径"},
		{`{"kind":"local-git","adapter":"ssh-native"}`, "本地执行配置不接受 SSH 策略"},
		{`{"kind":"ssh-git","git":"git"}`, "需要选择验证连接"},
		{`{"kind":"ssh-git","git":"git","connection":"missing"}`, "连接配置不存在"},
		{`{"target":"` + repocatalog.LocalDefaultExecution + `"}`, "请在设置中修改"},
		{`{"target":"remote","projectionToken":"old"}`, "仓库管理状态已变化"},
	} {
		h.refuses(t, "execution.configure", c.arguments, c.reason)
	}
	h.refuses(t, "connection.configure", `{"target":"missing"}`, "连接配置不存在")
	h.refuses(t, "connection.configure", `{"target":"alpha","port":"x"}`, "SSH 端口无效")
	h.refuses(t, "connection.probe", `{"host":"-option"}`, "")
	for arguments, want := range map[string]repocatalog.ExecutionProfile{
		`{"name":"L","python":"left over"}`:                                             {Name: "L", Backend: repocatalog.LocalGit, Adapter: "local"},
		`{"kind":"ssh-git","git":"git"}`:                                                {Backend: repocatalog.SSHGit, Git: "git", Adapter: "ssh-helper", Python: "python3"},
		`{"kind":"ssh-git","git":"git","adapter":"ssh-native","python":"bad relative"}`: {Backend: repocatalog.SSHGit, Git: "git", Adapter: "ssh-native"},
		`{"target":"remote","kind":"local-git","git":""}`:                               {ID: "remote", Name: "Remote", Backend: repocatalog.LocalGit, Adapter: "local"},
	} {
		if got, err := decode[ExecutionRequest](t, arguments).profile(h.profiles()); err != nil || got != want {
			t.Error(arguments, got, err)
		}
	}
}

func TestRemovedProfileTakesItsCheckAlong(t *testing.T) {
	h := withProfiles(t)
	h.refuses(t, "connection.remove", `{"target":"alpha"}`, "")
	h.refuses(t, "execution.remove", `{"target":"remote"}`, "")
	h.engine.State = h.engine.State.checked(&Check{Kind: Connection, Target: "alpha", Version: "1"})
	h.edit(t, func(c *repocatalog.Catalog) error {
		return c.PutConnection(repocatalog.ConnectionProfile{ID: "unused", Host: "unused"})
	})
	e := h.run(t, "connection.remove", `{"target":"beta"}`)
	featuretest.ExpectKinds(t, e, "connection.removed")
	before, after := ProfileFact.In(featuretest.Effects(e)[0].Before), ProfileFact.In(featuretest.Effects(e)[0].After)
	if !before.Exists || after.Exists || before.ID != "beta" || after.ID != "beta" || h.engine.State.Check() == nil {
		t.Error("receipt", before, after, h.engine.State.Check())
	}
	if len(h.catalog.settled) != 1 || h.catalog.settled[0] != (Settlement{Kind: Connection, Target: "beta", Owned: true}) {
		t.Error("settled", h.catalog.settled)
	}
	h.engine.State = h.engine.State.checked(&Check{Kind: Connection, Target: "unused", Version: "1"})
	h.run(t, "connection.remove", `{"target":"unused"}`)
	if h.engine.State.Check() != nil {
		t.Error("a check of a removed profile stays")
	}
}

func TestProfileCommandEndsWithItsCatalogOrDraft(t *testing.T) {
	for name, c := range map[string]struct {
		window bool
		change func(*testing.T, *fakeHost)
		ends   bool
	}{
		"another change of the catalog": {false, func(t *testing.T, h *fakeHost) {
			h.edit(t, func(c *repocatalog.Catalog) error {
				return c.PutConnection(repocatalog.ConnectionProfile{ID: "beta", Name: "Renamed", Host: "beta"})
			})
		}, true},
		"typing":           {true, func(_ *testing.T, h *fakeHost) { h.catalog.draft = "typed" }, true},
		"typing elsewhere": {false, func(_ *testing.T, h *fakeHost) { h.catalog.draft = "typed" }, false},
	} {
		h := withProfiles(t)
		h.catalog.open = c.window
		e := h.run(t, "connection.configure", `{"target":"beta","host":"gamma"}`)
		c.change(t, h)
		h.engine.Retire("")
		if h.catalog.slot.Busy == c.ends {
			t.Error(name, "running", h.catalog.slot.Busy)
		}
		h.Finish(t)
		if c.ends {
			h.Failed(t, "superseded", true)
			featuretest.ExpectKinds(t, e)
		} else {
			featuretest.ExpectKinds(t, e, "connection.probed", "connection.configured")
		}
		if got := h.profiles().Connections["beta"].Host; got == "gamma" == c.ends {
			t.Error(name, "saved", got)
		}
		if len(h.engine.running) != 0 {
			t.Error(name, "is still counted as running")
		}
	}
	// Even if nobody has retired it, late work installs nothing.
	h := withProfiles(t)
	h.catalog.open = true
	v, err := h.prepare("connection.configure", `{"target":"beta","host":"gamma"}`)
	if err != nil {
		t.Fatal(err)
	}
	p := v.(*profiling)
	e := h.start(t, "connection.configure", v)
	h.catalog.draft = "typed"
	if err := v.Apply(h, e); err == nil || h.Waiting() != 0 {
		t.Error("ran for another draft", err)
	}
	if err := p.verified(h.Answer(e), "alpha", p.steps[0].binding.Executor(), "1"); err != nil || !h.Canceled || p.completed != 0 {
		t.Error("recorded a late answer", err)
	}
	h.Canceled = false
	if err := p.advance(h.Answer(e), nil); err != nil || !h.Canceled {
		t.Error("went on for another draft", err)
	}
	if fmt.Sprint(p.TaskGuard(p.generation)) != fmt.Sprint(feature.Gone()) {
		t.Error("late work is accepted")
	}
}

func TestProfileThatCannotBeSaved(t *testing.T) {
	h := withProfiles(t)
	v, err := h.prepare("connection.configure", `{"target":"alpha","name":"Late"}`)
	if err != nil {
		t.Fatal(err)
	}
	p := v.(*profiling)
	p.before.Revision-- // as if another process had written the catalog
	e := h.start(t, "connection.configure", v)
	if err := v.Apply(h, e); err == nil {
		t.Error("overwrote the catalog")
	}
	h.Failed(t, "catalog_save_failed", false)
	featuretest.ExpectKinds(t, e)
	h.catalog.unavailable = "busy"
	h.refuses(t, "connection.remove", `{"target":"beta"}`, "busy")
}

func TestFinishedProfileCommandLetsGo(t *testing.T) {
	h := withProfiles(t)
	v, err := h.prepare("connection.configure", `{"target":"beta","host":"gamma"}`)
	if err != nil {
		t.Fatal(err)
	}
	e := h.start(t, "connection.configure", v)
	p := v.(*profiling)
	if err := v.Apply(h, e); err != nil {
		t.Fatal(err)
	}
	guard := p.TaskGuard(p.generation)
	want := []cmdkernel.RequestFence{{Lane: "shared-profile", Generation: p.first}, {Lane: "shared-profile-job", Generation: p.generation}}
	if fmt.Sprint(guard.Requests) != fmt.Sprint(want) || fmt.Sprint(p.TaskGuard(p.generation+1)) != fmt.Sprint(feature.Gone()) {
		t.Error(guard)
	}
	slot := &h.catalog.slot
	slot.Seq++
	if fmt.Sprint(p.TaskGuard(slot.Seq)) != fmt.Sprint(feature.Gone()) {
		t.Error("accepts the work of another command")
	}
	slot.Seq--
	valid := false
	h.catalog.settling = func() { valid = p.valid() }
	h.catalog.open, h.catalog.changes, h.catalog.draft = false, true, "typed"
	e.Kernel.FinishBody(nil)
	h.Finish(t)
	if !valid {
		t.Error("its own change of the catalog counts as one of another")
	}
	if h.catalog.draft != "" {
		t.Error("the window has not settled")
	}
	if p.store != nil || p.steps != nil || p.before.Connections != nil || p.next.Connections != nil || len(h.engine.running) != 0 {
		t.Error("kept", p.store, p.steps, len(h.engine.running))
	}
}

func TestConnectionPreparationKeepsTheCurrentProfileAndWork(t *testing.T) {
	h := withProfiles(t)
	before := h.profiles()
	for _, cmd := range []string{"connection.probe", "connection.configure"} {
		if _, err := h.commands().Prepare(cmd, `{"target":"alpha","projectionToken":"stale"}`); err == nil || !strings.Contains(err.Error(), "状态已变化") {
			t.Fatal(cmd, err)
		}
	}
	if _, err := h.commands().Prepare("connection.configure", `{"target":"alpha","host":"other"}`); err == nil || !strings.Contains(err.Error(), "使用中的连接目标") {
		t.Fatal("repointed a referenced profile", err)
	}
	// An online edit could both save the endpoint and change the draft.
	// Removing just the draft permission must stop even the first probe.
	h.catalog.open, h.catalog.shown = true, true
	v, err := h.prepare("connection.configure", `{"name":"New","host":"gamma","projectionToken":"panel:"}`)
	if err != nil {
		t.Fatal(err)
	}
	e := h.start(t, "connection.configure", v)
	e.Kernel.EffectContract = &cmdkernel.ResultContract{Effects: []string{"connection.configured", "connection.probed"}, TaskPolicies: []string{"read"}}
	err = v.Apply(h, e)
	e.Kernel.FinishBody(err)
	if err == nil || !strings.Contains(err.Error(), "catalog.panel.changed") || h.catalog.fromWindow || len(featuretest.Effects(e)) != 0 {
		t.Fatal("partial authority admitted a connection edit", err)
	}
	if after := h.profiles(); before.Revision != after.Revision || after.Connections["alpha"].Host != "alpha" || h.Waiting() != 0 || len(h.catalog.settled) != 0 {
		t.Fatal("rejected change saved or started probing")
	}
}
