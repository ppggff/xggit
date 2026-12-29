package app

import (
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/detail"

	"xggit/internal/gitread"
)

func TestRealConflictSourcesAbsentStagesAndRestore(t *testing.T) {
	d := t.TempDir()
	run := func(args ...string) ([]byte, error) {
		c := exec.Command("git", append([]string{"-C", d, "-c", "commit.gpgsign=false"}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
		return c.CombinedOutput()
	}
	g := func(args ...string) {
		t.Helper()
		if out, e := run(args...); e != nil {
			t.Fatal(args, string(out), e)
		}
	}
	put := func(name, body string) {
		t.Helper()
		if e := os.WriteFile(filepath.Join(d, name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	g("init", "-b", "main")
	put("regular.txt", "base\n")
	put("deleted.txt", "base\n")
	g("add", ".")
	g("commit", "-m", "base")
	g("checkout", "-b", "theirs")
	put("regular.txt", "theirs\n")
	put("deleted.txt", "theirs\n")
	put("added.txt", "theirs\n")
	g("add", ".")
	g("commit", "-m", "theirs")
	g("checkout", "main")
	put("regular.txt", "ours\n")
	g("rm", "deleted.txt")
	put("added.txt", "ours\n")
	g("add", ".")
	g("commit", "-m", "ours")
	if _, err := run("merge", "theirs"); err == nil {
		t.Fatal("expected actual merge conflicts")
	}
	r, err := gitread.Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	before := map[string][32]byte{}
	for _, name := range []string{"HEAD", "index", "config"} {
		b, _ := os.ReadFile(filepath.Join(d, ".git", name))
		before[name] = sha256.Sum256(b)
	}
	fs, err := r.Conflicts(context.Background())
	if err != nil || len(fs) != 3 {
		t.Fatal(fs, err)
	}
	for _, f := range fs {
		for side := 1; side <= 3; side++ {
			p := newPage(r, "conflict", "working")
			p.installPageState(p.WithScope("conflicts"))
			p.installPageState(p.WithSide(side))
			apply, err := readFile(context.Background(), r, gitread.Comparison{}, 0, side, "conflicts", f)
			if err != nil {
				t.Fatal(f.Path, side, err)
			}
			setFileIdentity(p, f)
			(&App{}).installFileContent(p, apply)
			absent := f.Path == "added.txt" && side == 1 || f.Path == "deleted.txt" && side == 2
			if absent {
				if p.hasSource() || p.fileBody.Loaded() || !strings.Contains(p.info.Notice(), "不存在所选版本") {
					t.Fatal("missing stage faked content", f.Path, side, p.info.Notice())
				}
			} else {
				want := []string{"", "base\n", "ours\n", "theirs\n"}[side]
				if p.fileBody.Text() != want {
					t.Fatal(f.Path, side, p.fileBody.Text(), p.info.Notice())
				}
			}
			restored := newPage(r, "conflict", "working")
			applyPageInputs(restored, capturePage(p))
			if restored.Scope() != "conflicts" || restored.Side() != side || restored.detail.Next().Path != f.Path {
				t.Fatal("conflict identity lost")
			}
		}
	}
	for name, hash := range before {
		b, _ := os.ReadFile(filepath.Join(d, ".git", name))
		if sha256.Sum256(b) != hash {
			t.Fatal("query changed", name)
		}
	}
}
func TestShallowBoundaryDoesNotInventRootDiff(t *testing.T) {
	a, p, wait := readingFixture(t)
	p.repo.Shallow = true
	{
		updatedCommit := p.Commit()
		updatedCommit.Shallow = true
		p.installPageState(p.WithCommit(updatedCommit))
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old = ""
		p.installPageState(p.WithComparison(updatedComparison))
	}
	for i := range p.timeline.Commits() {
		if p.timeline.ID(i) == p.CommitID() {
			{
				nextCommits := p.timeline.Commits()
				nextCommits[i].Shallow = true
				p.timeline = p.timeline.WithCommits(nextCommits)
			}
		}
	}
	p.files = p.files.WithFiles([]gitread.File{{Path: "stale"}}, p.Mode() == 1)
	p.installPageState(p.WithPath("stale"))
	readRun(t, a, wait, "history.select", historyChoiceInput{Commits: []string{p.CommitID()}, Mode: "replace"})
	if p.files.Len() != 0 || p.CurrentPath() != "" || !strings.Contains(p.info.Notice(), "浅克隆边界") {
		t.Fatal("shallow boundary invented added-file diff")
	}
	if !strings.Contains(p.timeline.CountDetail(p.repo != nil && p.repo.Shallow, english.Text(nil)), "浅克隆") {
		t.Fatal("shallow history called complete")
	}
}

func TestExplicitComparisonAtShallowBoundaryIsAllowed(t *testing.T) {
	p := newPage(&gitread.Repo{}, "compare", "compare")
	p.installPageState(p.WithCommit(gitread.Commit{OID: "boundary", Shallow: true}))
	p.installPageState(p.WithComparison(gitread.Comparison{Old: "another-local-commit", New: "boundary"}))
	if p.timeline.Selected().Len() != 0 || detail.MissingParent(p.detail.Next().ModeFor(p.Mode()), p.ReadingTarget(), p.CommitShallow()) {
		t.Fatal("fixed comparison rejected despite explicit local endpoint")
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old = ""
		p.installPageState(p.WithComparison(updatedComparison))
	}
	if !detail.MissingParent(p.detail.Next().ModeFor(p.Mode()), p.ReadingTarget(), p.CommitShallow()) {
		t.Fatal("automatic shallow-parent comparison allowed")
	}
	p.installPageState(p.WithMode(1))
	if detail.MissingParent(p.detail.Next().ModeFor(p.Mode()), p.ReadingTarget(), p.CommitShallow()) {
		t.Fatal("shallow tree browsing rejected")
	}
}
