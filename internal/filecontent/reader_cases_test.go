package filecontent

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

func revision(t *testing.T, dir, name string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", name).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// before writes the first commit of a repository and returns its directory.
func before(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	for name, data := range files {
		write(t, dir, name, []byte(data))
	}
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "First")
	return dir
}

func open(t *testing.T, dir string) *gitread.Repo {
	t.Helper()
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestReadExplainsWhatHasNoTextToCompare(t *testing.T) {
	var icon bytes.Buffer
	if err := png.Encode(&icon, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	dir := before(t, map[string]string{"mode": "x\n", "empty": "", "space": "a b\n", "latin": "caf\xe9\n", "long": strings.Repeat("0123456789\n", 50), "icon.png": "x", "bad.svg": "<svg/>", "same": "x\n", "full": "x\n", "raw": "\x00"})
	if err := os.Chmod(filepath.Join(dir, "mode"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"space": "a  b\n", "latin": "café\n", "long": "short\n", "icon.png": icon.String(), "bad.svg": "<svg"} {
		write(t, dir, name, []byte(data))
	}
	gitIn(t, dir, "rm", "-q", "empty")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "Second")
	repo := open(t, dir)
	comparison := gitread.Comparison{Old: revision(t, dir, "HEAD^"), New: repo.Head}
	r := reader(t)
	for name, c := range map[string]struct {
		file        gitread.File
		mode        int
		ignoreSpace bool
		message     string
		patch       bool
	}{
		"another mode":          {file: gitread.File{Path: "mode", Status: "M"}, message: "文件模式 · 100644 → 100755"},
		"an empty file is gone": {file: gitread.File{Path: "empty", Status: "D"}, message: "删除空文件 · 0 字节"},
		"spaces are left out":   {file: gitread.File{Path: "space", Status: "M"}, ignoreSpace: true, message: "没有可显示的文本差异"},
		"spaces":                {file: gitread.File{Path: "space", Status: "M"}, patch: true},
		"another encoding":      {file: gitread.File{Path: "latin", Status: "M"}, message: "Diff 包含非 UTF-8 或 NUL 字节，已显示所选版本"},
		"a drawing":             {file: gitread.File{Path: "bad.svg", Status: "M"}, message: "SVG 无法预览，已显示源码", patch: true},
		"an image":              {file: gitread.File{Path: "icon.png", Status: "M"}},
		"a name":                {file: gitread.File{Path: "same", OldPath: "full", Status: "R"}, message: "文件重命名"},
		"the same name":         {file: gitread.File{Path: "same", OldPath: "same", Status: "R"}},
		"nothing":               {file: gitread.File{Path: "same", Status: "M"}},
		"a binary source":       {file: gitread.File{Path: "raw", Status: "M"}, mode: 1, message: "二进制或不支持的文件类型"},
		"the source":            {file: gitread.File{Path: "mode", Status: "M"}, mode: 1},
	} {
		q := detailread.FileRequest{Comparison: comparison, Mode: c.mode, File: c.file, Limit: gitread.MaxBlob}
		q.Comparison.IgnoreSpace = c.ignoreSpace
		v, err := r.Read(t.Context(), repo, q)
		if err != nil {
			t.Error(name, err)
			continue
		}
		if v.Message != c.message || v.Model == nil || v.Model.HasPatch() != c.patch || v.Mode != c.mode || (v.ImageData != "") != (name == "an image") || (v.Headers != nil) != c.patch {
			t.Errorf("%s: %q patch %v image %v", name, v.Message, v.Model != nil && v.Model.HasPatch(), v.ImageData != "")
		}
	}
	v, err := r.Read(t.Context(), repo, detailread.FileRequest{Comparison: comparison, File: gitread.File{Path: "long", Status: "M"}, Limit: 100})
	if err != nil || !v.NoticeOnly || !v.Large || v.FileSize != 6 || v.DiffSize != 550 {
		t.Errorf("the older side is too large: %+v %v", v, err)
	}
}

func TestReadCountsTheLinesOfUntrackedFiles(t *testing.T) {
	dir := before(t, map[string]string{"kept": "x\n"})
	write(t, dir, "new", []byte("one\ntwo"))
	write(t, dir, "blank", nil)
	repo, r := open(t, dir), reader(t)
	for name, c := range map[string]struct {
		added   int
		message string
	}{"new": {2, ""}, "blank": {0, "新增空文件 · 0 字节"}} {
		for _, file := range []gitread.File{{Path: name, Status: "?"}, {Path: name, Status: "A"}} {
			v, err := r.Read(t.Context(), repo, detailread.FileRequest{Comparison: gitread.Comparison{Scope: "untracked"}, Scope: "untracked", File: file, Limit: gitread.MaxBlob})
			if err != nil || v.Stats == nil || v.Stats.Added != c.added || v.Message != c.message {
				t.Errorf("%v: %+v %v", file, v, err)
			}
		}
	}
	v, err := r.Read(t.Context(), repo, detailread.FileRequest{Comparison: gitread.Comparison{Scope: "untracked"}, Mode: 1, Scope: "untracked", File: gitread.File{Path: "new", Status: "?"}, Limit: gitread.MaxBlob})
	if err != nil || v.Stats != nil {
		t.Error("the source alone counts as a change", v, err)
	}
}

func TestReadTellsThatAnObjectIsMissing(t *testing.T) {
	dir := before(t, map[string]string{"lost": "only here\n"})
	repo, r := open(t, dir), reader(t)
	id := revision(t, dir, "HEAD:lost")
	if err := os.Remove(filepath.Join(dir, ".git", "objects", id[:2], id[2:])); err != nil {
		t.Fatal(err)
	}
	q := detailread.FileRequest{Comparison: gitread.Comparison{New: repo.Head}, Mode: 1, File: gitread.File{Path: "lost", Status: "M"}, Limit: gitread.MaxBlob}
	v, err := r.Read(t.Context(), repo, q)
	if err != nil || v.Model.HasSource() || v.Message != "本地对象不可用；补全本地对象后刷新重试，不会自动联网" {
		t.Fatalf("%+v %v", v, err)
	}
}

func TestReadShowsWhichCommitAModuleIsAt(t *testing.T) {
	dir := before(t, map[string]string{"kept": "x\n"})
	first := revision(t, dir, "HEAD")
	gitIn(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+first+",module")
	gitIn(t, dir, "commit", "-qm", "Second")
	repo := open(t, dir)
	v, err := reader(t).Read(t.Context(), repo, detailread.FileRequest{Comparison: gitread.Comparison{Old: first, New: repo.Head}, File: gitread.File{Path: "module", Status: "A", Mode: "160000"}, Limit: gitread.MaxBlob})
	if err != nil || !v.NoticeOnly || v.Module == nil || v.Model != nil {
		t.Fatalf("%+v %v", v, err)
	}
}

func TestSelectMergeOpensTheFirstFileOfTheMerge(t *testing.T) {
	dir := before(t, map[string]string{"a": "1\n", "b": "1\n"})
	gitIn(t, dir, "checkout", "-qb", "side")
	write(t, dir, "a", []byte("side\n"))
	write(t, dir, "b", []byte("side\n"))
	gitIn(t, dir, "commit", "-qam", "Side")
	gitIn(t, dir, "checkout", "-q", "-")
	write(t, dir, "a", []byte("main\n"))
	write(t, dir, "b", []byte("main\n"))
	gitIn(t, dir, "commit", "-qam", "Main")
	_ = exec.Command("git", "-C", dir, "merge", "side").Run()
	write(t, dir, "a", []byte("both\n"))
	write(t, dir, "b", []byte("both\n"))
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "Merge")
	repo, r := open(t, dir), reader(t)
	comparison := gitread.Comparison{Old: revision(t, dir, "HEAD^1"), New: repo.Head}
	var changes gitread.MergeChanges
	file := detailread.FileRequest{Comparison: comparison, Limit: gitread.MaxBlob}
	plain := detailread.Selection{File: gitread.File{Path: "b", Status: "M"}}
	got, pending := r.SelectMerge(t.Context(), repo, &changes, plain, file, nil)
	if got.Failure != nil || got.Content == nil || got.Content.Path != "b" || pending != nil {
		t.Fatalf("nothing is known about the merge yet: %+v", got)
	}
	got, _ = r.SelectMerge(t.Context(), repo, &changes, plain, file, context.WithoutCancel(t.Context()))
	if got.Failure != nil || got.Content == nil || got.Content.Path != "a" || len(got.Selection.Files) == 0 {
		t.Fatalf("%+v", got)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if got, pending = r.SelectMerge(canceled, repo, &gitread.MergeChanges{}, plain, file, t.Context()); got.Failure == nil || got.Content != nil || pending != nil {
		t.Fatalf("%+v", got)
	}
}

// Git cannot count the lines of the first file, but the others can be opened.
func TestAMergeKeepsItsOtherFilesWhenTheFirstCannotBeRead(t *testing.T) {
	dir := before(t, map[string]string{"moved": "one\ntwo\nthree\nfour\n"})
	for i := range 1024 {
		write(t, dir, fmt.Sprintf("f%04d", i), []byte("1\n"))
	}
	write(t, dir, "a", []byte("1\n"))
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "Files")
	for i := range 1024 {
		write(t, dir, fmt.Sprintf("f%04d", i), []byte("2\n"))
	}
	write(t, dir, "a", []byte("unreadable\n"))
	gitIn(t, dir, "mv", "moved", "renamed")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "All")
	blob := revision(t, dir, "HEAD:a")
	repo, r := open(t, dir), reader(t)
	if err := os.Remove(filepath.Join(dir, ".git/objects", blob[:2], blob[2:])); err != nil {
		t.Fatal(err)
	}
	var changes gitread.MergeChanges
	comparison := gitread.Comparison{Old: revision(t, dir, "HEAD^1"), New: repo.Head}
	got, _ := r.SelectMerge(t.Context(), repo, &changes, detailread.Selection{}, detailread.FileRequest{Comparison: comparison, Limit: gitread.MaxBlob, Strict: true}, t.Context())
	if got.Failure != nil || got.ContentError == nil || got.Selection.File.Path != "a" || len(got.Selection.Files) != 1026 {
		t.Fatalf("%d files of %q: %v %v", len(got.Selection.Files), got.Selection.File.Path, got.Failure, got.ContentError)
	}
}

// A type change deletes one file and adds another, so there is no context that
// could differ. Any other difference means the file changed between the reads.
func TestATypeChangeMustReadTheSameTwice(t *testing.T) {
	whole := "diff --git a/f b/f\ndeleted file mode 100644\nindex 1111111..0000000\n--- a/f\n+++ /dev/null\n@@ -1 +0,0 @@\n-old\n" +
		"diff --git a/f b/f\nnew file mode 120000\nindex 0000000..2222222\n--- /dev/null\n+++ b/f\n@@ -0,0 +1 @@\n+new\n"
	for second, want := range map[string]bool{whole: true, whole + "\\ No newline at end of file\n": false} {
		p := payload{Payload: detailread.Payload{File: gitread.File{Path: "f", Status: "T"}, Patch: []byte(whole), HeaderPatch: []byte(second)}}
		if _, _, err := p.parsedPatches(); (err == nil) != want {
			t.Error(want, err)
		}
	}
}

func TestOnlyFixedTextIsKept(t *testing.T) {
	fixed, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
	repo := &gitread.Repo{Path: "/r", Head: fixed}
	for name, c := range map[string]struct {
		comparison gitread.Comparison
		mode       int
		file       gitread.File
		want       bool
	}{
		"two commits":           {comparison: gitread.Comparison{Old: other, New: fixed}, want: true},
		"no older side":         {comparison: gitread.Comparison{New: fixed}},
		"a source":              {comparison: gitread.Comparison{New: fixed}, mode: 1, want: true},
		"a scope":               {comparison: gitread.Comparison{Old: other, New: fixed, Scope: "staged"}},
		"a module":              {comparison: gitread.Comparison{Old: other, New: fixed}, file: gitread.File{Mode: "160000"}},
		"a module by its state": {comparison: gitread.Comparison{Old: other, New: fixed}, file: gitread.File{Status: "submodule"}},
	} {
		if _, ok := keyFor(t.Context(), repo, c.comparison, c.mode, 0, "", c.file, 1, false); ok != c.want {
			t.Error(name, ok)
		}
	}
	for name, p := range map[string]payload{
		"a failure": {Payload: detailread.Payload{BlobError: os.ErrNotExist}}, "a module": {Payload: detailread.Payload{Module: &gitread.SubmoduleInfo{}}},
		"too large": {Payload: detailread.Payload{Large: true}}, "a missing side": {Payload: detailread.Payload{MissingConflict: true}},
		"a cut difference": {Payload: detailread.Payload{PatchLimited: true}}, "a moving target": {uncacheable: true},
	} {
		if cacheable(p) {
			t.Error("kept", name)
		}
	}
	if !cacheable(payload{Payload: detailread.Payload{Raw: []byte("x")}}) {
		t.Error("text is not kept")
	}
}

func TestCacheCountsWhatItKeeps(t *testing.T) {
	p := payload{Payload: detailread.Payload{Raw: make([]byte, 100)}}
	size := payloadBytes(p)
	c := Cache{maxBytes: 2 * size, maxItems: 9}
	t.Cleanup(c.Close)
	load := func(_ context.Context, kept *payload) (payload, error, bool) {
		if kept != nil {
			return *kept, nil, true
		}
		return p, nil, false
	}
	for _, name := range []string{"A", "B", "C"} {
		if _, err := c.read(t.Context(), payloadKey{Path: name}, load); err != nil {
			t.Fatal(err)
		}
	}
	if u := c.Usage(); u.Entries != 2 || u.Bytes != 2*size || u.Evictions != 1 {
		t.Fatalf("two of this size fit exactly: %+v", u)
	}
	p.Raw[0] = 'x'
	if got, _ := c.read(t.Context(), payloadKey{Path: "C"}, load); got.Raw[0] == 'x' {
		t.Error("the cache keeps bytes that the reader changed")
	}
	c.Clear()
	if u := c.Usage(); u.Entries != 0 || u.Bytes != 0 || u.Invalidations != 1 {
		t.Fatalf("%+v", u)
	}
	for _, name := range []string{"A", "B"} {
		if _, err := c.read(t.Context(), payloadKey{Path: name}, load); err != nil {
			t.Fatal(err)
		}
	}
	if u := c.Usage(); u.Entries != 2 || u.Evictions != 1 {
		t.Fatalf("a cleared cache still counts the former entries: %+v", u)
	}
}
