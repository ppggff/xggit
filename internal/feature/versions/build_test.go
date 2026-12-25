package versions

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"xggit/internal/gitread"
)

func BenchmarkBuildVersionCandidates(b *testing.B) {
	from := Source{Common: "/home/example/sources/app.git", Worktree: "/home/example/worktrees/v2", Catalog: "main"}
	rev := strings.Repeat("9", 40)
	for _, tc := range []struct {
		label, prefix string
		n             int
	}{
		{"small", "src/", 3},
		{"catalog", "src/core/feature/module/", 50000},
		{"mixed", "docs/目录/<release>/safe & sound\"/", 8000},
		{"nested", strings.Repeat("component/src/", 7), 20000},
	} {
		entries := make([]gitread.File, tc.n)
		for i := range entries {
			entries[i] = gitread.File{Path: fmt.Sprintf("%sfile-%06d.txt", tc.prefix, i), Mode: "100644"}
		}
		b.Run(tc.label, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				result, err := list(context.Background(), entries, from, rev)
				if err != nil || len(result.candidates) != len(entries) {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestBuildMatchesCanonicalIDsAndRawPathDigest(t *testing.T) {
	from := Source{Common: "/main/目录\t<&>", Worktree: "/new \"tree\"", Catalog: "a\nb\xff"}
	revision := strings.Repeat("1", 64)
	entries := []gitread.File{
		{Path: "submodule", Mode: "160000"}, {Path: "folder", Mode: "040000"},
		{Path: "x/\u2028\u2029.你好"}, {Path: "z/" + strings.Repeat("long", 2048)},
		{Path: "other/\\\"escaped\\\"&<file>"}, {Path: "y/\xff\xfe"},
	}
	for i := 1; i < 256; i++ {
		entries = append(entries, gitread.File{Path: fmt.Sprintf("input-%03d-", i) + string([]byte{byte(i)}) + "tail"})
	}
	// Key order follows the tree walk even though the output is sorted.
	digest := sha256.New()
	paths := map[string]bool{}
	for _, entry := range entries[2:] {
		paths[entry.Path] = true
		digest.Write([]byte(entry.Path))
		digest.Write([]byte{0})
	}
	snap, err := list(context.Background(), entries, from, revision)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.candidates) != len(paths) || snap.key != fmt.Sprintf("%x", digest.Sum(nil)) {
		t.Fatal(len(snap.candidates), snap.key)
	}
	for i, c := range snap.candidates {
		if !paths[c.path] || c.title != c.path || c.revision != revision || i > 0 && snap.candidates[i-1].path >= c.path {
			t.Fatalf("path changed: %q", c.path)
		}
		id, err := json.Marshal([]string{"version-file", from.Common, from.Catalog, from.Worktree, revision, c.path})
		if err != nil || string(id) != c.id {
			t.Fatalf("noncanonical ID for %q", c.path)
		}
		delete(paths, c.path)
	}
	if len(paths) != 0 {
		t.Fatal("lost raw paths", len(paths))
	}
}
