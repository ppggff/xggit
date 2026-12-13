package gitread

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestParseTreeKeepsRawNamesModesAndObjectMetadata(t *testing.T) {
	a := strings.Repeat("a", 40)
	b := strings.Repeat("7", 64)
	rows := []string{
		"100644 blob " + a + "    34\tsource\tfile\n.go",
		"100644 blob " + b + " 0\t\xff.txt",
		"100755\u00a0blob " + a + "  1234\t./tool",
		"120000 blob " + b + "  8\tlink",
		"160000 commit " + a + "  -\tmodule",
		"040000 tree " + b + "  -\tchild",
	}
	for _, prefix := range []string{"", "path/sub/"} {
		for _, end := range []string{"", "\x00", "\x00\x00"} {
			raw := []byte("\x00" + strings.Join(rows, "\x00\x00") + end)
			got, err := parseTree(raw, prefix)
			clear(raw)
			want := []File{
				{Mode: "100644", OID: a, Size: 34, Path: prefix + "source\tfile\n.go"},
				{Mode: "100644", OID: b, Path: prefix + "\xff.txt"},
				{Mode: "100755", OID: a, Size: 1234, Path: prefix + "./tool"},
				{Mode: "120000", OID: b, Size: 8, Path: prefix + "link"},
				{Mode: "160000", OID: a, Path: prefix + "module", Status: "submodule"},
				{Mode: "040000", OID: b, Path: prefix + "child"},
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal(prefix, err, got)
			}
		}
	}
}
func TestParseTreeRejectsIncompleteRowsWithoutPublishingPrefix(t *testing.T) {
	for _, data := range [][]byte{nil, {}, bytes.Repeat([]byte{0}, 64<<10)} {
		if got, err := parseTree(data, ""); err != nil || got != nil {
			t.Fatal("unexpected empty tree", err, len(got))
		}
	}
	row := "100644 blob " + strings.Repeat("b", 40) + "  1\tok\x00"
	for _, bad := range []string{"missing separator", "100644 blob id\tmissing", "100644 blob id 2 extra\ttoo many"} {
		if got, err := parseTree([]byte(row+bad), "dir/"); err == nil || got != nil {
			t.Fatal("partial result on invalid metadata", bad, err, got)
		}
	}
}
func BenchmarkVersionTree(b *testing.B) {
	for _, n := range []int{1, 128, 50_000} {
		var data bytes.Buffer
		for i := range n {
			mode, kind := "100644", "blob"
			if i%180 == 32 {
				mode = "100755"
			}
			if i%101 == 7 {
				mode, kind = "160000", "commit"
			}
			fmt.Fprintf(&data, "%s %s %040x %7d\tsrc/项目/code/%05d/file.txt\x00", mode, kind, i+1, i*1029, i)
		}
		for _, prefix := range []string{"", "subtree/"} {
			if n > 128 && prefix != "" {
				continue
			}
			b.Run(fmt.Sprintf("%d/prefix=%t", n, prefix != ""), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					out, err := parseTree(data.Bytes(), prefix)
					if err != nil || len(out) != n || !strings.HasPrefix(out[0].Path, prefix) {
						b.Fatal(err, len(out))
					}
				}
			})
		}
	}
}
