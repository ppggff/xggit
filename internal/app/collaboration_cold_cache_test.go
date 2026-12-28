package app

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/navigator"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationColdCachePublication(t *testing.T) {
	for _, route := range []string{"recent-file", "recent-blame"} {
		for _, inline := range []bool{false, true} {
			for _, mode := range []string{"composing", "confirmed", "save-failed"} {
				composing := mode == "composing"
				t.Run(fmt.Sprintf("%s/%s/inline=%v", route, mode, inline), func(t *testing.T) {
					a, p, wait := collaborationFixture(t)
					s := a.current()
					args := actionExample{Page: p.ID()}
					command := route
					if route == "recent-file" || route == "recent-blame" {
						open := "file.history"
						if route == "recent-blame" {
							open = "file.blame"
						}
						readRun(t, a, wait, open, tabExample{Revision: p.CommitID(), Path: "other.txt"})
						opened := s.current()
						opened.timeline = opened.timeline.WithDraft(opened.timeline.Draft().WithText("retained cold search draft"))
						saved := pageSnapshot(opened)
						visit := rememberRecentPage(t, a, opened)
						closePageForTest(t, a, s)
						cold := newPage(s.repo, opened.Title(), opened.Kind())
						applyPageInputs(cold, saved)
						cold.awaitRestore(&saved)
						s.pages.Append(cold)
						args = actionExample{Target: navigator.RecordID(visit)}
						command = "navigation.recent.open"
					} else if route == "history.locate" {
						args.Target = p.ParentAt(0)
					}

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
					if s.pages.Len() != 2 {
						t.Fatal("cold cache duplicated page")
					}
					if mode == "confirmed" && s.current().timeline.Draft().Text() != "retained cold search draft" {
						t.Fatal("cold page draft lost")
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
