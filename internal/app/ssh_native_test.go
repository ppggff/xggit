package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
)

func TestSSHNativeCommandAndSourceProfile(t *testing.T) {
	a, repo, wait := appSSHFixture(t)
	catalogLoadForTest(t, a)
	// Explicit subsystem rejection exercises native tool fallback without a
	// Python interpreter. The mock client stays separate from its remote shell.
	client := filepath.Join(strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0], "ssh")
	script := "#!/bin/sh\nfor last do :; done\nif [ \"$last\" = sftp ]; then printf 'subsystem request failed on channel 0\\n' >&2; exit 255; fi\nexec 3<&0\n/bin/sh -c \"$last\" <&3 &\nwait \"$!\"\n"
	if err := os.WriteFile(client, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, s := range a.sessions.All() {
			s.stop()
		}
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	}()
	args := cmdexec.Args{Host: "native-host", Path: repo, Adapter: "ssh-native", Python: "/must/not/run/python"}
	result := a.ExecuteUICommand(a.pageCommandRequest("repo.ssh.open", string(cmdexec.EncodeArgs(args))))
	if result.Status != "accepted" {
		t.Fatal(result)
	}
	if done := wait(result.RequestID); done.Status != "completed" {
		t.Fatal(done)
	}
	r := a.current().repo
	if r.Endpoint.Adapter != "ssh-native" || r.ProviderInfo().Backend != "ssh-native" {
		t.Fatal(r.ProviderInfo())
	}
	data, err := r.WorkingFileContext(context.Background(), "notes.txt", 4096)
	if err != nil || len(data) == 0 {
		t.Fatal(string(data), err)
	}
	if r.ProviderInfo().Files.Backend != "ssh-tools" {
		t.Fatal(r.ProviderInfo())
	}
	if e := a.catalogExecutorForTest(r.Location()); e.SSH.Adapter != "ssh-native" {
		t.Fatal("strategy lost during catalog import", e)
	}
	ref, _ := a.catalog.Store().Snapshot().Resolve(r.Identity())
	a.current().current().timeline = a.current().current().timeline.WithDraft(a.current().current().timeline.Draft().WithText("unsubmitted native search"))
	for _, adapter := range []string{"ssh-helper", "ssh-native"} {
		raw, _ := json.Marshal(map[string]any{"repository": ref.EntryID, "adapter": adapter, "python": "python3"})
		result := a.ExecuteUICommand(a.pageCommandRequest("repo.source.configure", string(raw)))
		if result.Status != "accepted" {
			t.Fatal(result)
		}
		if done := wait(result.RequestID); done.Status != "completed" {
			t.Fatal(done)
		}
		if got := a.current(); got.repo.Endpoint.EffectiveAdapter() != adapter || got.current().timeline.Draft().Text() != "unsubmitted native search" {
			t.Fatal("source switch lost strategy/reading", got.repo.Endpoint, got.current().timeline.Draft().Text())
		}
		current, _ := a.catalog.Store().Snapshot().Resolve(a.current().repo.Identity())
		if current != ref {
			t.Fatal("strategy change created another source", current, ref)
		}
	}
	// Existing endpoint-only commands still default to helper; no silent migration.
	cfg, _, err := connectionform.Address{Host: "old-host", Path: repo}.Resolve()
	if err != nil || cfg.EffectiveAdapter() != "ssh-helper" {
		t.Fatal(cfg, err)
	}
}
func (a *App) catalogExecutorForTest(location string) gitread.Executor {
	e, _ := a.catalogExecutor(location)
	return e
}

func TestSSHNativeDefaultLocalCommandFormRemainsValid(t *testing.T) {
	a, _, wait := readingFixture(t)
	catalogLoadForTest(t, a)
	a.selectPanelCommand("execution.configure")
	a.commands.panel.State = a.commands.panel.WithField("name", "Local from form")
	for _, spec := range a.UICommands() {
		if spec.ID == "execution.configure" {
			result := wait(a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: spec.ID, Arguments: a.panelCommandArguments(spec)}))
			if result.Status != "completed" {
				t.Fatal(result)
			}
			return
		}
	}
	t.Fatal("command missing")
}

func TestSSHNativeStrategyDraftRestoreWithoutReplay(t *testing.T) {
	a, s, _ := operationFixture(t)
	a.save()
	catalogLoadForTest(t, a)
	a.syncCatalog(s.repo)
	if d := draftOf(a, "new"); d.Adapter != "ssh-native" {
		t.Fatal(d)
	}
	catalogRun(t, a, "catalog.profile.draft", map[string]any{"kind": "execution", "target": "new", "mode": "ssh-git", "adapter": "ssh-native", "python": "/unsent/python", "connection": "unsent"})
	catalogRun(t, a, "catalog.draft", map[string]any{"repository": "new", "kind": "ssh-git", "adapter": "ssh-native", "host": "unsubmitted-host", "path": "/unsent"})
	editSSH(a, func(f *connections.Form) {
		*f = connections.Form{Open: true, Address: connectionform.Address{Host: "unsent-host", Adapter: "ssh-native", Path: "/never/probe"}}
	})
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.catalog.Store().Close()
	a.resume.store.Close()
	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	b.restorePanels()
	if b.catalog.Profile("execution", "new").Adapter != "ssh-native" || draftOf(b, "new").Adapter != "ssh-native" || sshForm(b).Adapter != "ssh-native" || b.catalog.Slot().Busy || sshTask(b).Busy || b.openJob.Busy {
		t.Fatal("draft lost or replayed")
	}
	var parts = []string{"ssh-git", "/repo", "", "host", "", "", "", "git", "python3"}
	raw, _ := json.Marshal(parts)
	if got := restoredBaseline(b, string(raw)); got != (catalog.Draft{Kind: "ssh-git", Path: "/repo", Host: "host", Git: "git", Python: "python3"}).Source() {
		t.Fatal("old baseline no longer compatible", got)
	}
}
