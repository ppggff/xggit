package gitread

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTreeDirectoryIsShallowVersionBoundAndReadOnly(t *testing.T) {
	d, g := fixture(t)
	for _, dir := range []string{"src/nested", "other"} {
		if err := os.MkdirAll(filepath.Join(d, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, d, "top.txt", "top\n")
	write(t, d, "src/one.go", "one\n")
	write(t, d, "src/nested/制表\t换行\n.go", "nested\n")
	write(t, d, "other/hidden.txt", "hidden\n")
	g("add", ".")
	g("commit", "-m", "initial")
	first := g("rev-parse", "HEAD")
	write(t, d, "src/new.go", "new\n")
	g("add", ".")
	g("commit", "-m", "second")
	r, err := Open(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	baseline := map[string][32]byte{}
	for _, name := range []string{"HEAD", "index", "config"} {
		b, _ := os.ReadFile(filepath.Join(d, ".git", name))
		baseline[name] = sha256.Sum256(b)
	}
	root, err := r.TreeDirectory(context.Background(), first, "")
	if err != nil || len(root) != 3 {
		t.Fatal(root, err)
	}
	for _, f := range root {
		if f.Path != "top.txt" && f.Mode != "040000" {
			t.Fatal("recursive entry", f)
		}
	}
	src, err := r.TreeDirectory(context.Background(), first, "src")
	if err != nil || len(src) != 2 {
		t.Fatal(src, err)
	}
	all, err := r.Tree(context.Background(), first)
	if err != nil {
		t.Fatal(err)
	}
	var walked []File
	var walk func(string)
	walk = func(dir string) {
		fs, e := r.TreeDirectory(context.Background(), first, dir)
		if e != nil {
			t.Fatal(e)
		}
		for _, f := range fs {
			if f.Mode == "040000" {
				walk(f.Path)
			} else {
				walked = append(walked, f)
			}
		}
	}
	walk("")
	if !reflect.DeepEqual(walked, all) {
		t.Fatal("shallow traversal differs from recursive snapshot", walked, all)
	}
	for _, dir := range []string{"../outside", "/absolute", "src/../other", "top.txt", "missing"} {
		if _, err := r.TreeDirectory(context.Background(), first, dir); err == nil {
			t.Fatal("accepted invalid directory", dir)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.TreeDirectory(ctx, first, ""); err == nil {
		t.Fatal("canceled directory read succeeded")
	}
	for name, before := range baseline {
		b, _ := os.ReadFile(filepath.Join(d, ".git", name))
		if sha256.Sum256(b) != before {
			t.Fatal("query changed", name)
		}
	}
}

// Opt-in real-repository metadata measurement; ordinary tests never open it.
func BenchmarkSnapshotTree(b *testing.B) {
	repo := os.Getenv("XGGIT_BENCH_REPO")
	if repo == "" {
		b.Skip("set XGGIT_BENCH_REPO")
	}
	r, err := Open(context.Background(), repo)
	if err != nil {
		b.Fatal(err)
	}
	for _, kind := range []string{"root", "recursive"} {
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var fs []File
				var err error
				if kind == "root" {
					fs, err = r.TreeDirectory(context.Background(), r.Head, "")
				} else {
					fs, err = r.Tree(context.Background(), r.Head)
				}
				if err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(float64(len(fs)), "entries/op")
			}
		})
	}
}
