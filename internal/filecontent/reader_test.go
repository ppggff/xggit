package filecontent

import (
	"slices"
	"strings"
	"testing"

	"xggit/internal/detailread"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
	"xggit/internal/previewexec"
)

func reader(t *testing.T) Reader {
	c := &Cache{}
	t.Cleanup(c.Close)
	return Reader{Cache: c, BlockKey: func(text string) string { return "key:" + text }}
}

func changed(t *testing.T, r *gitread.Repo, comparison gitread.Comparison) []gitread.File {
	t.Helper()
	files, err := r.Changes(r.Context(t.Context()), comparison)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestReadDescribesEveryKindOfChange(t *testing.T) {
	repo, comparison := repository(t)
	files := changed(t, repo, comparison)
	r := reader(t)
	for path, want := range map[string]struct {
		message        string
		patch, source  bool
		added, deleted int
	}{
		"README.md":   {"", true, true, 5, 1},
		"other.txt":   {"", true, true, 1, 1},
		"empty.txt":   {"新增空文件 · 0 字节", false, true, 0, 0},
		"gone.txt":    {"", true, true, 0, 1},
		"renamed.txt": {"文件重命名 · 内容未变", false, true, 0, 0},
		"data.bin":    {"二进制文件 · 无文本差异预览", false, false, 0, 0},
	} {
		i := slices.IndexFunc(files, func(f gitread.File) bool { return f.Path == path })
		if i < 0 {
			t.Fatal("no change of", path, files)
		}
		v, err := r.Read(t.Context(), repo, detailread.FileRequest{Comparison: comparison, File: files[i], Limit: gitread.MaxBlob, Strict: true})
		if err != nil {
			t.Fatal(path, err)
		}
		if v.Message != want.message || v.Model.HasPatch() != want.patch || v.Model.HasSource() != want.source || v.NoticeOnly || v.Repo != repo {
			t.Errorf("%s: %q patch %v source %v", path, v.Message, v.Model.HasPatch(), v.Model.HasSource())
		}
		if v.Stats != nil && (v.Stats.Added != want.added || v.Stats.Deleted != want.deleted) || v.Stats == nil && want.patch {
			t.Error(path, v.Stats)
		}
		if (v.Headers != nil) != want.patch || (v.Outline != nil) != (path == "README.md") {
			t.Error(path, "headers", v.Headers, "outline", v.Outline)
		}
	}
}

func TestReadGivesANoticeInsteadOfContent(t *testing.T) {
	repo, comparison := repository(t)
	r := reader(t)
	read := func(q detailread.FileRequest) *Content {
		t.Helper()
		v, err := r.Read(t.Context(), repo, q)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	large := read(detailread.FileRequest{Comparison: comparison, Mode: 1, File: gitread.File{Path: "README.md", Status: "M"}, Limit: 4})
	if !large.NoticeOnly || !large.Large || large.FileSize == 0 || large.Model != nil {
		t.Fatalf("%+v", large)
	}
	missing := read(detailread.FileRequest{Scope: "conflicts", Side: 2, File: gitread.File{Path: "README.md", Status: "U"}, Limit: gitread.MaxBlob})
	if !missing.NoticeOnly || missing.Message == "" || missing.Revision != "STAGE2" {
		t.Fatalf("%+v", missing)
	}
}

func TestSelectReadsTheChosenFile(t *testing.T) {
	repo, comparison := repository(t)
	r := reader(t)
	file := detailread.FileRequest{Comparison: comparison, Limit: gitread.MaxBlob}
	got := r.Select(t.Context(), repo, detailread.Selection{File: gitread.File{Path: "other.txt", Status: "M"}}, file)
	if got.Failure != nil || got.ContentError != nil || got.Selection.File.Path != "other.txt" || got.Content == nil || string(got.Content.Raw) != "new\n" {
		t.Fatalf("%+v", got)
	}
	empty := r.Select(t.Context(), repo, detailread.Selection{}, file)
	if empty.Failure == nil || empty.Content != nil || empty.ContentError != nil {
		t.Fatalf("no choice read a file: %+v", empty)
	}
	wrong := gitread.Comparison{Old: comparison.Old, New: strings.Repeat("0", 40)}
	failed := r.Select(t.Context(), repo, detailread.Selection{File: gitread.File{Path: "other.txt", Status: "M"}}, detailread.FileRequest{Comparison: wrong, Limit: gitread.MaxBlob, Strict: true})
	if failed.ContentError == nil || failed.Content != nil {
		t.Fatalf("%+v", failed)
	}
}

func TestReadSharesOneCacheUntilItCloses(t *testing.T) {
	repo, comparison := repository(t)
	r := reader(t)
	q := detailread.FileRequest{Comparison: comparison, File: gitread.File{Path: "README.md", Status: "M"}, Limit: gitread.MaxBlob}
	first, err := r.Read(t.Context(), repo, q)
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.Read(t.Context(), repo, q)
	if err != nil || r.Cache.Usage().Hits != 1 {
		t.Fatal(err, r.Cache.Usage())
	}
	if first.Model == second.Model || &first.Raw[0] == &second.Raw[0] {
		t.Fatal("two readings share what one of them may change")
	}
	r.Cache.Close()
	if _, err := r.Read(t.Context(), repo, q); err == nil {
		t.Fatal("a closed cache still reads")
	}
}

func TestOutlineListsHeadingsBlocksAndDiagrams(t *testing.T) {
	key := func(text string) string { return "key:" + text }
	v := NewOutline("# **One**\n\n> # quoted\n\n```mermaid\ngraph TD\n```\n\n```go\nx\n```\n\nTwo\n---\n\n```mermaid\nopen", key)
	if len(v.Headings) != 2 || v.Headings[0].Title != "One" || v.Headings[1].Title != "Two" || v.Headings[1].Level != 2 || v.Headings[1].Start <= v.Headings[0].Start {
		t.Fatal(v.Headings)
	}
	if len(v.Blocks) != 3 || v.Blocks[1].Language != "go" || !v.Blocks[2].Open || !strings.HasPrefix(v.Blocks[1].Key, "key:x") || v.Blocks[1].Bytes == 0 {
		t.Fatal(v.Blocks)
	}
	if !slices.Equal(v.Diagrams, v.Blocks[:1]) {
		t.Fatal("only a closed diagram can be drawn", v.Diagrams)
	}
}

func TestTextImageSniffingDoesNotCreateFalseDiagnosticFailure(t *testing.T) {
	before := diagnostic.Default.Snapshot()
	_, _ = Reader{}.previewImage(t.Context(), "notes.md", []byte("ordinary text"))
	after := diagnostic.Default.Snapshot()
	if len(after) != len(before) {
		t.Fatal("unsupported ordinary text was logged as a rendering error")
	}
	if !previewexec.ImageExtension("diagram.SVG") || !previewexec.ImageExtension("photo.png") || previewexec.ImageExtension("file.go") {
		t.Fatal("preview trace classification changed")
	}
}
