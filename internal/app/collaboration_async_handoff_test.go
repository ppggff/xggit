package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/navigator"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationFileCompletionProtectsLateInput(t *testing.T) {
	for _, route := range []string{"file.select", "detail.mode", "file.side", "history.select"} {
		for _, composing := range []bool{false, true} {
			name := "confirmed"
			if composing {
				name = "composing"
			}
			t.Run(route+"/"+name, func(t *testing.T) {
				a, p, wait := collaborationFixture(t)
				readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
				anchor, err := discussionContent(p).Line("new", 1, 1)
				if err != nil {
					t.Fatal(err)
				}
				collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
				var hook func()
				tt := ui.NewTester(func(c *ui.Context) {
					if hook != nil {
						fn := hook
						hook = nil
						fn()
					}
					a.view(c)
				}, 1200, 900)
				tt.Frame()
				tt.Frame()
				if err := tt.Click("讨论草稿"); err != nil {
					t.Fatal(err)
				}
				tt.Type("saved")
				draftID := p.ID() + "/" + p.notes.Editing()
				q := fileSelectionQueue(a)
				var args cmdexec.Payload = tabExample{Page: p.ID(), Path: "README.md"}
				if route == "detail.mode" {
					args = actionExample{Page: p.ID(), Mode: "tree"}
				}
				if route == "file.side" {
					args = displayExample{Page: p.ID(), Side: "old"}
				}
				if route == "history.select" {
					p.detailJob.Result = "input_blocked"
					args = historyChoiceInput{Page: p.ID(), Mode: "replace", Commits: []string{p.CommitID()}}
				}
				result := a.ExecuteUICommand(a.pageCommandRequest(route, string(cmdexec.EncodeArgs(args))))
				if result.Status != "accepted" {
					t.Fatal(result)
				}
				if composing {
					tt.Compose("候选", 2)
					if c, ok := a.captureCollaborationInput(a.current(), p); !ok || !c.Composing {
						t.Fatalf("late probe no composing editor: ok=%v value=%+v", ok, c)
					}
					fileSelectionApply(t, q)
				} else {
					hook = func() { fileSelectionApply(t, q) }
					tt.Type(" late")
				}
				done, _ := a.UICommandResult(result.RequestID)
				if composing {
					if done.Status != "failed" || p.CurrentPath() != "other.txt" {
						t.Fatal("late composition detached", done, p.CurrentPath())
					}
					if p.detail.Next().Mode != nil || p.detail.Next().Side != nil || p.detail.Next().Path != "" {
						t.Fatal("blocked request leaked pending reading")
					}
					tt.Type(" confirmed")
					if a.collaboration.store.Snapshot().Drafts[draftID].Body != "saved confirmed" {
						t.Fatal("editor no longer usable")
					}
					retry := a.ExecuteUICommand(a.pageCommandRequest(route, string(cmdexec.EncodeArgs(args))))
					retry = waitReadLifecycle(t, a, q, retry)
					if retry.Status != "completed" {
						t.Fatal("retry failed", retry.Error)
					}

				} else {
					if done.Status != "completed" || route == "file.select" && p.CurrentPath() != "README.md" || a.collaboration.store.Snapshot().Drafts[draftID].Body != "saved late" {
						t.Fatal("late confirmed input lost", done)
					}
				}
			})
		}
	}

}

func TestCollaborationAsyncPagePublication(t *testing.T) {
	for _, route := range []string{"stash.open", "worktree.activate", "navigation.recent.open"} {
		for _, composing := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/%v", route, composing), func(t *testing.T) {
				a, p, wait := collaborationFixture(t)
				s := a.current()
				args := tabExample{Page: p.ID()}
				if route == "navigation.recent.open" {
					readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
					visit := rememberRecentPage(t, a, a.current().current())
					closePageForTest(t, a, s)
					args = tabExample{Target: navigator.RecordID(visit)}
				} else if route == "stash.open" {
					creationStash(t, a, p)
					args.Target = s.stashes[0].Name
				} else {
					dir := filepath.Join(t.TempDir(), "linked")
					creationGit(t, p.repo.Path, "worktree", "add", "-b", "input-other", dir, p.repo.Head)
					creationGit(t, dir, "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "Other worktree")
					dir, _ = filepath.EvalSymlinks(dir)
					var err error
					s.worktrees, err = s.repo.Worktrees(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					args.Path = dir
				}
				collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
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
				result := a.ExecuteUICommand(a.pageCommandRequest(route, string(cmdexec.EncodeArgs(args))))
				if result.Status != "accepted" {
					t.Fatal(result.Error)
				}
				if composing {
					tt.Compose("候选", 2)
					fileSelectionApply(t, q)
				} else {
					hook = func() { fileSelectionApply(t, q) }
					tt.Type(" late")
				}
				done, _ := a.UICommandResult(result.RequestID)
				if composing {
					if done.Status != "failed" || a.current().current() != p || s.pages.At(0) != p {
						t.Fatal("replaced live editor", done.Status, done.Error)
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

func TestCollaborationAsyncSaveFailureAndRetry(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := discussionContent(p).Line("new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
	var hook func()
	tt := ui.NewTester(func(c *ui.Context) {
		if hook != nil {
			fn := hook
			hook = nil
			fn()
		}
		a.view(c)
	}, 1200, 900)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Type("saved")
	draftID := p.ID() + "/" + p.notes.Editing()
	q := fileSelectionQueue(a)
	result := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Path: "README.md"}))))
	path := filepath.Join(filepath.Dir(prefPath()), "collaboration.json")
	backup := path + ".old"
	if err := os.Rename(path, backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	restored := false
	defer func() {
		if !restored {
			os.Remove(path)
			os.Rename(backup, path)
		}
	}()
	hook = func() { fileSelectionApply(t, q) }
	tt.Type(" late")
	done, _ := a.UICommandResult(result.RequestID)
	if done.Status != "failed" || p.CurrentPath() != "other.txt" || p.fileJob.Completed || p.fileJob.Result != "input_blocked" || a.collaboration.local.Draft(draftID).Body != "saved late" {
		t.Fatal("failed publication not preserved", done.Status, done.Error)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(backup, path); err != nil {
		t.Fatal(err)
	}
	// Disable deferred restore now that the original storage is back in place.
	restored = true
	if err := tt.Click("重试保存草稿"); err != nil {
		t.Fatal(err)
	}
	retry := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Path: "other.txt"}))))
	if retry.Status != "accepted" {
		t.Fatal("same-file retry skipped reading", retry.Status, retry.Error)
	}
	retry = waitReadLifecycle(t, a, q, retry)
	if retry.Status != "completed" || a.collaboration.store.Snapshot().Drafts[draftID].Body != "saved late" {
		t.Fatal("retry failed", retry.Error)
	}
}

func TestCollaborationPendingSameTargetKeepsEditor(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := discussionContent(p).Line("new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	tt.Frame()
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Compose("候选", 2)
	p.detail.PendingDetail = p.detail.ExpectSelection(true)
	p.detailJob.Busy = true
	tt.Frame()
	if displayedDetailPage(p) != p {
		t.Fatal("same-target composer moved to snapshot")
	}
	if c, ok := a.captureCollaborationInput(a.current(), p); !ok || !c.Composing {
		t.Fatal("same-target reread lost candidate")
	}
	p.detailJob.Busy = false
	p.detail.PendingDetail = p.detail.ExpectSelection(false)
	// Projection safety: a new comparison paired with an old patch may not
	// expose editable line anchors while its replacement is loading.
	{
		updatedComparison := p.Comparison()
		updatedComparison.New = p.Comparison().Old
		p.installPageState(p.WithComparison(updatedComparison))
	}
	p.detailJob.Busy = true
	ui.NewTester(func(c *ui.Context) {
		f, err := a.projectFileBodyText(c, a.current(), p)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.model.Reviews()) != 0 {
			t.Fatal("old patch exposed under new comparison")
		}
	}, 1200, 900)
	p.detailJob.Busy = false
}

func TestCollaborationExternalDirtyWaitsForInput(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "thread:commit:" + p.CommitID()})
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Compose("候选", 2)
	a.setExternalForeground(true)
	q := fileSelectionQueue(a)
	s := a.current()
	s.external = s.external.At(p.repo.Location())
	p.externalDirty = true
	before := p.detailJob.Seq
	for i := 0; i < 20; i++ {
		a.maintainExternalReads()
		tt.Frame()
	}
	if p.detailJob.Busy || p.primaryJob.Busy || s.externalJob.Busy || p.detailJob.Seq != before {
		t.Fatal("blocked input restarted external read")
	}
	tt.Type("confirmed")
	tt.Frame()
	a.maintainExternalReads()
	if !p.detailJob.Busy && !p.primaryJob.Busy {
		t.Fatal("confirmed input did not permit retry")
	}
	externalDrain(t, a, p, q)
}

func TestCollaborationWorkingReadRetainsFrozenDraft(t *testing.T) {
	for _, outcome := range []string{"blocked", "canceled", "failed"} {
		for _, inline := range []bool{true, false} {
			t.Run(outcome+fmt.Sprint(inline), func(t *testing.T) {
				a, h, wait := collaborationFixture(t)
				if err := os.WriteFile(filepath.Join(h.repo.Path, "other.txt"), []byte("working\n"), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(h.repo.Path, "README.md"), []byte("# working\n"), 0600); err != nil {
					t.Fatal(err)
				}
				readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
				p := a.current().current()
				readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
				anchor := collaborationAnchor(p)
				if inline {
					var err error
					anchor, err = discussionContent(p).Line("new", 1, 1)
					if err != nil {
						t.Fatal(err)
					}
				}
				collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
				tt := ui.NewTester(a.view, 1200, 900)
				tt.Frame()
				tt.Frame()
				if err := tt.Click("讨论草稿"); err != nil {
					t.Fatal(err)
				}
				tt.Type("saved")
				q := fileSelectionQueue(a)
				r := a.ExecuteUICommand(a.pageCommandRequest("file.select", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Path: "README.md"}))))
				if r.Status != "accepted" {
					t.Fatal(r.Error)
				}
				tt.Compose("候选", 2)
				tt.Frame()
				if c, ok := a.captureCollaborationInput(a.current(), p); !ok || !c.Composing || !discussion.SameAnchor(c.Request.Anchor, anchor) {
					t.Fatal("working draft lost its original location", ok, c.Composing)
				}
				if outcome == "blocked" {
					fileSelectionApply(t, q)
				} else if outcome == "canceled" {
					p.fileJob.Stop()
				} else {
					a.completeTask(&p.fileJob, p.fileJob.Seq, nil, fmt.Errorf("injected Git read failure"), cmdkernel.DiscardCanceledRead)
				}
				tt.Frame()
				if c, ok := a.captureCollaborationInput(a.current(), p); !ok || !c.Composing {
					t.Fatal("completion lost native candidate", outcome)
				}
				done, _ := a.UICommandResult(r.RequestID)
				if (done.Status != "failed" && done.Status != "canceled") || p.CurrentPath() != "other.txt" {
					t.Fatal("working draft detached", done.Error)
				}
				tt.Type(" confirmed")
				saved := a.collaboration.store.Snapshot().Drafts[p.ID()+"/"+p.notes.Editing()]
				if saved.Body != "saved confirmed" || !discussion.SameAnchor(saved.Anchor, anchor) || saved.Anchor.Patch != "" {
					t.Fatal("working draft retargeted", saved.Body)
				}
				// A newly installed document at the same path cannot borrow this
				// old observation, even if a different job remains input_blocked.
				p.fileJob.Result = "input_blocked"
				p.bodyDocumentVersion++
				if a.retainWorkingDraftAnchor(a.current(), p, anchor) {
					t.Fatal("old draft observation authorized new body")
				}
			})
		}
	}

}

// Test shorthand for the editor key used by line and commit fixtures.
func anchorEditor(anchor collaboration.Anchor) string {
	return collaboration.AnchorEditor(anchor)
}
