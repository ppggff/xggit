package gitread

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func applyPatch(t *testing.T, dir string, data []byte, mail bool) {
	t.Helper()
	args := []string{"-C", dir, "-c", "commit.gpgsign=false", "apply", "--binary", "-"}
	if mail {
		args = []string{"-C", dir, "-c", "commit.gpgsign=false", "am", "--no-gpg-sign", "--keep-cr"}
	}
	c := exec.Command("git", args...)
	c.Stdin = strings.NewReader(string(data))
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("apply: %v %s", e, b)
	}
}
func TestComparisonAndMailExportsApplyIncludingBinaryAndRename(t *testing.T) {
	ctx := context.Background()
	dir, g := fixture(t)
	write(t, dir, "old name.txt", "before\n")
	write(t, dir, "binary.dat", "\x00old\xff")
	g("add", ".")
	g("commit", "-m", "base")
	old := g("rev-parse", "HEAD")
	g("mv", "old name.txt", "new name.txt")
	write(t, dir, "binary.dat", "\x00new\xfe\x00")
	write(t, dir, "extra.txt", "plus\n")
	g("add", ".")
	g("commit", "-m", "Change binary and rename\n\nFull body")
	id := g("rev-parse", "HEAD")
	r, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	comp := Comparison{Old: old, New: id, IgnoreSpace: true}
	raw, err := r.ComparisonExport(ctx, comp, false)
	if err != nil || !strings.Contains(string(raw), "rename to new name.txt") {
		t.Fatal(string(raw), err)
	}
	patch, err := r.ComparisonExport(ctx, comp, true)
	if err != nil || !strings.Contains(string(patch), "GIT binary patch") {
		t.Fatal(string(patch), err)
	}
	mail, err := r.MailPatch(ctx, id)
	if err != nil || !strings.Contains(string(mail), "Subject: [PATCH]") || !strings.Contains(string(mail), "Full body") {
		t.Fatal(string(mail), err)
	}
	for _, mailMode := range []bool{false, true} {
		target, tg := fixture(t)
		write(t, target, "old name.txt", "before\n")
		write(t, target, "binary.dat", "\x00old\xff")
		tg("add", ".")
		tg("commit", "-m", "base")
		data := patch
		if mailMode {
			data = mail
		}
		applyPatch(t, target, data, mailMode)
		b, e := os.ReadFile(filepath.Join(target, "binary.dat"))
		if e != nil || string(b) != "\x00new\xfe\x00" {
			t.Fatal(b, e)
		}
		if _, e = os.Stat(filepath.Join(target, "old name.txt")); !os.IsNotExist(e) {
			t.Fatal("old name survived")
		}
		if b, e = os.ReadFile(filepath.Join(target, "new name.txt")); e != nil || string(b) != "before\n" {
			t.Fatal(b, e)
		}
	}
	reverse, err := r.ComparisonExport(ctx, Comparison{Old: id, New: old}, true)
	if err != nil || !strings.Contains(string(reverse), "rename to old name.txt") {
		t.Fatal(string(reverse), err)
	}
	if _, err = r.ComparisonExport(ctx, Comparison{Old: "HEAD", New: id}, true); err == nil {
		t.Fatal("unresolved ref accepted")
	}
	if _, err = r.ComparisonExport(ctx, Comparison{Scope: "all"}, true); err == nil {
		t.Fatal("mutable worktree export accepted")
	}
}
func TestRootAndMergePatchExports(t *testing.T) {
	dir, g := fixture(t)
	write(t, dir, "root.txt", "root\n")
	g("add", ".")
	g("commit", "-m", "root")
	root := g("rev-parse", "HEAD")
	r, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	mail, err := r.MailPatch(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	dest, _ := fixture(t)
	applyPatch(t, dest, mail, true)
	g("checkout", "-b", "side")
	write(t, dir, "side.txt", "side\n")
	g("add", ".")
	g("commit", "-m", "side")
	side := g("rev-parse", "HEAD")
	g("checkout", "main")
	write(t, dir, "main.txt", "main\n")
	g("add", ".")
	g("commit", "-m", "main")
	g("merge", "--no-ff", "side", "-m", "merge")
	merge := g("rev-parse", "HEAD")
	if _, err = r.MailPatch(context.Background(), merge); err == nil {
		t.Fatal("merge mail patch accepted")
	}
	patch, err := r.ComparisonExport(context.Background(), Comparison{Old: side, New: merge}, true)
	if err != nil || !strings.Contains(string(patch), "main.txt") || strings.Contains(string(patch), "diff --git a/side.txt") {
		t.Fatal(string(patch), err)
	}
}
func TestExactHistorySelectionNeverExpandsToAncestors(t *testing.T) {
	dir, g := fixture(t)
	var ids []string
	for _, name := range []string{"first", "middle", "last"} {
		write(t, dir, "a", name)
		g("add", ".")
		g("commit", "-m", name)
		ids = append(ids, g("rev-parse", "HEAD"))
	}
	r, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	q := Query{Tips: []string{ids[2]}, Exact: []string{ids[0], ids[2]}, Limit: 10}
	index, err := r.HistoryIndex(context.Background(), q)
	if err != nil || index.Len() != 2 {
		t.Fatal(index, err)
	}
	cs, err := r.History(context.Background(), q)
	if err != nil || len(cs) != 2 || cs[0].OID != ids[2] || cs[1].OID != ids[0] {
		t.Fatal(cs, err)
	}
	q.Exact = []string{ids[1]}
	if index.Matches(r, q) {
		t.Fatal("selection identity reused")
	}
	q.Exact = []string{ids[0], ids[2]}
	q.Text = "last"
	q.Kind = "提交信息"
	next, err := r.HistoryIndex(context.Background(), q)
	if err != nil || next.Len() != 1 {
		t.Fatal(next, err)
	}
	if index.Position(ids[1]) != -1 {
		t.Fatal("ancestor leaked")
	}
}

func TestPatchExportsOverrideLocalSubmoduleDisplayAndApplyGitlink(t *testing.T) {
	dir, g := fixture(t)
	write(t, dir, "a", "one")
	g("add", ".")
	g("commit", "-m", "one")
	subOld := g("rev-parse", "HEAD")
	write(t, dir, "a", "two")
	g("add", ".")
	g("commit", "-m", "two")
	subNew := g("rev-parse", "HEAD")
	g("update-index", "--add", "--cacheinfo", "160000,"+subOld+",module")
	g("commit", "-m", "old link")
	old := g("rev-parse", "HEAD")
	g("update-index", "--cacheinfo", "160000,"+subNew+",module")
	g("commit", "-m", "new link")
	tip := g("rev-parse", "HEAD")
	r, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"log", "diff"} {
		g("config", "diff.submodule", mode)
		patch, err := r.ComparisonExport(context.Background(), Comparison{Old: old, New: tip}, true)
		if err != nil || !strings.Contains(string(patch), "+Subproject commit "+subNew) {
			t.Fatalf("%s: %s %v", mode, patch, err)
		}
		mail, err := r.MailPatch(context.Background(), tip)
		if err != nil || !strings.Contains(string(mail), "+Subproject commit "+subNew) {
			t.Fatalf("mail %s: %s %v", mode, mail, err)
		}
		dest, dg := fixture(t)
		dg("update-index", "--add", "--cacheinfo", "160000,"+subOld+",module")
		c := command(context.Background(), dest, "apply", "--cached", "-")
		c.Stdin = strings.NewReader(string(patch))
		if b, e := c.CombinedOutput(); e != nil {
			t.Fatalf("apply link: %v %s", e, b)
		}
		if stage := dg("ls-files", "--stage"); !strings.Contains(stage, subNew) {
			t.Fatal(stage)
		}
	}
}
