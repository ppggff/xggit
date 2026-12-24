package app

import "xggit/internal/stdreader"

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func compactDiffFixture(t *testing.T) editor.FilePatch {
	full := fullDiffFixture(t)
	return editor.FilePatch{OldName: full.OldName, NewName: full.NewName, Hunks: []editor.PatchHunk{
		{OldStart: 78, OldLines: 7, NewStart: 78, NewLines: 7, Section: "func first()", Lines: full.Hunks[0].Lines[77:85]},
		{OldStart: 158, OldLines: 7, NewStart: 158, NewLines: 7, Section: "func second()", Lines: full.Hunks[0].Lines[158:166]},
	}}
}

func TestDiffHeadersCoexistWithFolding(t *testing.T) {
	original := []string{"@@ -78,7 +78,7 @@ func first()", "@@ -158,7 +158,7 @@ func second()"}
	full := []string{"@@ -1,240 +1,240 @@"}
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		for _, tc := range []struct {
			context string
			headers []string
		}{
			{"0", []string{"@@ -81 +81 @@", "@@ -161 +161 @@"}},
			{"3", original},
			{"20", []string{"@@ -61,41 +61,41 @@", "@@ -141,41 +141,41 @@"}},
			{"full", full},
		} {
			t.Run(fmt.Sprint(layout, "/", tc.context), func(t *testing.T) {
				a, p := dynamicFixture(t, layout)
				command := func(name string, args cmdexec.Args) {
					t.Helper()
					if r := a.invokeDiffReading(p, name, "test", args); r.Status != "completed" {
						t.Fatal(r)
					}
				}
				command("diff.context", cmdexec.Args{Context: tc.context})
				tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 1000, 6000)
				check := func(want []string) {
					t.Helper()
					tt.Frame()
					state := a.diffUIState(p)
					if !slices.Equal(state.HunkHeaders, original) || len(state.VisibleHunks) != len(want) {
						t.Fatal("unexpected Git or visible hunks", state.HunkHeaders, state.VisibleHunks)
					}
					for i, h := range want {
						if _, ok := tt.Find(h); !ok || state.VisibleHunks[i].Header != h {
							t.Fatalf("want visible header %q, got %q (rendered=%v)", h, state.VisibleHunks[i].Header, ok)
						}
					}
				}
				check(tc.headers)
				if tc.context != "full" {
					command("diff.expand", cmdexec.Args{Direction: "all"})
				}
				check(full)
				saved := p.fileBodyReadingValue().Diff
				installFileBodyFixture(p, fullDiffFixture(t), compactDiffFixture(t))
				restoreBodyDiffFixture(p, saved)
				check(full)
				command("diff.context", cmdexec.Args{Context: "3"})
				command("diff.expand", cmdexec.Args{Direction: "collapse"})
				check(original)
				setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("replacement"), New: editor.NewBuffer("new")}})
				if strings.Contains(strings.Join(bodyDiffViewForTest(t, a, p).Headers, "\n"), "func ") {
					t.Fatal("stale headers on replaced document")
				}
			})
		}
	}
}

func TestSamePatchChangesRejectsWorktreeDrift(t *testing.T) {
	a, b := fullDiffFixture(t), compactDiffFixture(t)
	if !samePatchChanges(a, b) {
		t.Fatal("same changes rejected")
	}
	b.Hunks[1].OldStart++
	if samePatchChanges(a, b) {
		t.Fatal("shifted patch accepted")
	}
	b = compactDiffFixture(t)
	b.Hunks[0].Lines = append([]string(nil), b.Hunks[0].Lines...)
	b.Hunks[0].Lines[4] = "+different"
	if samePatchChanges(a, b) {
		t.Fatal("different content accepted")
	}
	// Pure insertion/deletion headers use the preceding line on the empty side.
	for _, p := range []string{"@@ -0,0 +1,2 @@\n+one\n+two\n", "@@ -1,2 +0,0 @@\n-one\n-two\n"} {
		files, err := editor.ParsePatch("--- a/a.txt\n+++ b/a.txt\n" + p)
		if err != nil || !samePatchChanges(files[0], files[0]) {
			t.Fatal(err)
		}
	}
}

func TestReadFilePreservesGitFunctionHeaders(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("git %v: %s %v", args, b, e)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q")
	var body strings.Builder
	for i := 0; i < 2; i++ {
		fmt.Fprintf(&body, "int function_%d(void)\n{\n", i)
		for j := 0; j < 30; j++ {
			fmt.Fprintf(&body, "    call_%d_%d();\n", i, j)
		}
		body.WriteString("}\n\n")
	}
	old := body.String()
	path := filepath.Join(dir, "fixture.c")
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "baseline")
	base := git("rev-parse", "HEAD")
	next := strings.ReplaceAll(old, "call_0_15()", "changed_first()")
	next = strings.ReplaceAll(next, "call_1_15()", "changed_second()")
	if err := os.WriteFile(path, []byte(next), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "changes")
	r, err := gitread.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	comp := gitread.Comparison{Old: base, New: r.Head}
	f := gitread.File{Path: "fixture.c", OldPath: "fixture.c", Status: "M"}
	compact, err := r.Patch(context.Background(), comp, f)
	if err != nil {
		t.Fatal(err)
	}
	patches, err := editor.ParsePatch(string(compact))
	if err != nil {
		t.Fatal(err)
	}
	wantState := &stdreader.DiffState{DiffState: editor.DiffState{}}
	wantState.SetPatch(patches[0])
	want := wantState.HunkHeaders()
	if len(want) != 2 || !strings.Contains(want[0], "function_0") || !strings.Contains(want[1], "function_1") {
		t.Fatal(want)
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	logPath := filepath.Join(t.TempDir(), "git-calls")
	wrapper := filepath.Join(t.TempDir(), "observed-git")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> " + quote(logPath) + "\nexec " + quote(realGit) + " \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ctx := gitread.WithExecutor(context.Background(), gitread.Executor{Executable: wrapper})
	apply, err := readFile(ctx, r, comp, 0, 0, "", false, f)
	if err != nil {
		t.Fatal(err)
	}
	p := newPage(r, "history", "history")
	a, s, _ := operationFixture(t)
	apply.install(a, p)
	if !p.hasDiff() || !slices.Equal(bodyDiffViewForTest(t, a, p).Headers, want) {
		t.Fatal("original Git headers lost")
	}
	if len(bodyDiffViewForTest(t, a, p).Regions) == 0 {
		t.Fatal("folding lost")
	}
	calls, err := os.ReadFile(logPath)
	if err != nil || strings.Contains(string(calls), "check-attr") || strings.Contains(string(calls), "--get-regexp") || strings.Contains(string(calls), "--no-index") {
		t.Fatal("read still requested a Section probe/driver", string(calls), err)
	}
	s.repo = r
	s.pages = workspacenav.Of(p)
	p.file, p.currentPath = f, f.Path
	queue := make(chan func(), 4)
	a.uiPost = func(fn func()) { queue <- fn }
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		a.prefs.Layout = int(layout)
		a.configurePageDiff(p)
		tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 1000, 500)
		for _, direction := range []string{"all", "collapse"} {
			if result := a.ExecuteUICommand(a.pageCommandRequest("diff.expand", `{"direction":"`+direction+`"}`)); result.Status != "completed" {
				t.Fatal(result)
			}
			tt.Frame()
		}
		if result := a.ExecuteUICommand(a.pageCommandRequest("diff.context", `{"context":"0"}`)); result.Status != "completed" {
			t.Fatal(result)
		}
		tt.Frame()
		for _, h := range a.diffUIState(p).VisibleHunks {
			if h.Header != h.Range.Header("") || !h.SectionReady {
				t.Fatal("custom range retained a function or is pending", h)
			}
		}
	}
	if after, err := os.ReadFile(logPath); err != nil || string(after) != string(calls) || len(queue) != 0 {
		t.Fatal("expansion/render scheduled backend work", err)
	}
	// Check the worktree path too, with the committed file as its old side.
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(next, "changed_first()", "working_first()")), 0600); err != nil {
		t.Fatal(err)
	}
	apply, err = readFile(context.Background(), r, gitread.Comparison{Scope: "unstaged"}, 0, 0, "unstaged", false, f)
	if err != nil {
		t.Fatal(err)
	}
	apply.install(&App{}, p)
	if !strings.Contains(strings.Join(bodyDiffViewForTest(t, a, p).Headers, "\n"), "function_0") {
		t.Fatal(bodyDiffViewForTest(t, a, p).Headers)
	}
}
