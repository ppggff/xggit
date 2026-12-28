package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationRepositoryPublication(t *testing.T) {
	for _, route := range []string{"repo.open", "repo.ssh.open", "source-change", "catalog.activate", "repo.source.configure", "repo.source.select", "catalog.edit"} {
		for _, inline := range []bool{false, true} {
			for _, mode := range []string{"composing", "confirmed", "save-failed"} {
				composing := mode == "composing"
				t.Run(fmt.Sprintf("%s/%s/inline=%v", route, mode, inline), func(t *testing.T) {
					a, p, wait := collaborationFixture(t)
					a.loadWorkspace()
					if a.resume.store != nil {
						t.Cleanup(a.resume.store.Close)
					}
					s := a.current()
					ref, ok := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
					if !ok {
						t.Fatal("missing source")
					}
					args := sourceExample{Repository: ref.SourceID, Git: "/usr/bin/git"}
					command := route
					if route == "repo.open" || route == "repo.ssh.open" || route == "catalog.activate" {
						path := secondSourceRepo(t)
						args = sourceExample{Path: path}
						if route == "repo.ssh.open" {
							bin := t.TempDir()
							if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nfor last do :; done\nexec /bin/sh -c \"$last\"\n"), 0700); err != nil {
								t.Fatal(err)
							}
							t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
							args.Host = "handoff-test-host"
						}
						if route == "catalog.activate" {
							repo, err := gitread.Open(t.Context(), path)
							if err != nil {
								t.Fatal(err)
							}
							a.syncCatalog(repo)
							next, ok := a.catalog.Store().Snapshot().Resolve(repo.Identity())
							if !ok {
								t.Fatal("missing target")
							}
							args = sourceExample{Repository: next.SourceID}
						}
					} else if route == "source-change" {
						command = "repo.source.configure"
						args = sourceExample{Repository: ref.SourceID, Path: secondSourceRepo(t)}
					} else if route == "repo.source.select" {
						args = sourceExample{Repository: ref.EntryID, Target: ref.SourceID}
					}
					beforeCatalog := cmdkernel.Key(a.catalog.Store().Snapshot())

					target := "thread:commit:" + p.CommitID()
					if inline {
						readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
						anchor, err := collaborationLineAnchor(p, "new", 1, 1)
						if err != nil {
							t.Fatal(err)
						}
						target = anchorEditor(anchor)
					}
					collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: target})
					var hook func()
					tt := ui.NewTester(func(c *ui.Context) {
						if hook != nil {
							fn := hook
							hook = nil
							fn()
						}
						a.view(c)
					}, 1200, 900)
					if err := tt.Click("讨论草稿"); err != nil {
						t.Fatal(err)
					}
					tt.Type("saved")
					draftID := p.ID() + "/" + p.notes.Editing()
					q := fileSelectionQueue(a)
					result := a.ExecuteUICommand(a.pageCommandRequest(command, string(cmdexec.EncodeArgs(args))))
					if result.Status != "accepted" {
						t.Fatal(result.Error)
					}
					restore := func() {}
					if mode == "save-failed" {
						path := filepath.Join(filepath.Dir(prefPath()), "collaboration.json")
						backup := path + ".saved"
						if err := os.Rename(path, backup); err != nil {
							t.Fatal(err)
						}
						if err := os.Mkdir(path, 0700); err != nil {
							t.Fatal(err)
						}
						restored := false
						restore = func() {
							if !restored {
								if err := os.Remove(path); err != nil {
									t.Fatal(err)
								}
								if err := os.Rename(backup, path); err != nil {
									t.Fatal(err)
								}
								restored = true
							}
						}
						defer restore()
					}
					if composing {
						tt.Compose("候选", 2)
						waitReadLifecycle(t, a, q, result)
					} else {
						hook = func() { waitReadLifecycle(t, a, q, result) }
						tt.Type(" late")
					}
					done, _ := a.UICommandResult(result.RequestID)
					if mode != "confirmed" && (command == "repo.source.configure" || command == "repo.source.select") {
						data, ok := done.Data.(catalogSourceResult)
						if !ok || data.CatalogSaved || data.SnapshotSaved || data.Installed {
							t.Fatal("refusal left partially installed source", data)
						}
					}
					if mode != "confirmed" && route != "catalog.edit" && route != "catalog.activate" && beforeCatalog != cmdkernel.Key(a.catalog.Store().Snapshot()) {
						t.Fatal("input refusal persisted source change")
					}
					if mode != "confirmed" {
						blocked := false
						for _, task := range done.Tasks {
							if task.Status == "input_blocked" {
								blocked = true
							}
							if task.Status == "content-error" {
								t.Fatal("handoff failure relabeled", task)
							}
						}
						if !blocked {
							t.Fatal("missing input-blocked task", done.Tasks)
						}
					}
					if mode == "save-failed" {
						if done.Status != "failed" || done.Error == nil || done.Error.Code != "input_blocked" || a.current().current() != p || p.listTarget() != nil || a.collaboration.local.Draft(draftID).Body != "saved late" {
							t.Fatal("save failure detached input", done)
						}
						restore()
						if err := tt.Click("重试保存草稿"); err != nil {
							t.Fatal(err)
						}
						retry := a.ExecuteUICommand(a.pageCommandRequest(command, string(cmdexec.EncodeArgs(args))))
						retry = waitReadLifecycle(t, a, q, retry)
						if retry.Status != "completed" || a.collaboration.store.Snapshot().Drafts[draftID].Body != "saved late" {
							t.Fatal("save retry failed", retry)
						}
					} else if composing {
						if capture, ok := a.captureCollaborationInput(s, p); !ok || !capture.Composing || p.listTarget() != nil {
							t.Fatal("editor was detached during publication")
						}
						if done.Status != "failed" || done.Error == nil || done.Error.Code != "input_blocked" || a.current().current() != p || s.pages.At(0) != p {
							t.Fatal("replaced live editor", done.Status, done.Error)
						}
						tt.Type(" confirmed")
						retry := a.ExecuteUICommand(a.pageCommandRequest(command, string(cmdexec.EncodeArgs(args))))
						retry = waitReadLifecycle(t, a, q, retry)
						if retry.Status != "completed" || a.collaboration.store.Snapshot().Drafts[draftID].Body != "saved confirmed" {
							t.Fatal("retry lost input", retry.Status, retry.Error)
						}
					} else {
						done = waitReadLifecycle(t, a, q, done)
						if done.Status != "completed" || a.collaboration.store.Snapshot().Drafts[draftID].Body != "saved late" {
							t.Fatal("lost late input", done.Status, done.Error)
						}
					}
				})
			}
		}
	}

}

func TestCollaborationFailedOpenKeepsForeground(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	saved := captureSessionReading(a.current())
	saved.Path = filepath.Join(t.TempDir(), "missing-repository")
	a.startup = a.startup.WithSessions(append(a.startup.Sessions(), saved))
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: saved.Path}))))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	tt.Compose("候选", 2)
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "failed" || a.current().current() != p || a.openJob.Err == "" {
		t.Fatal("failed discovery stole focus", r.Status, r.Error)
	}
	if c, ok := a.captureCollaborationInput(a.current(), p); !ok || !c.Composing {
		t.Fatal("failure detached composition")
	}
}

func TestCollaborationBackgroundRestoreMergeProtectsActualOwner(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	original := a.current()
	saved := captureSessionReading(original)
	a.addUnavailable(saved, fmt.Errorf("fixture offline"), true)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: saved.Path}))))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	// Simulate a later foreground selection while the application-owned read is held.
	a.sessions.SelectAt(0)
	if a.current() != original {
		t.Fatal("fixture lost original owner")
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	tt.Compose("候选", 2)
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "failed" || r.Error == nil || r.Error.Code != "input_blocked" || a.current() != original || original.current() != p {
		t.Fatal("merge replaced editor owner", r.Status, r.Error)
	}
	if c, ok := a.captureCollaborationInput(original, p); !ok || !c.Composing {
		t.Fatal("merge detached input")
	}
}

func TestCollaborationInputFailureDoesNotMaskOtherTask(t *testing.T) {
	a, _, _ := collaborationFixture(t)
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: secondSourceRepo(t)}))))
	if r.Status != "accepted" {
		t.Fatal(r.Status, r.Error)
	}
	e := a.commands.Execution(r.RequestID)
	task := a.openJob.Command
	prior, priorTask := a.commands.active, a.commands.activeTask
	a.commands.active, a.commands.activeTask = e, task
	defer func() {
		a.commands.active, a.commands.activeTask = prior, priorTask
		a.cancelUICommands()
		waitReadLifecycle(t, a, q, r)
	}()
	e.Fail("input_blocked", "another target blocked")
	task.Slot.Result = "ok"
	a.commandContentFailure(fmt.Errorf("different target install failed"))
	if task.Override != "content-error" || e.Kernel.Result.Error.Code != "input_blocked" {
		t.Fatal("masked other task or overwrote root")
	}
	task.Override = ""
	task.Slot.Result = "input_blocked"
	a.commandContentFailure(fmt.Errorf("own input handoff failed"))
	if task.Override != "" {
		t.Fatal("overwrote own input failure")
	}
}

func TestCollaborationSameRepositoryOpenKeepsInput(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	q := fileSelectionQueue(a)
	r := a.ExecuteUICommand(a.pageCommandRequest("repo.open", string(cmdexec.EncodeArgs(tabExample{Path: p.repo.Path}))))
	tt.Compose("候选", 2)
	r = waitReadLifecycle(t, a, q, r)
	if r.Status != "completed" || a.current().current() != p {
		t.Fatal("same repo blocked", r.Status, r.Error)
	}
	tt.Frame()
	if c, ok := a.captureCollaborationInput(a.current(), p); !ok || !c.Composing {
		t.Fatal("same repo remounted editor")
	}
}
