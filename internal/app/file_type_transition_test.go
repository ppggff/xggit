package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/workingcommentread"
)

func TestFileTypeTransitionSelection(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	dir := t.TempDir()
	git := func(args ...string) { creationGit(t, dir, args...) }
	git("init")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.test")
	// Keep an ordinary default selection so that the test also exercises
	// navigation into and out of each type change.
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	link := func(name string) {
		t.Helper()
		if err := os.Symlink("00-normal", filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	write("00-normal", "before\n")
	write("file to link", "first\nlast")
	write("empty", "")
	write("trailing ", "old\n")
	write("binary", "\x00bin")
	link("link to file")
	link("link to empty")
	link("link to binary")
	git("add", ".")
	git("commit", "-m", "First")
	git("rm", "--", "file to link", "trailing ", "empty", "binary", "link to file", "link to empty", "link to binary")
	write("00-normal", "after\n")
	link("file to link")
	link("empty")
	link("trailing ")
	link("binary")
	write("link to file", "new\n")
	write("link to empty", "")
	write("link to binary", "bin\x00")
	git("add", ".")
	git("commit", "-m", "Second")
	git("config", "diff.mnemonicPrefix", "true")
	a, p, wait := openReadingFixture(t, dir)
	if len(p.files) != 8 {
		t.Fatal(p.files)
	}
	for _, f := range p.files[1:] {
		t.Run(f.Path, func(t *testing.T) {
			if f.Status != "T" || f.Stats == nil {
				t.Fatal(f)
			}
			readRun(t, a, wait, "file.select", cmdexec.Args{Path: f.Path})
			if p.currentPath != f.Path {
				t.Fatal(p.currentPath)
			}
			for _, side := range []int{0, 1} {
				content, err := readFilePolicy(t.Context(), p.repo, p.Comparison, 0, side, "", false, f, gitread.MaxBlob, true, a)
				if err != nil {
					t.Fatal(err)
				}
				if content.stats == nil || *content.stats != *f.Stats {
					t.Fatalf("stats %+v want %+v", content.stats, f.Stats)
				}
				doc := content.model.Document()
				patch, ok := doc.Patch()
				if f.Stats.Binary {
					if ok || content.model.HasPatch() {
						t.Fatal("partial binary diff presented as text")
					}
					continue
				}
				if !ok || patch.OldName != f.Path || patch.NewName != f.Path || patch.OldMode == patch.NewMode || len(patch.Hunks) != 1 || len(doc.Headers()) != 1 {
					t.Fatal(patch)
				}
				h := patch.Hunks[0]
				if h.OldLines != f.Stats.Deleted || h.NewLines != f.Stats.Added {
					t.Fatal(h)
				}
				if f.Path == "file to link" && (!slices.Equal(h.Lines, []string{"-first", "-last", `\ No newline at end of file`, "+00-normal", `\ No newline at end of file`}) || len(doc.EOFMarkers()) != 2) {
					t.Fatal(h, doc.EOFMarkers())
				}
			}
		})
	}
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: "00-normal"})
	if next, reason := p.fileList().adjacent(false); reason != "" || next != p.files[1].Path {
		t.Fatal(next, reason)
	}
}

func TestTypeChangeCacheRejectsChangedPatch(t *testing.T) {
	var p filePayload
	p.File = gitread.File{Path: "x", Status: "T"}
	p.Patch = []byte("diff --git a/x b/x\ndeleted file mode 120000\n--- a/x\n+++ /dev/null\n@@ -1 +0,0 @@\n-before\n" +
		"diff --git a/x b/x\nnew file mode 100644\n--- /dev/null\n+++ b/x\n@@ -0,0 +1 @@\n+after\n")
	p.HeaderPatch = slices.Clone(p.Patch)
	if !cacheableFilePayload(p) {
		t.Fatal("valid pair rejected")
	}
	p.HeaderPatch[len(p.HeaderPatch)-2] = 'X'
	if _, _, err := p.parsedPatches(); err == nil || cacheableFilePayload(p) {
		t.Fatal("changed content accepted")
	}
}

func TestWorkingTypeChangeAnchors(t *testing.T) {
	a, p, _ := readingFixture(t)
	dir := p.repo.Path
	name := "other.txt"
	if err := os.Remove(filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("README.md", filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"unstaged", "staged"} {
		if scope == "staged" {
			creationGit(t, dir, "add", "--", name)
		}
		comp := gitread.Comparison{Scope: scope}
		files, err := p.repo.Changes(t.Context(), comp)
		if err != nil || len(files) != 1 || files[0].Status != "T" {
			t.Fatal(files, err)
		}
		content, err := readFilePolicy(t.Context(), p.repo, comp, 0, 0, scope, false, files[0], gitread.MaxBlob, true, a)
		if err != nil || string(content.raw) != "README.md" || !content.model.HasPatch() {
			t.Fatalf("%s: %v %v", scope, content, err)
		}
		anchors := map[string]collaboration.Anchor{}
		for side, text := range map[string]string{"old": "new\n", "new": "README.md\n"} {
			anchors[side] = collaboration.Anchor{Kind: "line", Worktree: p.repo.Location(), Source: scope, Path: name, Side: side, Line: 1, EndLine: 1, Context: collaboration.Hash(text)}
		}
		got := workingcommentread.Read(t.Context(), p.repo, anchors)
		for side := range anchors {
			if got[side].Status != "current" || got[side].Line != 1 {
				t.Fatal(scope, side, got)
			}
		}
	}
}
