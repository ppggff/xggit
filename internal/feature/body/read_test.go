package body

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/detailread"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
)

func TestFrozenRequestsReadRealFilesAndPatches(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Tester", "-c", "user.email=body@example.test"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	for _, text := range []string{"first", "second"} {
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(text+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		git("add", "a.txt")
		git("commit", "-qm", text)
	}
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	pair := gitread.Comparison{Old: git("rev-parse", "HEAD^"), New: repo.Head}
	reader := filecontent.Reader{Cache: &filecontent.Cache{}, BlockKey: func(text string) string { return text }}
	t.Cleanup(reader.Cache.Close)
	req := Read{Kind: "file", FileRequest: detailread.FileRequest{Comparison: pair, File: gitread.File{Path: "a.txt", Status: "M"}, Limit: gitread.MaxBlob, Strict: true}}
	got := req.Load(t.Context(), repo, reader)
	if got.Failure != nil || got.Content == nil || got.Body.SourceRevision != repo.Head || got.Body.SourcePath != "a.txt" || !req.Matches(repo, got.Content.Binding, got) {
		t.Fatal(got)
	}
	for _, f := range []func(*Result){
		func(r *Result) { r.Body.Revision = "other" },
		func(r *Result) { r.Body.SourcePath = "other" },
		func(r *Result) { r.Content.Revision = "other" },
		func(r *Result) { r.Content.Path = "other" },
		func(r *Result) { r.Content = nil },
	} {
		copy := got
		content := *got.Content
		copy.Content = &content
		f(&copy)
		if req.Matches(repo, got.Content.Binding, copy) {
			t.Fatal("accepted a mismatched file")
		}
	}
	req.Kind = "artifact"
	req.Commit = pair.New
	for _, kind := range []string{"mail-patch", "diff", "patch"} {
		req.ArtifactKind = kind
		patch := req.Load(t.Context(), repo, reader)
		if patch.Failure != nil || patch.Body.Bytes == 0 || !strings.Contains(string(patch.Artifact), "+second") || !req.Matches(repo, nil, patch) {
			t.Fatal(kind, patch.Failure)
		}
		patch.Model = got.Content.Model
		if req.Matches(repo, nil, patch) {
			t.Fatal("accepted a document with another path")
		}
		patch.Model = nil
		if req.Matches(repo, nil, patch) {
			t.Fatal("missing document")
		}
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	failure := req.Load(canceled, repo, reader)
	if failure.Failure == nil || failure.Body.Status != "failed" || failure.Body.Bytes != 0 {
		t.Fatal("canceled patch", failure.Body)
	}
	for _, tree := range []bool{true, false} {
		h := fileFixture()
		h.file.Repo, h.file.Comparison, h.file.Current, h.file.Tree = repo, pair, "previous", tree
		if tree {
			h.file.Mode = 1
		}
		v, err := prepareSelect(h, SelectRequest{Address: Address{Page: "tab"}, Path: "a.txt"})
		if err != nil {
			t.Fatal(err)
		}
		x := v.(*Selection)
		start, err := x.Start(h)
		if err != nil {
			t.Fatal(err)
		}
		input := SelectionInput{Reader: reader, File: req.File, Tree: tree}
		if tree {
			input.Folders = map[string][]gitread.File{}
			input.File = gitread.File{}
		}
		read := x.SelectionRead(input)
		start.Release()
		r, err := read(t.Context())
		if err != nil || r.Content == nil || r.Content.Path != "a.txt" || (r.Selection.Dirs != nil) != tree {
			t.Fatal(tree, err, r.Selection)
		}
		if _, err := read(canceled); !errors.Is(err, context.Canceled) {
			t.Error(tree, err)
		}
	}
}

func TestFileAndArtifactReadsUseSeparateInstallations(t *testing.T) {
	for _, kind := range []string{"file", "artifact"} {
		r := Read{Kind: kind}
		if r.LoadsFile() != (kind == "file") || r.LoadsFile() != (r.Operation() == "load-file") {
			t.Fatal(kind)
		}
	}
}
