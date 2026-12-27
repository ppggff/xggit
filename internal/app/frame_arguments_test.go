package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"xggit/internal/cmdexec"
)

func benchmarkCommandValues() []encodingExample {
	return []encodingExample{
		{},
		{Repository: "repo", Page: "page001", Target: "history", Path: "src/internal/history.go"},
		{Visible: cmdexec.Bool(false), CaseSensitive: cmdexec.Bool(true), Query: cmdexec.Text("a<&>🧪\u2028\xff"), Enabled: cmdexec.Bool(false), Mode: "both"},
		{Folds: "a", Fields: []cmdexec.FormField{{Name: "name", Value: "<value>"}, {Name: "path", Value: "/a"}}, Commits: []string{strings.Repeat("a", 40), strings.Repeat("f", 64)}, Ranges: []cmdexec.SelectionRange{{First: "first", Last: "last"}}, TreeChanges: []cmdexec.DirectoryChange{{Target: "ab", Expanded: true}}},
		{Present: map[string]bool{"line": true}, Repository: "R", Page: "document"},
		{Line: "21", Present: map[string]bool{"line": true}, Query: cmdexec.Text(""), RequestID: "A"},
	}
}
func TestSerializedCommandArgsAreDetached(t *testing.T) {
	values := benchmarkCommandValues()
	var keep [][]byte
	for _, v := range values {
		keep = append(keep, cmdexec.EncodeArgs(v))
	}
	check := func(i int, v encodingExample) {
		data, key := cmdexec.EncodeControlArgs(v)
		original, _ := json.Marshal(v)
		wire := original
		if v.Line == "" && v.Present["line"] {
			wire, _ = json.Marshal(struct {
				encodingExample
				Line string `json:"line"`
			}{encodingExample: v})
		}
		if !bytes.Equal(data, wire) || key != fmt.Sprintf("%x", sha256.Sum256(original)) || !bytes.Equal(keep[i], wire) {
			t.Errorf("command %d changed bytes or key", i)
		}
		if len(data) > 0 {
			data[0] = '!'
		}
	}
	var wg sync.WaitGroup
	for n := range 8 {
		wg.Go(func() {
			for k := range 128 {
				i := (n + k) % len(values)
				check(i, values[i])
			}
		})
	}
	wg.Wait()
	for i, v := range values {
		check(i, v)
	}
}
func BenchmarkFrameCommandEncoding(b *testing.B) {
	values := benchmarkCommandValues()
	for i, name := range []string{"empty", "target", "query", "nested", "clear"} {
		b.Run(name, func(b *testing.B) {
			v := values[i]
			b.ReportAllocs()
			for b.Loop() {
				data, key := cmdexec.EncodeControlArgs(v)
				if len(data) == 0 || len(key) != 64 {
					b.Fatal("empty output")
				}
			}
		})
	}
	b.Run("shortcuts", func(b *testing.B) {
		a := stateScaleFixture("history", 1)
		n := len(a.shortcutFrame().entries)
		if n == 0 {
			b.Fatal("no bindings")
		}
		b.ReportAllocs()
		for b.Loop() {
			if len(a.shortcutFrame().entries) != n {
				b.Fatal("changed shortcuts")
			}
		}
	})
}
