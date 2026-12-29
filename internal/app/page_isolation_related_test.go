package app

import (
	"context"
	"fmt"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
)

func TestPageIsolationRelatedReferencesCreatesIndependentHistory(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	root, err := p.repo.Resolve(context.Background(), "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "history.scope", historyMenuInput{Page: p.ID(), Mode: "only", Target: main})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted draft"))
	p.sidebar = p.sidebar.WithFilter("original")
	before := capturePage(p)
	result := wait(a.ExecuteUICommand(commandRequest("history.related.open", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Target: root})))))
	q := s.current()
	if result.Status != "completed" {
		t.Fatalf("%s: error=%+v detail=%s comparison=%+v commit=%+v", result.Status, result.Error, q.detailJob.Err, q.Comparison(), q.Commit())
	}
	if q == p || q.Kind() != "history" || q.timeline.ReferenceMode() != "selected" || !q.timeline.Included()[main] || !q.timeline.Included()[topic] || len(q.timeline.Included()) != 2 || q.relatedOrigin != root || q.sidebar.Filter() != "" || q.sidebar.Mode() != "选定引用" || q.timeline.Draft().Text() != "" || q.CommitID() != root {
		t.Fatalf("wrong new page: kind=%s included=%v selected=%s result=%s", q.Kind(), q.timeline.Included(), q.CommitID(), result.Status)
	}
	if !reflect.DeepEqual(before, capturePage(p)) {
		t.Fatal("new page changed source")
	}
	saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(q)))
	restored := newPage(q.repo, "restore", "history")
	applyPageInputs(restored, saved)
	if restored.relatedOrigin != root || restored.sidebar.Mode() != "选定引用" || !reflect.DeepEqual(restored.timeline.Included(), q.timeline.Included()) {
		t.Fatal("related context not durable")
	}
	creationGit(t, p.repo.Path, "branch", "added-later", root)
	readRun(t, a, wait, "page.refresh", cmdexec.Address{Page: q.ID()})
	if len(q.timeline.Included()) != 2 || q.timeline.Included()["refs/heads/added-later"] {
		t.Fatal("refresh recomputed related set")
	}
	// The generic selected view excludes unrelated non-reference rows.
	view := sidebarContext(s, q)
	if sidebarSource(&view).Allows("working", "") || sidebarSource(&view).Allows("branch", "refs/heads/added-later") || !sidebarSource(&view).Allows("branch", main) {
		t.Fatal("selected view does not follow page range")
	}
	refs, err := q.repo.ContainingReferences(context.Background(), root)
	if err != nil || len(refs) != 3 {
		t.Fatal(refs, err)
	}
}

func TestPageIsolationRelatedReferencesBackgroundAndCancellation(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprint(cancel), func(t *testing.T) {
			a, p, queue := historyReadFixture(t)
			s := a.current()
			q := newPage(p.repo, "other", "history")
			s.pages.Append(q)
			s.pages.SelectAt(1)
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("source draft"))
			before := capturePage(p)
			result := a.ExecuteUICommand(commandRequest("history.related.open", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Target: p.repo.Head}))))
			if result.Status != "accepted" {
				t.Fatalf("start: %s %+v", result.Status, result.Error)
			}
			if cancel {
				stopped := a.ExecuteUICommand(commandRequest("page.cancel", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))))
				if stopped.Status != "completed" {
					t.Fatalf("cancel: %s %+v", stopped.Status, stopped.Error)
				}
			}
			result = finishHistorySelection(t, a, queue, result)
			want := 3
			if cancel {
				want = 2
			}
			if s.pages.Len() != want || s.current() != q || !reflect.DeepEqual(before, capturePage(p)) {
				t.Fatalf("background/cancel changed source or focus: pages=%d status=%s", s.pages.Len(), result.Status)
			}
			if !cancel && result.Status != "completed" {
				t.Fatalf("result: %s %+v", result.Status, result.Error)
			}
		})
	}
}

func TestPageIsolationRelatedReferencesEmptyAndFailureKeepSource(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprint(missing), func(t *testing.T) {
			a, p, wait := readingFixture(t)
			s := a.current()
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsent"))
			before := capturePage(p)
			target := strings.Repeat("f", len(p.repo.Head))
			if !missing {
				cmd := exec.Command("git", "-C", p.repo.Path, "commit-tree", "HEAD^{tree}", "-m", "unreferenced")
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatal(err, string(out))
				}
				target = strings.TrimSpace(string(out))
			}
			result := wait(a.ExecuteUICommand(commandRequest("history.related.open", string(cmdexec.EncodeArgs(tabExample{Page: p.ID(), Target: target})))))
			if s.pages.Len() != 1 || s.current() != p || !reflect.DeepEqual(before, capturePage(p)) {
				t.Fatal("empty/failed lookup changed source")
			}
			if missing && result.Status != "failed" || !missing && result.Status != "completed" {
				t.Fatalf("unexpected status %s: %+v", result.Status, result.Error)
			}
			if !missing && !slices.Contains(lifecycleFacts(result), "history.references.empty") {
				t.Fatal("empty result missing explicit receipt")
			}
		})
	}
}
