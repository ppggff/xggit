package gitread

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFirstMergeFileRequiresUnambiguousGitOrderAndRenameSources(t *testing.T) {
	dir, git := fixture(t)
	text := strings.Repeat("original line of text\n", 60)
	write(t, dir, "x-source", text)
	write(t, dir, "z-source", "another removed file\n")
	git("add", ".")
	git("commit", "-qm", "base")
	base := git("rev-parse", "HEAD")
	git("mv", "x-source", "a\nrenamed")
	write(t, dir, "a\nrenamed", text+"an extra line\n")
	git("rm", "z-source")
	write(t, dir, "b-added", "new\n")
	git("add", ".")
	git("commit", "-qm", "similar rename")
	ctx := context.Background()
	repo, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	c := Comparison{Old: base, New: repo.Head}
	trial := func() ([]File, bool) {
		t.Helper()
		raw, err := repo.rawMergeTree(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		files, err := parseRawChanges(raw)
		if err != nil {
			t.Fatal(err)
		}
		prepare, ok := repo.prepareMerge(ctx, ctx, c, raw, files)
		if prepare != nil {
			if _, err := prepare.names.wait(ctx); err != nil {
				t.Fatal(err)
			}
		}
		return files, ok
	}
	raw, ok := trial()
	names, err := repo.ChangedPaths(ctx, c)
	if err != nil || raw[0].Status != "A" || names[0].Status[0] != 'R' || ok {
		t.Fatalf("ambiguous first addition was admitted: raw=%+v actual=%+v admitted=%t err=%v", raw, names, ok, err)
	}
	// A distinct addition sorts ahead of the rename. Git sees every deletion
	// when proving it and preserves the newline in the second destination.
	write(t, dir, "!first", "unrelated introduced content\n")
	git("add", ".")
	git("commit", "-qm", "earlier addition")
	c.New = git("rev-parse", "HEAD")
	raw, ok = trial()
	names, err = repo.ChangedPaths(ctx, c)
	if err != nil || !ok || !sameChange(raw[0], names[0]) {
		t.Fatal("provable first file disagrees with full Git", raw, names, ok, err)
	}
	order := filepath.Join(t.TempDir(), "order")
	if err := os.WriteFile(order, []byte("!first\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("config", "diff.orderFile", order)
	if _, ok := trial(); ok {
		t.Fatal("mutable order file admitted")
	}
	git("config", "--unset", "diff.orderFile")
	git("replace", c.New, base)
	if _, ok := repo.mergeSourceStamp(ctx, c, raw, nil); ok {
		t.Fatal("replacement objects admitted")
	}
}
