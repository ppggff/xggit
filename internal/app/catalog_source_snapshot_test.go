package app

import (
	"context"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func TestCatalogSourceReadingWorktreeChoiceKeepsOtherPagesRawAndInversePayloads(t *testing.T) {
	a, s, p, _, _ := makeLinkedUndo(t, "favorite")
	_ = a
	oldPath := p.repo.Location()
	newRepo := *p.repo
	newRepo.Path = p.repo.Path + "/owned-linked-location"
	secondary := newPage(p.repo, "other source page", "blame")
	secondary.timeline = secondary.timeline.WithDraft(secondary.timeline.Draft().WithText("keep raw secondary query"))
	s.pages.Append(secondary)
	s.pages.SelectAt(1)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("latest original main input"))
	cached := newPage(&newRepo, "cached target worktree", "history")
	cached.timeline = cached.timeline.WithDraft(cached.timeline.Draft().WithText("cached worktree raw input"))
	s.workPages = map[string]*page{p.repo.Path: p, newRepo.Path: cached}
	saved, err := cloneCatalogReading(captureSessionReading(s))
	if err != nil {
		t.Fatal(err)
	}
	before := cmdkernel.Key(saved)
	v, err := prepareCatalogSourceReading(saved, &newRepo)
	if err != nil {
		t.Fatal(err)
	}
	if v.Path != newRepo.Location() || v.Active != 0 || len(v.Pages) != 2 || v.Pages[0].PageID != cached.id || v.Pages[0].Inputs.Text != "cached worktree raw input" || v.Pages[1].PageID != secondary.id || v.Pages[1].Inputs.Text != "keep raw secondary query" || len(v.WorkPages) != 1 || v.WorkPages[0].Path != oldPath || v.WorkPages[0].Inputs.Text != "latest original main input" || !reflect.DeepEqual(v.Undo, saved.Undo) {
		t.Fatal("worktree source plan discarded or mixed existing reading/inverse state")
	}
	v.WorkPages[0].Inputs.Text = "mutate detached result"
	if cmdkernel.Key(saved) != before || p.timeline.Draft().Text() != "latest original main input" {
		t.Fatal("prepared source snapshot borrowed original nested state")
	}
}

func TestCatalogSourceReadingNewWorktreeKeepsOldMainAndCanonicalPages(t *testing.T) {
	_, p, _ := readingFixture(t)
	saved := savedSession{Path: p.repo.Location(), Pages: []savedPage{pageSnapshot(p)}, Active: 0}
	r := *p.repo
	r.Path = p.repo.Path + "/new-source-worktree"
	v, err := prepareCatalogSourceReading(saved, &r)
	if err != nil {
		t.Fatal(err)
	}
	if v.Pages[0].Path != r.Location() || v.Pages[0].PageID == p.id || len(v.WorkPages) != 1 || v.WorkPages[0].PageID != p.id || v.WorkPages[0].Commit != p.commit.OID || v.WorkPages[0].Inputs.Text != p.timeline.Draft().Text() {
		t.Fatal("new worktree source plan lost old page")
	}
}

func TestCatalogSourceInstallationProposalKeepsLiveIdentityOrSeparateSourceReading(t *testing.T) {
	for _, kind := range []string{"program", "different-source", "linked-worktree"} {
		t.Run(kind, func(t *testing.T) {
			a, s, p, _, _ := makeLinkedUndo(t, "favorite")
			// The inverse fixture owns a live Store; close it before the catalog
			// fixture explicitly opens its own store generation.
			a.resume.store.Close()
			a.resume = nil
			catalogLoadForTest(t, a)
			a.syncCatalog(p.repo)
			base, _ := a.catalog.Store().Snapshot().Resolve(p.repo.Identity())
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("source proposal raw must survive"))
			oldRepo := s.repo
			args := cmdexec.Args{Repository: base.SourceID, Git: "/usr/bin/git", Present: map[string]bool{"repository": true, "git": true}}
			if kind == "different-source" {
				args.Path = secondSourceRepo(t)
				args.Present["path"] = true
			}
			if kind == "linked-worktree" {
				args.Path = filepath.Join(t.TempDir(), "source-proposal-linked")
				if out, err := exec.Command("git", "-C", p.repo.Path, "-c", "core.hooksPath=/dev/null", "worktree", "add", "--detach", args.Path, "HEAD").CombinedOutput(); err != nil {
					t.Fatal(err, string(out))
				}
				args.Present["path"] = true
			}
			v, err := a.resolveCatalogSource("repo.source.configure", args)
			if err != nil {
				t.Fatal(err)
			}
			prepared, err := historyread.Discover(gitread.WithBinding(context.Background(), v.binding), v.change.Location(), v.change.Expected())
			if err != nil {
				t.Fatal(err)
			}
			ref, err := v.change.Observed(catalogFound(prepared.Repo))
			if err != nil {
				t.Fatal(err)
			}
			before := cmdkernel.Key(a.catalog.Store().Snapshot())
			plan, err := a.prepareCatalogSourceInstallation(v, prepared, ref)
			if err != nil {
				t.Fatal(err)
			}
			if a.current() != s || s.current() != p || s.repo != oldRepo || p.timeline.Draft().Text() != "source proposal raw must survive" || cmdkernel.Key(a.catalog.Store().Snapshot()) != before || plan.state.Sessions[0].SourceID != ref.SourceID {
				t.Fatal("proposal published or mixed source identity")
			}
			if kind == "different-source" {
				reading, ok := plan.state.SourceReadings[catalogSessionKey(base)]
				if plan.reused || plan.target == s || len(plan.retired) != 1 || !ok || reading.Pages[0].Inputs.Text != p.timeline.Draft().Text() || !reflect.DeepEqual(reading.Undo, saveUndo(s.undo.Entries(false))) || plan.target.current().timeline.Draft().Text() == p.timeline.Draft().Text() {
					t.Fatal("separate source inherited or discarded original reading")
				}
			} else {
				if !plan.reused || plan.target != s || len(plan.retired) != 0 || !reflect.DeepEqual(plan.state.Sessions[0].Undo, saveUndo(s.undo.Entries(false))) {
					t.Fatal("same canonical source proposed replacing live/inverse identity")
				}
				if kind == "program" && plan.page != p {
					t.Fatal("program-only edit changed active page identity")
				}
				if kind == "linked-worktree" && (plan.page == p || plan.runtime.workPages[p.repo.Path] != p || len(plan.state.Sessions[0].WorkPages) == 0) {
					t.Fatal("linked source worktree discarded old main page")
				}
			}
		})
	}
}
