package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/previewexec"
)

func waitPreviewClosed(t *testing.T, lifetime *previewexec.Lifetime) {
	t.Helper()
	select {
	case <-lifetime.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("derived readers did not release")
	}
}

func TestPreviewResourcesAreIndependentOfUserRootsAndStayOutOfSnapshots(t *testing.T) {
	a, p, _ := readingFixture(t)
	if p.previewResources == nil || !p.previewResources.Client().Active() {
		t.Fatal("accepted Markdown body has no reading lifetime")
	}
	id := p.previewResources.ID()
	before := a.actions.Snapshot()
	count := a.commands.Len()
	completed, result, failure, generation := p.fileJob.Completed, p.fileJob.Result, p.fileJob.Err, p.fileJob.Seq
	body := p.fileBody.Text()
	source, err := p.previewResources.Client().LoadImage("/README.md")
	if err == nil || source != nil {
		t.Fatal("text unexpectedly decoded as image")
	}
	if p.previewResources.ID() != id || p.fileJob.Completed != completed || p.fileJob.Result != result || p.fileJob.Err != failure || p.fileJob.Seq != generation || p.fileBody.Text() != body || a.commands.Len() != count || !reflect.DeepEqual(a.actions.Snapshot(), before) {
		t.Fatal("derived failure changed body result or created a user root")
	}
	first, second := a.UIState(), a.UIState()
	if first.Repositories[0].Pages[0].PreviewResourceRead != id || second.Repositories[0].Pages[0].PreviewResourceRead != id {
		t.Fatal("pure query lost/recreated reading identity")
	}
	raw, err := json.Marshal(capturePage(p))
	if err != nil || strings.Contains(string(raw), id) || strings.Contains(string(raw), "previewResource") {
		t.Fatal("runtime resource lifetime persisted", err)
	}
}

func TestPreviewResourcesRefreshCloseUndoAndRepositoryRelease(t *testing.T) {
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	first := p.previewResources
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	waitPreviewClosed(t, first)
	if first.Client().Active() || p.previewResources == nil || p.previewResources.ID() == first.ID() {
		t.Fatal("refresh reused invalid resource client")
	}
	main := p.previewResources
	readRun(t, a, wait, "file.history", tabExample{Revision: p.CommitID(), Path: p.CurrentPath()})
	q := a.current().current()
	if q == p || q.previewResources == nil || q.previewResources.ID() == main.ID() {
		t.Fatal("another page shared a file-reading lifetime")
	}
	reading := q.previewResources
	readRun(t, a, wait, "page.close", cmdexec.Empty{})
	waitPreviewClosed(t, reading)
	if reading.Client().Active() || !main.Client().Active() {
		t.Fatal("closing one page canceled another owner")
	}
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	q = a.current().current()
	if q.previewResources == nil || q.previewResources.ID() == reading.ID() || !q.previewResources.Client().Active() {
		t.Fatal("Undo revived canceled resource execution")
	}
	restored := q.previewResources
	readRun(t, a, wait, "repo.close", cmdexec.Empty{})
	waitPreviewClosed(t, main)
	waitPreviewClosed(t, restored)
	if main.Client().Active() || restored.Client().Active() {
		t.Fatal("repository close retained derived readers")
	}
}

func TestPreviewResourcesMergeRetiresOnlyTrulyDiscardedPages(t *testing.T) {
	for _, mode := range []string{"discard", "preserve-foreground", "navigation-cache"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			readRun(t, a, wait, "file.history", tabExample{Revision: p.CommitID(), Path: p.CurrentPath()})
			old := a.current()
			other := old.current()
			retained := other.previewResources
			main := p.previewResources
			if mode != "navigation-cache" {
				old.navigation = navigation{}
			}
			replacement := newRepositorySession(historyread.Repository{Repo: p.repo})
			q := replacement.pages.At(0)
			q.installPageState(q.WithPath(p.CurrentPath()).WithRevision(p.SourceRevision()))
			q.fileBody = q.fileBody.WithRaw(append([]byte(nil), p.fileBody.Raw()...))
			setBodySourceFixture(q, textCode(q.CurrentPath(), q.fileBody.Raw()))
			a.installMarkdownRead(q, p.repo, q.SourceRevision(), q.CurrentPath(), gitread.NewBinding(a.gitExecutor()))
			prepared := q.previewResources
			defer prepared.Close()
			if prepared.Client().Active() {
				t.Fatal("unaccepted replacement ran resources")
			}
			a.retireMergedSessionJobs(replacement, true)
			a.installSessionState(replacement, p.repo.Location(), true, true)
			if mode == "preserve-foreground" {
				preserveMergedReading(replacement, old)
			}
			a.startPreviewResources()
			if !retained.Client().Active() {
				t.Fatal("merge canceled transferred page")
			}
			if mode == "discard" {
				waitPreviewClosed(t, main)
				if main.Client().Active() || !prepared.Client().Active() {
					t.Fatal("discarded main remained active")
				}
			} else {
				if !main.Client().Active() {
					t.Fatal("merge canceled retained reading")
				}
				if mode == "navigation-cache" {
					replacement.navigation = navigation{}
					a.startPreviewResources()
					waitPreviewClosed(t, main)
					if main.Client().Active() {
						t.Fatal("evicted navigation cache kept resource owner")
					}
				}
			}
			a.stopAllPreviewResources()
			waitPreviewClosed(t, retained)
		})
	}
}
