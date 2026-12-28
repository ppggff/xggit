package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/refname"
	"xggit/internal/workspacenav"
)

func TestCompletionRejectsCanceledAndReorderedResults(t *testing.T) {
	a := &App{}
	j := &cmdexec.Slot{Busy: true}
	old := j.Seq
	applied := 0
	j.Stop()
	j.Busy = true
	a.completeTask(j, old, func() { applied += 100 }, errors.New("old error"), cmdkernel.DiscardCanceledRead)
	if applied != 0 || !j.Busy || j.Err != "" {
		t.Fatal("stale result changed new request", j)
	}
	a.completeTask(j, j.Seq, func() { applied++ }, nil, cmdkernel.DiscardCanceledRead)
	if applied != 1 || j.Busy {
		t.Fatal("current result missing")
	}
	j.Busy = true
	generation := j.Seq
	j.Stop()
	a.completeTask(j, generation, func() { applied += 100 }, errors.New("late cleanup"), cmdkernel.DiscardCanceledRead)
	if applied != 1 || j.Err != "" {
		t.Fatal("canceled cleanup applied")
	}
	a.closing = true
	a.completeTask(j, j.Seq, func() { applied += 100 }, nil, cmdkernel.DiscardCanceledRead)
	if applied != 1 {
		t.Fatal("closed application updated")
	}
}
func TestLargeFileOptInAndOldIdentityCleanup(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("git %v: %v %s", args, e, b)
		}
	}
	git("init", "-q")
	text := strings.Repeat("x", gitread.MaxBlob+1)
	if e := os.WriteFile(filepath.Join(dir, "large.txt"), []byte(text), 0600); e != nil {
		t.Fatal(e)
	}
	git("add", ".")
	git("commit", "-qm", "large")
	r, err := gitread.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	size, err := r.BlobSize(context.Background(), r.Head, "large.txt")
	if err != nil || size != int64(len(text)) {
		t.Fatal(size, err)
	}
	p := newPage(r, "file", "compare")
	p.installPageState(p.WithMode(1))
	{
		updatedComparison := p.Comparison()
		updatedComparison.New = r.Head
		p.installPageState(p.WithComparison(updatedComparison))
	}
	f := gitread.File{Path: "large.txt"}
	apply, err := readFile(context.Background(), r, p.Comparison(), 1, 0, "", f)
	if err != nil {
		t.Fatal(err)
	}
	setFileIdentity(p, f)
	(&App{}).installFileContent(p, apply)
	if !p.fileBody.Large() || p.fileBody.Size() != size || len(p.fileBody.Text()) != 0 || p.hasSource() {
		t.Fatal("automatic payload loaded")
	}
	apply, err = readFileLimit(context.Background(), r, p.Comparison(), 1, 0, "", f, gitread.MaxOutput)
	if err != nil {
		t.Fatal(err)
	}
	setFileIdentity(p, f)
	(&App{}).installFileContent(p, apply)
	if p.fileBody.Large() || len(p.fileBody.Text()) != len(text) || !p.hasSource() {
		t.Fatal("opt-in payload missing")
	}

	oldHead := r.Head
	if err := os.WriteFile(filepath.Join(dir, "large.txt"), []byte("small\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "shrink")
	fresh, err := gitread.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	comp := gitread.Comparison{Old: oldHead, New: fresh.Head}
	apply, err = readFile(context.Background(), fresh, comp, 0, 0, "", f)
	if err != nil {
		t.Fatal(err)
	}
	setFileIdentity(p, f)
	(&App{}).installFileContent(p, apply)
	if !p.fileBody.Large() || p.fileBody.DiffSize() != size || p.fileBody.Size() != 6 || p.hasDiff() {
		t.Fatal("large old side bypassed opt-in")
	}
	p.fileBody = p.fileBody.WithNotice(&gitread.SubmoduleInfo{Recorded: "old"}, p.fileBody.Large(), p.fileBody.Size(), p.fileBody.DiffSize())
	p.clearCommitDetails("empty")
	if p.fileBody.Module() != nil || p.fileBody.Large() || p.fileBody.Size() != 0 {
		t.Fatal("old inspector identity survived")
	}
}
func TestNonCommitTagCannotBecomeHistoryRoot(t *testing.T) {
	s := &session{repo: &gitread.Repo{Head: "head"}, refs: []gitread.Ref{{Name: "refs/tags/blob", Kind: "tag", OID: "blob", TargetType: "blob"}, {Name: "refs/tags/commit", Kind: "tag", OID: "commit", TargetType: "commit"}}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{})
	if strings.Contains(strings.Join(s.tips(s.current()), ","), "blob") || refname.HasHistory(s.refs, "refs/tags/blob") {
		t.Fatal("blob became history tip")
	}
	p := newPage(s.repo, "Tag · blob", "tag")
	p.installPageState(p.WithRevision("object"))
	p.nameTag("refs/tags/blob")
	saved := pageSnapshot(p)
	q := newPage(s.repo, saved.Title, saved.Kind)
	applyPageInputs(q, saved)
	if q.SourceRevision() != "object" || q.tag.Name() != "refs/tags/blob" || q.timeline.Draft().Text() != q.tag.Name() {
		t.Fatal("tag object identity lost")
	}
}

func TestTagAliasesAndFileOnlyRefreshIdentity(t *testing.T) {
	r := &gitread.Repo{}
	p := newPage(r, "Tag · first", "tag")
	p.installPageState(p.WithRevision("same-object"))
	p.nameTag("refs/tags/first")
	s := &session{pages: workspacenav.Of(p)}
	h := tagHost{owner: s, location: r.Location()}
	if _, ok := h.Find(tag.Target{Name: "refs/tags/second", Object: "same-object"}); ok {
		t.Fatal("alias reused wrong tag name")
	}
	if found, ok := h.Find(tag.Target{Name: "refs/tags/first", Object: "same-object"}); !ok || found.(tagPage).page != p {
		t.Fatal("same tag not reused")
	}
	p = newPage(r, "working result", "compare")
	p.installPageState(p.WithMode(1))
	{
		updatedComparison := p.Comparison()
		updatedComparison.New = "WORKTREE"
		p.installPageState(p.WithComparison(updatedComparison))
	}
	p.installPageState(p.WithPath("chosen.go"))
	p.installPageState(p.WithFile(gitread.File{Path: p.CurrentPath()}))
	if !p.RefreshesSingleFile(p.fileBody.HasModule()) {
		t.Fatal("WORKTREE single file would be read as a tree")
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.New = "commit"
		p.installPageState(p.WithComparison(updatedComparison))
	}
	p.fileBody = p.fileBody.WithNotice(&gitread.SubmoduleInfo{Path: "modules/demo"}, p.fileBody.Large(), p.fileBody.Size(), p.fileBody.DiffSize())
	if !p.RefreshesSingleFile(p.fileBody.HasModule()) {
		t.Fatal("module would lose selected entry")
	}
}
func TestTagContentBelongsToItsNameAndObject(t *testing.T) {
	p := newPage(&gitread.Repo{}, "Tag · one", "tag")
	p.installPageState(p.WithRevision("object"))
	p.nameTag("refs/tags/one")
	p.tagContent = tag.ContentOf(gitread.TagInfo{OID: "object"}, "refs/tags/one")
	document := tagDocumentIdentity(p)
	if !tagShown(p) {
		t.Fatal("the content of the tag is not ready")
	}
	p.nameTag("refs/tags/two")
	if tagShown(p) || tagDocumentIdentity(p) == document {
		t.Error("another tag of the same object shows this content")
	}
	p.nameTag("refs/tags/one")
	p.installPageState(p.WithRevision("other"))
	if tagShown(p) || tagDocumentIdentity(p) == document {
		t.Error("another object shows this content")
	}
}

func TestOversizedPatchFallsBackToSelectedSource(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("git %v: %v %s", args, e, b)
		}
	}
	git("init", "-q")
	n := (16 << 20) + 1024
	if err := os.WriteFile(filepath.Join(dir, "large.txt"), []byte(strings.Repeat("a", n)), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "base")
	if err := os.WriteFile(filepath.Join(dir, "large.txt"), []byte(strings.Repeat("b", n)), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := gitread.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	comp := gitread.Comparison{Scope: "unstaged"}
	f := gitread.File{Path: "large.txt", Status: "M"}
	patch, patchErr := r.PatchContext(context.Background(), comp, f, false)
	t.Logf("patch bytes %d err %v prefix %.90s", len(patch), patchErr, patch)
	apply, err := readFileLimit(context.Background(), r, comp, 0, 0, "unstaged", f, gitread.MaxOutput)
	if err != nil {
		t.Fatal("patch cap prevented source loading", err)
	}
	p := newPage(r, "working", "working")
	setFileIdentity(p, f)
	(&App{}).installFileContent(p, apply)
	if p.hasDiff() || !p.hasSource() || len(p.fileBody.Text()) != n || p.Preview() != 1 || !strings.Contains(p.info.Notice(), "Diff 超过") {
		t.Fatal("missing source fallback", p.Preview(), p.info.Notice(), len(p.fileBody.Text()))
	}
}

func TestUnavailableRepositoryRetainsSessionAndCanClose(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	original := savedSession{Path: "/missing/repo", Active: 1, Included: map[string]bool{"refs/heads/topic": true}, Pages: []savedPage{{Kind: "history", Commit: "commit", CurrentPath: "file.go"}, {Kind: "blame", SourceRev: "version", CurrentPath: "old.go", BlameRow: 3}}}
	a := &App{prefs: defaults()}
	a.addUnavailable(original, errors.New("missing"), true)
	a.captureSessions()
	if len(a.prefs.OpenSessions) != 1 || !reflect.DeepEqual(a.prefs.OpenSessions[0], original) {
		t.Fatal("failed open erased saved pages", a.prefs.OpenSessions)
	}
	a.addUnavailable(original, errors.New("still missing"), true)
	if a.sessions.Len() != 1 || a.current().unavailable.Reason() != "still missing" {
		t.Fatal("retry duplicated placeholder")
	}
	closeRepositoryForTest(t, a)
	if len(a.prefs.OpenSessions) != 0 {
		t.Fatal("explicitly closed placeholder resurrected")
	}
}
func TestLargeOtherSideDoesNotBlockSmallSelectedSource(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("git %v: %v %s", args, e, b)
		}
	}
	git("init", "-q")
	file, err := os.Create(filepath.Join(dir, "large.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Truncate(40 << 20); err != nil {
		t.Fatal(err)
	}
	file.Close()
	git("add", ".")
	git("commit", "-qm", "large old side")
	if err = os.WriteFile(filepath.Join(dir, "large.bin"), []byte("tiny\n"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := gitread.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	comp := gitread.Comparison{Scope: "unstaged"}
	f := gitread.File{Path: "large.bin", Status: "M"}
	p := newPage(r, "working", "working")
	apply, err := readFile(context.Background(), r, comp, 0, 0, "unstaged", f)
	if err != nil {
		t.Fatal(err)
	}
	setFileIdentity(p, f)
	(&App{}).installFileContent(p, apply)
	if !p.fileBody.Large() || p.fileBody.Size() != 5 || p.fileBody.DiffSize() != 40<<20 {
		t.Fatal("sizes mixed", p.fileBody.Size(), p.fileBody.DiffSize())
	}
	apply, err = readFileLimit(context.Background(), r, comp, 0, 0, "unstaged", f, gitread.MaxOutput)
	if err != nil {
		t.Fatal(err)
	}
	setFileIdentity(p, f)
	(&App{}).installFileContent(p, apply)
	if p.fileBody.Large() || !p.hasSource() || p.fileBody.Text() != "tiny\n" || p.hasDiff() {
		t.Fatal("large other side blocked small source")
	}
}

func TestPendingStartupSessionsSurviveEarlyExit(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	first := savedSession{Path: "/a", Pages: []savedPage{{Kind: "history", Commit: "first"}}}
	second := savedSession{Path: "/b", Pages: []savedPage{{Kind: "blame", SourceRev: "second", BlameRow: 4}}}
	a := &App{prefs: defaults(), startup: startupState{}.WithSessions([]savedSession{first, second}).WithPending("/a", "/b")}
	a.prefs.ActiveRepo = "/a"
	a.captureSessions()
	if !reflect.DeepEqual(a.prefs.OpenSessions, []savedSession{first, second}) || a.prefs.ActiveRepo != "/a" {
		t.Fatal("early exit dropped pending startup")
	}
	a.addUnavailable(first, errors.New("missing"), true)
	a.captureSessions()
	if len(a.prefs.OpenSessions) != 2 {
		t.Fatal("placeholder/pending duplicated or dropped")
	}
	closeRepositoryForTest(t, a)
	if len(a.prefs.OpenSessions) != 1 || a.prefs.OpenSessions[0].Path != "/b" {
		t.Fatal("explicit close revived missing repo or dropped pending repo")
	}
}
func TestRecoveredRepoMergesCommonWithoutLosingPages(t *testing.T) {
	a := &App{prefs: defaults()}
	saved := savedSession{Path: "/a"}
	a.addUnavailable(saved, errors.New("missing"), true)
	rb := &gitread.Repo{Path: "/b", Common: "/common"}
	bmain := newPage(rb, "history", "history")
	bblame := newPage(rb, "blame", "blame")
	bblame.installPageState(bblame.WithRevision("old-version"))
	b := &session{repo: rb, pages: workspacenav.Of(bmain, bblame), workPages: map[string]*page{"/b": bmain}}
	a.sessions.Append(b)
	ra := &gitread.Repo{Path: "/a", Common: "/common"}
	amain := newPage(ra, "history", "history")
	adetail := newPage(ra, "tag", "tag")
	restored := &session{repo: ra, pages: workspacenav.Of(amain, adetail), workPages: map[string]*page{"/a": amain}}
	a.installSession(restored, "/a", true)
	if a.sessions.Len() != 1 || a.current() != restored || restored.unavailable.Present() {
		t.Fatal("recovery left duplicate placeholder")
	}
	if restored.workPages["/b"] != bmain || restored.pages.Len() != 3 || restored.pages.At(2) != bblame {
		t.Fatal("merge dropped worktree or content page")
	}
	a.captureSessions()
	if len(a.prefs.OpenSessions) != 1 || len(a.prefs.OpenSessions[0].WorkPages) != 1 {
		t.Fatal("merged session duplicated on save")
	}
}
