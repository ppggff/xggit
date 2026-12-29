package connections

import (
	"errors"
	"iter"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/connectionview"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
)

func TestConnectingTellsAboutTheServer(t *testing.T) {
	useFakeSSH(t)
	h := newHost(t)
	h.window(true, connectionform.Address{Host: "typed"})
	e := h.run(t, "repo.ssh.probe", `{"host":"alpha","user":"me","port":"22","adapter":"ssh-native","python":"ignored"}`)
	if _, slot := h.engine.Slots(); !slot.Busy || h.engine.State.server.found != nil || !h.engine.State.server.fromWindow {
		t.Error("while it runs", h.engine.State.server)
	}
	started := describeServer(h)
	h.Finish(t)
	featuretest.ExpectKinds(t, e, "ssh.probed")
	effect := featuretest.Effects(e)[0]
	before, after := ProgramFact.In(effect.Before), ProgramFact.In(effect.After)
	if *before != started || *after != describeServer(h) {
		t.Error("probe receipt does not describe the published state", before, after)
	}
	last := h.engine.State.server
	if before.Version != "" || !strings.HasPrefix(after.Version, "git version ") || after.Endpoint != last.at.Config().ID() || last.found.GitVersion != after.Version || last.at != connectionform.ServerOf(gitread.SSHConfig{Host: "alpha", User: "me", Port: 22, Adapter: "ssh-native"}) {
		t.Error("found", before, after, last)
	}
	if target := ProgramFact.In(*e.Result.Target); target.Endpoint != after.Endpoint || target.Version != "" {
		t.Error("target", target)
	}
	if info, ok := h.Result.Data.(gitread.Capabilities); !ok || info != *last.found {
		t.Error("reported", h.Result.Data)
	}
	h.run(t, "repo.ssh.probe", `{"host":"down"}`)
	h.Finish(t)
	h.Failed(t, "task_failed", false)
	if _, slot := h.engine.Slots(); slot.Err == "" || h.engine.State.server.found != nil || h.engine.State.server.at.Config().Host != "down" {
		t.Error("a server that does not answer", h.engine.State.server)
	}
}

func TestConnectingRefusesWhatItCannotUse(t *testing.T) {
	h := newHost(t)
	h.refuses(t, "repo.ssh.probe", `{"host":"a","port":"x"}`, "SSH 端口无效")
	h.refuses(t, "repo.ssh.probe", `{"host":"-option"}`, "")
	h.bindError = errDisk
	h.refuses(t, "repo.ssh.probe", `{"host":"a"}`, errDisk.Error())
	h.bindError = nil
	_, slot := h.engine.Slots()
	slot.Busy = true
	h.refuses(t, "repo.ssh.probe", `{"host":"a"}`, "")
	slot.Busy = false
	v, err := h.prepare("repo.ssh.probe", `{"host":"a"}`)
	if err != nil {
		t.Fatal(err)
	}
	e := h.start(t, "repo.ssh.probe", v)
	slot.Seq++
	if err := v.Apply(h, e); err == nil || h.engine.State.server.at.Config().Host != "" {
		t.Error("ran after another test", err)
	}
	slot.Seq--
	h.Closes = true
	if err := v.Apply(h, e); err == nil {
		t.Error("ran while xggit closes")
	}
}

// Even if the job passed its first check, a new source or a revoked
// publication can still arrive before the owner thread commits the result.
func TestLateServerAnswerRechecksWindowAndExecution(t *testing.T) {
	for name, change := range map[string]func(*fakeHost){
		"closing":        func(h *fakeHost) { h.Closes = true },
		"another check":  func(h *fakeHost) { h.engine.ssh.Seq++ },
		"another window": func(h *fakeHost) { h.window(true, connectionform.Address{Host: "other"}) },
		"refused":        nil,
	} {
		h := newHost(t)
		h.window(true, connectionform.Address{Host: "typed"})
		h.engine.State = h.engine.State.trying("probe", "local").tried(gitread.Executor{Path: "path", Version: "old"}, "local")
		v, err := h.prepare("repo.ssh.probe", `{"host":"alpha","adapter":"ssh-native"}`)
		if err != nil {
			t.Fatal(err)
		}
		w := v.(*connecting)
		if w.before.Endpoint != "" || w.before.Candidate != "" || w.before.Path != "" || w.before.Version != "" {
			t.Fatal("server inherited local Git", w.before)
		}
		e := h.start(t, "repo.ssh.probe", v)
		h.engine.ssh.Seq = w.generation
		h.engine.State = h.engine.State.connecting(w.config, true)
		if change != nil {
			change(h)
		} else {
			e.Kernel.EffectContract = &cmdkernel.ResultContract{Effects: []string{"unrelated"}}
		}
		err = w.publish(h.Answer(e), gitread.Capabilities{GitVersion: "new"})
		if h.Canceled != (change != nil) || (err != nil) != (change == nil) || h.engine.State.server.found != nil {
			t.Error(name, h.Canceled, err)
		}
		e.Kernel.Cancel("end", "")
	}
}

func TestConnectingEndsWithTheWindowItWasFor(t *testing.T) {
	useFakeSSH(t)
	for name, c := range map[string]struct {
		open   bool
		change func(*fakeHost)
		ends   bool
	}{
		"typing":              {true, func(h *fakeHost) { h.engine.State = h.engine.State.WithForm(Form{Open: true}) }, true},
		"another window":      {true, func(h *fakeHost) { h.window(true, connectionform.Address{Host: "typed"}) }, true},
		"nothing":             {true, func(h *fakeHost) {}, false},
		"typing, from no one": {false, func(h *fakeHost) { h.window(true, connectionform.Address{Host: "other"}) }, false},
	} {
		h := newHost(t)
		h.window(c.open, connectionform.Address{Host: "typed"})
		e := h.run(t, "repo.ssh.probe", `{"host":"alpha","adapter":"ssh-native"}`)
		c.change(h)
		h.engine.Retire("")
		if _, slot := h.engine.Slots(); slot.Busy == c.ends {
			t.Error(name, "running", slot.Busy)
		}
		h.Finish(t)
		if c.ends {
			h.Failed(t, "superseded", true)
			featuretest.ExpectKinds(t, e)
		} else {
			h.Failed(t, "", false)
			featuretest.ExpectKinds(t, e, "ssh.probed")
		}
		if len(h.engine.running) != 0 {
			t.Error(name, "is still counted as running")
		}
	}
}

func TestClosingTheWindowEndsOnlyItsOwnTest(t *testing.T) {
	useFakeSSH(t)
	h := newHost(t)
	for _, open := range []bool{true, false} {
		h.window(open, connectionform.Address{})
		h.run(t, "repo.ssh.probe", `{"host":"alpha","adapter":"ssh-native"}`)
		h.engine.StopWindow()
		if _, slot := h.engine.Slots(); slot.Busy == open {
			t.Error("window", open, "running", slot.Busy)
		}
		h.Finish(t)
	}
	h.run(t, "repo.ssh.probe", `{"host":"alpha","adapter":"ssh-native"}`)
	h.engine.Stop()
	if _, slot := h.engine.Slots(); slot.Busy {
		t.Error("runs on after the end")
	}
}

func TestGuideOpensForTheWindowThatAsked(t *testing.T) {
	h := newHost(t)
	opened := ""
	h.browser = func(url string) error { opened = url; return nil }
	h.refuses(t, "repo.ssh.help", `{}`, "请先打开 SSH 仓库窗口")
	h.window(true, connectionform.Address{})
	e := h.run(t, "repo.ssh.help", `{}`)
	featuretest.ExpectKinds(t, e, "ssh.help.opened")
	if opened != guideURL {
		t.Error(opened)
	}
	if panel := feature.PanelFact.In(featuretest.Effects(e)[0].After); panel.Panel != "ssh" || !panel.Visible || panel.Session != h.engine.State.Session() {
		t.Error(panel)
	}
	v, err := h.prepare("repo.ssh.help", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	try := func() error { return v.Apply(h, h.start(t, "repo.ssh.help", v)) }
	opened, h.browser = "", nil
	if err := try(); err == nil {
		t.Error("opened without a browser")
	}
	h.browser = func(string) error { return errors.New("no browser") }
	if err := try(); err == nil || !strings.Contains(err.Error(), "no browser") {
		t.Error(err)
	}
	h.browser = func(url string) error { opened = url; return nil }
	h.window(true, connectionform.Address{})
	if err := try(); err == nil || opened != "" {
		t.Error("opened for an earlier window", err)
	}
	v, _ = h.prepare("repo.ssh.help", `{}`)
	h.Closes = true
	if err := try(); err == nil || opened != "" {
		t.Error("opened while xggit closes", err)
	}
}

func TestOpenedServerIsRememberedOnce(t *testing.T) {
	h := newHost(t)
	alpha := gitread.SSHConfig{Host: "alpha", Git: "git"}
	changes, install, err := prepareServer(h, alpha)
	if err != nil || len(changes) != 1 || len(h.settings.servers) != 0 {
		t.Fatal(changes, err, h.settings.servers)
	}
	before, after := ServerFact.In(changes[0].Before), ServerFact.In(changes[0].After)
	if changes[0].Kind != "ssh.connection.saved" || *before == *after {
		t.Error("receipt", before, after)
	}
	install()
	if !sameServers(h.settings.servers, map[string]gitread.SSHConfig{alpha.ID(): alpha}) {
		t.Error(h.settings.servers)
	}
	if changes, install, err = prepareServer(h, alpha); changes != nil || install != nil || err != nil || h.settings.writes != 1 {
		t.Error("saved what is saved", changes, err)
	}
	old := h.settings.servers
	h.settings.refuses = errDisk
	if changes, _, err = prepareServer(h, gitread.SSHConfig{Host: "beta"}); err == nil || changes != nil || !reflect.DeepEqual(old, h.settings.servers) || len(old) != 1 {
		t.Error("changed the servers in use", changes, err)
	}
	var hosts []string
	for _, cfg := range Known(map[string]gitread.SSHConfig{"b": {Host: "b"}, "a": {Host: "a"}, "c": {Host: "c"}}) {
		hosts = append(hosts, cfg.Host)
	}
	if strings.Join(hosts, "") != "abc" {
		t.Error("order", hosts)
	}
}

func TestStateChangesOnlyCopies(t *testing.T) {
	window := SavedWindow{SSH: Form{Open: true, Address: connectionform.Address{Host: "h", User: "u", Port: "1", Path: "/p", Git: "g", Python: "py", Adapter: "ssh-helper"}}}
	s := Restore(window)
	if s.Save() != window || !s.Open() || s.Session() != 0 {
		t.Error("saved", s.Save())
	}
	before := s
	_ = s.WithWindow(Form{}, 4)
	_ = s.WithForm(Form{})
	_ = s.WithOpening(5)
	_ = s.trying("probe", "x").tried(gitread.Executor{Executable: "x"}, "x").checked(&Check{Kind: Connection}).connecting(gitread.SSHConfig{Host: "x"}, true)
	if !reflect.DeepEqual(s, before) {
		t.Error("changed in place")
	}
	if v := s.WithWindow(Form{Open: true}, 4); v.Session() != 4 || v.Form() != (Form{Open: true}) {
		t.Error(v.Session(), v.Form())
	}
	if s.WithOpening(5).Opening() != 5 {
		t.Error("opening")
	}
	checked := s.checked(&Check{Version: "1"})
	checked.Check().Version = "changed by a caller"
	if checked.Check().Version != "1" || s.Check() != nil {
		t.Error("the check was handed out")
	}
	// Restoring a window leaves alone what this run has found.
	h := newHost(t)
	h.engine.State = h.engine.State.WithWindow(Form{}, 7).tried(gitread.Executor{Executable: "x"}, "x")
	h.engine.Restore(window)
	if h.engine.State.Save() != window || h.engine.State.Session() != 7 || !h.engine.Program("x").Verified || h.Waiting() != 0 {
		t.Error("restored", h.engine.State)
	}
}

func TestFormOfTheWindow(t *testing.T) {
	if f := (State{}).Prepared(); f != (Form{Open: true, Address: connectionform.Address{Adapter: "ssh-native", Git: "git", Python: "python3"}}) {
		t.Error("first", f)
	}
	kept := Form{Address: connectionform.Address{Host: "h", Git: "/g", Python: "/p"}}
	if f := (State{}).WithForm(kept).Prepared(); f.Adapter != "" || f.Git != "/g" || f.Python != "/p" || !f.Open {
		t.Error("changed what was typed", f)
	}
	fields := []cmdexec.FormField{{Name: "host", Value: "h"}, {Name: "path", Value: "/r"}, {Name: "user", Value: "u"}, {Name: "port", Value: "2"}, {Name: "git", Value: "g"}, {Name: "python", Value: "p"}, {Name: "adapter", Value: "ssh-helper"}}
	want := Form{Address: connectionform.Address{Host: "h", Path: "/r", User: "u", Port: "2", Git: "g", Python: "p", Adapter: "ssh-helper"}}
	if f, err := (Form{}).With(fields); err != nil || f != want {
		t.Error(f, err)
	}
	for _, field := range []cmdexec.FormField{{Name: "open", Value: "true"}, {Name: "adapter", Value: "telnet"}} {
		if _, err := want.With([]cmdexec.FormField{field}); err == nil {
			t.Error("accepted", field)
		}
	}
}

func TestTestOfAServerRunsWithItsConfiguration(t *testing.T) {
	h := newHost(t)
	v, err := h.prepare("repo.ssh.probe", `{"host":"alpha","git":"/g","adapter":"ssh-native"}`)
	if err != nil {
		t.Fatal(err)
	}
	s, err := v.Start(h)
	if err != nil || s.Binding.Executor().SSH != (gitread.SSHConfig{Host: "alpha", Git: "/g", Adapter: "ssh-native"}) {
		t.Error(s.Binding.Executor(), err)
	}
	s.Release()
	if c := v.(*connecting); c.binding != nil || c.config != (gitread.SSHConfig{}) {
		t.Error("kept", c.binding, c.config)
	}
}

func TestOpenedTargetAndSavedPublicationRemainBound(t *testing.T) {
	fact := feature.LifecycleSummary{Repository: "/repo", Location: "/tree", PageID: "p"}
	effect := cmdkernel.Effect{Kind: "repository.worktree.applied", After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&fact)}}}
	v, ok := OpenedPage(effect, "/repo", "/tree")
	if !ok || v.Page("other") || !v.Page("p") || v.Matches(nil) || v.Matches(&gitread.Repo{Common: "/repo", Path: "/other"}) || !v.Matches(&gitread.Repo{Common: "/repo", Path: "/tree"}) {
		t.Fatal("lost repository, worktree or page")
	}
	if _, ok := OpenedPage(effect, "/repo", "/other"); ok {
		t.Fatal("wrong tree")
	}
	if _, ok := OpenedPage(effect, "/other", "/tree"); ok {
		t.Fatal("wrong repo")
	}
	effect.Kind = "repository.started"
	if _, ok := OpenedPage(effect, "/repo", "/tree"); ok {
		t.Fatal("not installed")
	}
	h := newHost(t)
	cfg := gitread.SSHConfig{Host: "alpha", Git: "git"}
	h.settings.refuses = errDisk
	if fail := Remember(h, cfg, nil); fail == nil || fail.Code != "settings_save_failed" {
		t.Fatal(fail)
	}
	h.settings.refuses = nil
	if fail := Remember(h, cfg, func([]cmdkernel.Effect, func()) error { return errDisk }); fail == nil || fail.Code != "publication_failed" || len(h.settings.servers) > 0 {
		t.Fatal(fail)
	}
	if fail := Remember(h, cfg, func(effects []cmdkernel.Effect, install func()) error {
		if len(effects) != 1 || len(h.settings.servers) > 0 {
			t.Fatal("premature install")
		}
		install()
		return nil
	}); fail != nil || len(h.settings.servers) != 1 {
		t.Fatal(fail)
	}
	if fail := Remember(h, cfg, nil); fail != nil {
		t.Fatal(fail)
	}
	if !ProfileAction(connectionview.ConfigureProfile) || !ProfileAction(connectionview.ProbeProfile) || !ProfileAction(connectionview.RemoveProfile) || ProfileAction(connectionview.SelectRow) {
		t.Fatal("route")
	}
}

func TestOpenedTargetsRespectWorktreesAndWorkspaceOrder(t *testing.T) {
	receipt := OpeningReceipt{repository: "/repo", location: "/work", page: "wanted"}
	repo := &gitread.Repo{Common: "/repo", Path: "/work"}
	repos := []*gitread.Repo{nil, {Common: "/repo", Path: "/other"}, repo, repo, repo}
	pages := [][]int{nil, nil, {1, 2, 3}, {1}, {3}}
	match := OpenedTargets(receipt, slices.All([]int{0, 1, 2, 3, 4}), func(i int) *gitread.Repo { return repos[i] }, func(i int) iter.Seq2[int, int] {
		if i < 2 {
			t.Fatal("inspected another worktree", i)
		}
		return slices.All(pages[i])
	}, func(page int) string {
		if page == 1 {
			return "another"
		}
		return "wanted"
	})
	var got [][2]int
	for owner, page := range match {
		got = append(got, [2]int{owner, page})
	}
	if !slices.Equal(got, [][2]int{{2, 2}, {4, 3}}) {
		t.Fatal(got)
	}
	calls := 0
	match(func(s, p int) bool { calls++; return false })
	if calls != 1 {
		t.Fatal(calls)
	}
}
