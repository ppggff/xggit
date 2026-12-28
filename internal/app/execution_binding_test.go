package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func TestTaskBindingSSHContinuationUsesCapturedProfile(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, _ := gitSettingQueue(t, a)
	defer func() { a.bindingFactory.Close() }()
	old := gitread.SSHConfig{Host: "binding-test", Git: "/old/git", Python: "/old/python3"}
	a.prefs.SSHProfiles = map[string]gitread.SSHConfig{old.ID(): old}
	var parent, child, other cmdexec.Slot
	seen := make(chan *gitread.Binding, 3)
	a.taskNamed(&parent, old.Location("/repo"), "snapshot", func(ctx context.Context) (func(), error) {
		seen <- gitread.BindingFromContext(ctx)
		return func() {
			a.taskRepo(&child, &gitread.Repo{Endpoint: old, Path: "/repo", Common: "/repo/.git"}, "continuation", func(ctx context.Context) (func(), error) { seen <- gitread.BindingFromContext(ctx); return nil, nil })
		}, nil
	})
	next := old
	next.Git = "/new/git"
	next.Python = "/new/python3"
	a.prefs.SSHProfiles[old.ID()] = next
	(<-queue)()
	(<-queue)()
	a.taskRepo(&other, &gitread.Repo{Endpoint: old, Path: "/repo"}, "new-read", func(ctx context.Context) (func(), error) { seen <- gitread.BindingFromContext(ctx); return nil, nil })
	(<-queue)()
	first, second, third := <-seen, <-seen, <-seen
	if first != second || first.Executor().SSH.Git != old.Git || third.Executor().SSH.Git != next.Git || third.Executor().SSH.Python != next.Python || third.Info().ConfigurationID == first.Info().ConfigurationID {
		t.Fatal("SSH profile snapshot changed within chain or stale on new task")
	}
	if a.taskBinding != nil || a.taskExecutor != nil {
		t.Fatal("task binding leaked into unrelated UI operation")
	}
	state := a.UIState()
	before := state.Token
	a.openJob = other
	v := a.UIState()
	var found bool
	for _, j := range v.Jobs {
		if j.Name == "open-repository" {
			found = j.Binding != nil && j.Binding.Backend == "ssh-helper"
			if j.Binding != nil {
				j.Binding.ConfigurationID = "mutated"
			}
		}
	}
	if !found || v.Token == before || a.UIState().Token != v.Token {
		t.Fatal("binding query/token/ownership incorrect")
	}
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	data, err := a.workspaceSnapshot()
	if err != nil || strings.Contains(string(data), "configurationId") || strings.Contains(string(data), "executionBinding") {
		t.Fatal("runtime binding persisted", err)
	}
}

func TestBindingFailureDoesNotRunTaskOrFallBack(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, _ := gitSettingQueue(t, a)
	a.bindingFactory = gitread.NewBindingFactory(nil)
	defer a.bindingFactory.Close()
	ep := gitread.SSHConfig{Host: "invalid-factory-owner"}
	if _, err := a.bindingFactory.Bind(gitread.Executor{SSH: ep}); err != nil {
		t.Fatal(err)
	}
	a.bindingFactory.Close()
	var j cmdexec.Slot
	ran := false
	a.taskWithExecutor(&j, ep.Location("/repo"), "closed-owner", &gitread.Executor{SSH: ep}, func(context.Context) (func(), error) { ran = true; return nil, nil })
	(<-queue)()
	if ran || j.Busy || j.Result != "canceled" || j.Completed || j.Binding != nil {
		t.Fatal("failed bind executed a fallback task", j)
	}
	data, err := json.Marshal(a.UIState())
	if err != nil || strings.Contains(string(data), "ControlPath=") {
		t.Fatal("runtime handle exposed", err)
	}
}
