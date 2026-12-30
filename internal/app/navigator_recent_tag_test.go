package app

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
)

func recentTagGit(t *testing.T, a *App, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", a.current().repo.Path, "-c", "tag.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fixture git %v: %s (%v)", args, out, err)
	}
	return strings.TrimSpace(string(out))
}

func recentTagFixture(t *testing.T, a *App, kind string) navVisit {
	t.Helper()
	name, target := "recent-"+kind, "HEAD"
	switch kind {
	case "blob":
		target = "HEAD:other.txt"
	case "tree":
		target = "HEAD^{tree}"
	case "nested":
		recentTagGit(t, a, "tag", "-a", "recent-inner", "-m", "Inner annotation", "HEAD")
		target = "refs/tags/recent-inner"
	}
	if kind == "lightweight" {
		recentTagGit(t, a, "tag", name, target)
	} else {
		recentTagGit(t, a, "tag", "-a", name, "-m", "Frozen annotation "+kind, target)
	}
	object := recentTagGit(t, a, "rev-parse", "refs/tags/"+name)
	info, err := a.current().repo.TagInfo(context.Background(), object)
	if err != nil {
		t.Fatal(err)
	}
	info.Name = "refs/tags/" + name
	p := newPage(a.current().repo, "Tag · "+name, "tag")
	p.State, p.tagContent = p.WithRevision(object), tag.ContentOf(info, info.Name)
	p.nameTag(info.Name)
	a.current().pages.Append(p)
	v := rememberRecentPage(t, a, p)
	closePageForTest(t, a, a.current())
	return v
}

func TestRecentTagRebuildFrozenObjectsRealGit(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		for _, kind := range []string{"annotated", "lightweight", "blob", "tree", "nested", "moved", "deleted"} {
			t.Run(format+"/"+kind, func(t *testing.T) {
				a, origin, wait := readingFixture(t, format)
				v := recentTagFixture(t, a, kind)
				if kind == "moved" {
					recentTagGit(t, a, "tag", "-f", "-a", "recent-moved", "-m", "New target", "HEAD^")
				}
				if kind == "deleted" {
					recentTagGit(t, a, "tag", "-d", "recent-deleted")
				}
				before := viewerFingerprint(t, origin.repo.Path)
				data, _ := json.Marshal(a.prefs.NavigatorRecent)
				a.prefs.NavigatorRecent = navRecents{}
				if err := json.Unmarshal(data, &a.prefs.NavigatorRecent); err != nil {
					t.Fatal(err)
				}
				state := a.UIState().Repositories[0].RecentPages[0]
				if state.Disabled != "" || state.PageID != "" || state.Revision != v.PageTarget.Revision {
					t.Fatal(state)
				}
				a.selectPanelCommand("navigation.recent.open")
				if !slicesContain(a.commandSuggestions("navigation.recent.open", "target").IDs, state.ID) {
					t.Fatal("no command candidate")
				}
				r := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: state.ID}))))
				if r.Status != "accepted" || a.current().current() != origin || a.current().pages.Len() != 1 {
					t.Fatal("published before read", r)
				}
				if done := wait(r); done.Status != "completed" {
					t.Fatal(done)
				}
				p := a.current().current()
				if p.Kind() != "tag" || !p.tagContent.Loaded() || p.tagContent.Info().OID != v.PageTarget.Revision || p.tagContent.Info().Name != v.PageTarget.Name || pageIdentityFor(p).Key != v.Target {
					t.Fatal("changed frozen tag", p.tagContent)
				}
				if kind == "blob" && p.tagContent.Info().TargetType != "blob" || kind == "tree" && p.tagContent.Info().TargetType != "tree" {
					t.Fatal(p.tagContent)
				}
				if kind == "lightweight" && p.tagContent.Info().Annotated || kind != "lightweight" && !p.tagContent.Info().Annotated {
					t.Fatal(p.tagContent)
				}
				if kind == "moved" && p.tagContent.Info().Message != "Frozen annotation moved\n" {
					t.Fatal("read current reference", p.tagContent)
				}
				detail := p.tagContent
				readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: state.ID})
				if a.current().pages.Len() != 2 || a.current().current() != p || p.tagContent != detail {
					t.Fatal("exact reuse rebuilt page")
				}
				if !reflect.DeepEqual(before, viewerFingerprint(t, origin.repo.Path)) {
					t.Fatal("read changed repo")
				}
			})
		}
	}
}

func TestRecentTagMissingOrInvalidKeepsOrigin(t *testing.T) {
	for _, mode := range []string{"missing", "name-only", "empty-name", "extra-field", "nul-name", "summary"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			v := recentTagFixture(t, a, "annotated")
			switch mode {
			case "missing":
				oid := v.PageTarget.Revision
				if err := os.Remove(filepath.Join(origin.repo.Common, "objects", oid[:2], oid[2:])); err != nil {
					t.Fatal(err)
				}
			case "name-only":
				v = rewriteRecentTarget(v, func(x *navPageTarget) { x.Revision = "refs/tags/recent-annotated" })
			case "empty-name":
				v = rewriteRecentTarget(v, func(x *navPageTarget) { x.Name = "" })
			case "extra-field":
				v = rewriteRecentTarget(v, func(x *navPageTarget) { x.Text = "unrelated" })
			case "nul-name":
				v = rewriteRecentTarget(v, func(x *navPageTarget) { x.Name = "bad\x00name" })
			case "summary":
				v.PageTarget = nil
			}
			a.prefs.NavigatorRecent = navigator.Records([]navVisit{v})
			r := wait(a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(v)})))))
			want := "rejected"
			if mode == "missing" {
				want = "failed"
			}
			if r.Status != want || a.current().current() != origin || a.current().pages.Len() != 1 {
				t.Fatal("bad target published", r)
			}
		})
	}
}

func TestRecentTagExplicitReadRecordsButRestoreReadDoesNot(t *testing.T) {
	a, _, _ := readingFixture(t)
	recentTagGit(t, a, "tag", "-a", "explicit", "-m", "Explicit tag")
	s := a.current()
	queue := make(chan func(), 10)
	a.uiPost = func(fn func()) { queue <- fn }
	refs, err := s.repo.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	r := a.ExecuteUICommand(a.pageExportRequest("tag.open", tabExample{Repository: a.repositoryCommandKey(s), Target: "refs/tags/explicit"}))
	if r.Status != "accepted" {
		t.Fatal("formal tag open failed", r.Status, r.Error)
	}
	p := s.current()
	for _, v := range a.prefs.NavigatorRecent.All() {
		if v.PageKind == "tag" {
			t.Fatal("recorded before successful read")
		}
	}
	apply := func() {
		t.Helper()
		select {
		case fn := <-queue:
			fn()
		case <-time.After(10 * time.Second):
			t.Fatal("tag read timed out")
		}
	}
	apply()
	if !p.tagContent.Loaded() || a.prefs.NavigatorRecent.Len() == 0 || a.prefs.NavigatorRecent.At(0).PageKind != "tag" || a.prefs.NavigatorRecent.At(0).PageTarget.Revision != p.tagContent.Info().OID {
		t.Fatal("normal UI open did not record frozen page")
	}
	saved, _ := json.Marshal(a.prefs.NavigatorRecent)
	r = a.ExecuteUICommand(a.pageExportRequest("page.refresh", cmdexec.Address{Page: p.ID()}))
	r = waitReadLifecycle(t, a, queue, r)
	if r.Status != "completed" {
		t.Fatal("formal refresh failed", r.Status, r.Error)
	}
	after, _ := json.Marshal(a.prefs.NavigatorRecent)
	if !reflect.DeepEqual(saved, after) {
		t.Fatal("restoration rewrote recent records")
	}
	closePageForTest(t, a, s)
	states := a.recentPageStates(s)
	if len(states) == 0 || states[0].Disabled != "" || states[0].PageID != "" {
		t.Fatal("normal close lost reconstructable target", states)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("tag.open", tabExample{Repository: a.repositoryCommandKey(s), Target: "refs/tags/does-not-exist"}))
	if r.Status != "rejected" || len(r.Tasks) != 0 || len(r.Receipts) != 0 {
		t.Fatal("unknown tag was not rejected before publication", r)
	}
	r = a.ExecuteUICommand(a.pageExportRequest("tag.open", tabExample{Repository: a.repositoryCommandKey(s), Target: strings.Repeat("f", 40)}))
	if r.Status != "accepted" {
		t.Fatal("missing frozen object read was not admitted", r.Status, r.Error)
	}
	apply()
	if done, _ := a.UICommandResult(r.RequestID); done.Status != "failed" {
		t.Fatal("missing tag object falsely completed", done.Status, done.Error)
	}
	after, _ = json.Marshal(a.prefs.NavigatorRecent)
	if !reflect.DeepEqual(saved, after) {
		t.Fatal("failed tag read recorded a target")
	}
}

func TestRecentTagExplicitReuseSupersedesPendingRecentOpen(t *testing.T) {
	a, history, wait := readingFixture(t)
	v := recentTagFixture(t, a, "annotated")
	readRun(t, a, wait, "navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)})
	s := a.current()
	origin := s.current()
	refs, err := s.repo.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	p := newPage(s.repo, "comparison", "compare")
	p.installPageState(p.WithComparison(gitread.Comparison{Old: history.Commit().Parents[0], New: s.repo.Head}))
	s.pages.Append(p)
	compare := rememberRecentPage(t, a, p)
	closePageForTest(t, a, s)
	queue := make(chan func(), 10)
	a.uiPost = func(fn func()) { queue <- fn }
	r := a.ExecuteUICommand(a.pageCommandRequest("navigation.recent.open", string(cmdexec.EncodeArgs(navigatorInput{Target: navigator.RecordID(compare)}))))
	var callback func()
	select {
	case callback = <-queue:
	case <-time.After(10 * time.Second):
		t.Fatal("recent read did not finish")
	}
	explicit := a.ExecuteUICommand(a.pageExportRequest("tag.open", tabExample{Repository: a.repositoryCommandKey(s), Target: v.PageTarget.Name}))
	if explicit.Status != "completed" {
		t.Fatal("explicit tag reuse failed", explicit.Status, explicit.Error)
	}
	callback()
	done, _ := a.UICommandResult(r.RequestID)
	if s.current() != origin || done.Status != "canceled" {
		t.Fatal("older recent request replaced explicit tag reuse", done)
	}
}
