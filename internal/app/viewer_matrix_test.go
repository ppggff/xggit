package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type viewerSample struct {
	name, old, next string
	added, deleted  bool
	noDiff          bool
}

func TestViewerRealGitByteAndLineMatrix(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	a, p, wait := readingFixture(t)
	git := func(args ...string) []byte {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", p.repo.Path, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return out
	}
	samples := []viewerSample{
		{name: "crlf.txt", old: "one\r\nold\r\ntail\r\n", next: "one\r\nnew\r\ntail\r\n"},
		{name: "eol-only.txt", old: "same\r\n", next: "same\n"},
		{name: "mixed.txt", old: "one\r\nold\ntail\r\n", next: "one\r\nnew\ntail\r\n"},
		{name: "no-eof.txt", old: "one\nold", next: "one\nnew"},
		{name: "add-eof.txt", old: "same", next: "same\n"},
		{name: "remove-eof.txt", old: "same\n", next: "same"},
		{name: "blank-eof.txt", old: "one\n\n", next: "one\n"},
		{name: "added.txt", next: "new\nlast", added: true},
		{name: "deleted.txt", old: "old\r\nlast", deleted: true},
		{name: "empty-added.txt", added: true, noDiff: true},
		{name: "long.txt", old: strings.Repeat("x", 65536) + "old\n", next: strings.Repeat("x", 65536) + "new\n"},
		{name: "invalid.txt", old: "valid\n", next: "bad\xff\n", noDiff: true},
		{name: "invalid-old.txt", old: "bad\xff\n", next: "valid\n", noDiff: true},
		{name: "binary.bin", old: "old\x00\n", next: "new\x00\n", noDiff: true},
		{name: "forced.txt", old: "old\x00\n", next: "new\x00\n", noDiff: true},
		{name: "mode.sh", old: "echo same\n", next: "echo same\n", noDiff: true},
		{name: "sparse.txt", old: strings.Repeat("unchanged\r\n", 40) + "old\r\n" + strings.Repeat("unchanged\r\n", 80) + "last", next: strings.Repeat("unchanged\r\n", 40) + "new\r\n" + strings.Repeat("unchanged\r\n", 80) + "last"},
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(p.repo.Path, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitattributes", "* -text\nforced.txt diff\n")
	for _, s := range samples {
		if !s.added {
			write(s.name, s.old)
		}
	}
	renameText := strings.Repeat("keep rename identity\n", 40)
	write("before.txt", renameText)
	git("add", ".")
	git("commit", "-m", "Viewer base")
	for _, s := range samples {
		if s.deleted {
			if err := os.Remove(filepath.Join(p.repo.Path, s.name)); err != nil {
				t.Fatal(err)
			}
		} else {
			write(s.name, s.next)
		}
	}
	git("mv", "before.txt", "renamed.txt")
	git("add", ".")
	git("update-index", "--chmod=+x", "mode.sh")
	git("commit", "-m", "Viewer tip")
	r, err := gitread.Open(context.Background(), p.repo.Path)
	if err != nil {
		t.Fatal(err)
	}
	p.repo, a.current().repo = r, r
	query := "Viewer tip"
	readRun(t, a, wait, "history.search", cmdexec.Args{Query: &query, Kind: "message"})
	samples = append(samples, viewerSample{name: "renamed.txt", old: renameText, next: renameText, noDiff: true})
	before := viewerFingerprint(t, p.repo.Path)

	for _, sample := range samples {
		t.Run(sample.name, func(t *testing.T) {
			readRun(t, a, wait, "file.select", cmdexec.Args{Path: sample.name})
			f := p.file
			wantRaw := sample.next
			if sample.deleted {
				wantRaw = sample.old
			}
			if !bytes.Equal(p.fileBody.Raw(), []byte(wantRaw)) {
				t.Fatal("selected raw bytes differ from committed input")
			}
			// Independent Git show and patch application check actual bytes,
			// including CRLF and EOF, rather than the viewer's normalized text.
			if got := git("show", p.sourceRev+":"+p.sourcePath); !bytes.Equal(got, p.fileBody.Raw()) {
				t.Fatal("selected version/path differ from Git show")
			}
			patch, err := p.repo.PatchContext(context.Background(), p.Comparison, f, true)
			if err != nil {
				t.Fatal(err)
			}
			files, err := editor.ParsePatch(string(patch))
			if err != nil || len(files) != 1 {
				t.Fatal("patch", err, len(files))
			}
			fp := files[0]
			if !fp.Binary {
				if got, err := fp.Apply(sample.old); err != nil || got != sample.next {
					t.Fatal("Git patch byte roundtrip", err)
				}
			}
			if sample.noDiff {
				if p.hasDiff() || p.preview != 1 || p.info.Notice() == "" {
					t.Fatal("unsupported/metadata-only patch shown as a text diff", p.preview, p.info.Notice())
				}
				result := a.ExecuteUICommand(a.pageCommandRequest("file.view", `{"mode":"diff"}`))
				if result.Status != "rejected" || !bytes.Equal(p.fileBody.Raw(), []byte(wantRaw)) {
					t.Fatal("unavailable diff was accepted or replaced content", result.Status)
				}
				apply, err := readFile(context.Background(), p.repo, p.Comparison, 0, 0, "", f, a)
				if err != nil {
					t.Fatal(err)
				}
				q := newPage(p.repo, "history", "history")
				state := capturePage(p)
				applyPageInputs(q, state)
				setFileIdentity(q, f)
				a.installFileContent(q, apply)
				if q.hasDiff() || q.preview != 1 || q.info.Notice() != p.info.Notice() || !bytes.Equal(q.fileBody.Raw(), p.fileBody.Raw()) {
					t.Fatal("fallback lost after restore")
				}
				if sample.name == "renamed.txt" {
					apply, err := readFile(context.Background(), p.repo, p.Comparison, 1, 1, "", f, a)
					if err != nil {
						t.Fatal(err)
					}
					a.installFileContent(q, apply)
					if q.sourcePath != "before.txt" || q.sourceRev != p.Comparison.Old || string(q.fileBody.Raw()) != sample.old {
						t.Fatal("rename old side lost revision/path identity")
					}
				}
				return
			}
			if !p.hasDiff() || p.fileBody.Headers() == nil {
				t.Fatal("complete text diff missing")
			}
			again, err := readFile(context.Background(), p.repo, p.Comparison, 0, 0, "", f, a)
			if err != nil {
				t.Fatal(err)
			}
			if f.Stats == nil || again.Stats == nil || *again.Stats != *f.Stats {
				t.Fatal("viewer stats differ from Git numstat", f.Stats, again.Stats)
			}
			if added, deleted := p.fileBody.Model().Stats(); added != f.Stats.Added || deleted != f.Stats.Deleted {
				t.Fatal("display changes differ from Git numstat", added, deleted, f.Stats)
			}
			wantMarkers := 0
			for side, text := range []string{sample.old, sample.next} {
				target := "old"
				if side == 1 {
					target = "new"
				}
				// Patch buffers represent Git lines and deliberately omit the
				// final terminator; source/raw remain separate authoritative data.
				want := strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
				if bodyTextForTest(t, p, target) != want {
					t.Fatal("display lines differ", side)
				}
				if text != "" && !strings.HasSuffix(text, "\n") {
					wantMarkers++
				}
			}
			filePatch, _ := p.bodyDocumentValue().Patch()
			if got := p.bodyDocumentValue().EOFMarkers(); len(got) != wantMarkers || !reflect.DeepEqual(got, filebodyview.Markers(filePatch)) {
				t.Fatalf("wrong EOF metadata: got %v, want %d markers", got, wantMarkers)
			}
			markers := a.diffUIState(p).NoNewline
			if len(markers) != wantMarkers {
				t.Fatal("EOF metadata missing from ui.state", markers)
			}
			for _, m := range markers {
				text := sample.old
				if m.Side == "new" {
					text = sample.next
				}
				if m.Line != strings.Count(text, "\n")+1 || strings.HasSuffix(text, "\n") {
					t.Fatal("EOF marker side/line differs from source", m)
				}
			}
			for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
				t.Run(fmt.Sprint(layout), func(t *testing.T) {
					a.prefs.Layout = int(layout)
					readRun(t, a, wait, "diff.context", cmdexec.Args{Context: "0"})
					before := p.fileBody.Model().Hunks()
					readRun(t, a, wait, "diff.expand", cmdexec.Args{Direction: "all"})
					spans := bodyDiffViewForTest(t, a, p).Visible
					if len(spans) != 1 || spans[0].OldStart != 0 || spans[0].NewStart != 0 || spans[0].OldEnd != fp.Hunks[0].OldLines || spans[0].NewEnd != fp.Hunks[0].NewLines {
						t.Fatal("full range differs from Git line counts", spans)
					}
					tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.fileView(c, a.current(), p) }, 1000, 400)
					tt.Frame()
					if wantMarkers > 0 && sample.name != "sparse.txt" {
						if _, ok := tt.Find("\\ No newline at end of file"); !ok {
							t.Fatal("EOF metadata not rendered")
						}
					}
					if sample.name == "sparse.txt" {
						readRun(t, a, wait, "diff.context", cmdexec.Args{Context: "0"})
						regions := bodyDiffViewForTest(t, a, p).Regions
						readRun(t, a, wait, "diff.expand", cmdexec.Args{Region: strconv.Itoa(regions[0].Start), Direction: "up"})
						if got := bodyDiffViewForTest(t, a, p).Regions; got[0].HiddenLines != regions[0].HiddenLines-20 {
							t.Fatal("partial expansion did not retain source line coordinates", got)
						}
						tt.Frame()
					}
					if !reflect.DeepEqual(before, p.fileBody.Model().Hunks()) {
						t.Fatal("expansion changed Git boundaries")
					}
					saved, err := json.Marshal(capturePage(p))
					if err != nil {
						t.Fatal(err)
					}
					var state savedPage
					if err = json.Unmarshal(saved, &state); err != nil {
						t.Fatal(err)
					}
					q := newPage(p.repo, "history", "history")
					applyPageInputs(q, state)
					apply, err := readFile(context.Background(), p.repo, p.Comparison, 0, 0, "", f, a)
					if err != nil {
						t.Fatal(err)
					}
					setFileIdentity(q, f)
					a.installFileContent(q, apply)
					if !bytes.Equal(q.fileBody.Raw(), p.fileBody.Raw()) || q.sourceRev != p.sourceRev || !reflect.DeepEqual(bodyDiffViewForTest(t, a, q).Visible, bodyDiffViewForTest(t, a, p).Visible) || len(q.bodyDocumentValue().EOFMarkers()) != wantMarkers {
						t.Fatal("restore lost bytes, ranges, identity or EOF metadata")
					}
				})
			}
			readRun(t, a, wait, "file.view", cmdexec.Args{Mode: "source"})
			if bodyTextForTest(t, p, "source") != strings.ReplaceAll(wantRaw, "\r\n", "\n") {
				t.Fatal("source lost trailing newline or content")
			}
		})
	}
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("read-only viewing modified repository bytes or modes")
	}
	// Keep this deletion in a separate commit: Git legitimately pairs an
	// empty deletion and empty addition in one commit as a 100% rename.
	t.Run("empty-deletion", func(t *testing.T) {
		if err := os.Remove(filepath.Join(p.repo.Path, "empty-added.txt")); err != nil {
			t.Fatal(err)
		}
		git("add", ".")
		git("commit", "-m", "Viewer empty deletion")
		r, err := gitread.Open(context.Background(), p.repo.Path)
		if err != nil {
			t.Fatal(err)
		}
		p.repo, a.current().repo = r, r
		query := "Viewer empty deletion"
		before := viewerFingerprint(t, r.Path)
		readRun(t, a, wait, "history.search", cmdexec.Args{Query: &query, Kind: "message"})
		readRun(t, a, wait, "file.select", cmdexec.Args{Path: "empty-added.txt"})
		if p.file.Status != "D" || len(p.fileBody.Text()) != 0 || p.hasDiff() || !p.hasSource() || bodyTextForTest(t, p, "source") != "" || p.sourceRev != p.Comparison.Old || p.preview != 1 {
			t.Fatal("empty deletion lost old-side source or became a phantom diff")
		}
		if !reflect.DeepEqual(before, viewerFingerprint(t, r.Path)) {
			t.Fatal("viewing empty deletion modified repository")
		}
	})
}

// Include Git metadata, index, worktree bytes, modes and symlink targets.
func viewerFingerprint(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		var raw []byte
		if entry.Type()&os.ModeSymlink != 0 {
			var target string
			target, err = os.Readlink(path)
			raw = []byte(target)
		} else {
			raw, err = os.ReadFile(path)
		}
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		out[rel] = fmt.Sprintf("%s:%x", info.Mode(), sha256.Sum256(raw))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}
