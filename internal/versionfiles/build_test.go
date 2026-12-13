package versionfiles

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func BenchmarkBuildVersionCandidates(b *testing.B) {
	identity := Identity{Common: "/home/example/sources/app.git", Worktree: "/home/example/worktrees/v2", Source: "main"}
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
		entries := make([]Entry, tc.n)
		for i := range entries {
			entries[i] = Entry{Path: fmt.Sprintf("%sfile-%06d.txt", tc.prefix, i), Mode: "100644"}
		}
		b.Run(tc.label, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				result, err := Build(entries, identity, rev)
				if err != nil || len(result.Candidates) != len(entries) {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestBuildMatchesCanonicalIDsAndRawPathDigest(t *testing.T) {
	identity := Identity{Common: "/main/目录\t<&>", Worktree: "/new \"tree\"", Source: "a\nb\xff"}
	revision := strings.Repeat("1", 64)
	entries := []Entry{
		{Path: "submodule", Mode: "160000"}, {Path: "folder", Mode: "040000"},
		{Path: "x/\u2028\u2029.你好"}, {Path: "z/" + strings.Repeat("long", 2048)},
		{Path: "other/\\\"escaped\\\"&<file>"}, {Path: "y/\xff\xfe"},
	}
	for i := 1; i < 256; i++ {
		entries = append(entries, Entry{Path: fmt.Sprintf("input-%03d-", i) + string([]byte{byte(i)}) + "tail"})
	}
	// Key order follows the tree walk even though the output is sorted.
	digest := sha256.New()
	paths := map[string]bool{}
	for _, entry := range entries[2:] {
		paths[entry.Path] = true
		digest.Write([]byte(entry.Path))
		digest.Write([]byte{0})
	}
	snap, err := Build(entries, identity, revision)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Candidates) != len(paths) || snap.Key != fmt.Sprintf("%x", digest.Sum(nil)) {
		t.Fatal(len(snap.Candidates), snap.Key)
	}
	for i, c := range snap.Candidates {
		if !paths[c.Path] || c.Title != c.Path || c.Target != revision || i > 0 && snap.Candidates[i-1].Path >= c.Path {
			t.Fatalf("path changed: %q", c.Path)
		}
		id, err := json.Marshal([]string{"version-file", identity.Common, identity.Source, identity.Worktree, revision, c.Path})
		if err != nil || string(id) != c.ID {
			t.Fatalf("noncanonical ID for %q", c.Path)
		}
		delete(paths, c.Path)
	}
	if len(paths) != 0 {
		t.Fatal("lost raw paths", len(paths))
	}
}
