package app

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestPageIsolationExternalFetchKeepsBothPageContexts(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	git := func(dir string, args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	peer := filepath.Join(t.TempDir(), "peer")
	git(p.repo.Path, "clone", "--quiet", p.repo.Path, peer)
	git(p.repo.Path, "fetch", peer, "HEAD:refs/remotes/fixture/tracked")
	p.timeline = p.timeline.WithReferenceMode("selected")
	p.timeline = p.timeline.WithIncluded(map[string]bool{"refs/remotes/fixture/tracked": true})
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text, nextQuery.Kind = "", ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("foreground draft"))
	other := newPage(p.repo, "other", "history")
	other.timeline = other.timeline.WithReferenceMode("selected")
	other.timeline = other.timeline.WithIncluded(map[string]bool{"refs/heads/missing-but-retained": true})
	other.sidebar, other.timeline = other.sidebar.WithFilter("own sidebar filter"), other.timeline.WithDraft(other.timeline.Draft().WithText("background draft"))
	s.pages.Append(other)
	for i := 0; i < 2; i++ {
		a.maintainExternalReads()
		externalDrain(t, a, p, q)
	}
	before, background := capturePage(p), capturePage(other)
	visits := workspaceVisits(t, a)
	oldBody, count := p.fileBody.Model(), p.timeline.Len()
	git(peer, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "external fetched commit")
	git(p.repo.Path, "fetch", peer, "HEAD:refs/remotes/fixture/tracked")
	s.external = s.external.CheckAt(time.Time{})
	for i := 0; i < 2; i++ {
		a.maintainExternalReads()
		externalDrain(t, a, p, q)
	}
	after := capturePage(p)
	if p.timeline.Len() != count+1 || p.externalDirty || after.Commit != before.Commit || p.fileBody.Model() != oldBody || !reflect.DeepEqual(after.Inputs, before.Inputs) || !reflect.DeepEqual(after.Included, before.Included) {
		t.Fatal("external fetch failed to refresh while retaining foreground context")
	}
	state := a.UIState().Repositories[0]
	if !state.Freshness.Pending || state.Pages[0].ExternalDirty || !state.Pages[1].ExternalDirty || workspaceVisits(t, a) != visits {
		t.Fatal("external invalidation went to the wrong page or changed navigation")
	}
	if !reflect.DeepEqual(background, capturePage(other)) || s.current() != p {
		t.Fatal("external fetch changed background context or activation")
	}
}
