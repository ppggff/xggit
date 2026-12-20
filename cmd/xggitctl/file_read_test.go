package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"xggit/internal/automation"
)

func TestFileReadOptions(t *testing.T) {
	_, r, _, err := parseObjectWords([]string{"file", "read", "a #1", "-b", "--rev", "HEAD", "--offset", "5", "--length", "8", "--format", "base64"})
	if err != nil || r.Bytes == nil || r.Bytes.Offset != 5 || r.Bytes.Length != 8 || r.Bytes.Format != "base64" || len(r.Paths) != 2 || r.Paths[1] != "-b" {
		t.Fatal(r, err)
	}
	for _, s := range []string{
		"file read a --offset -1", "file read a --length 0", "file read a --length 32769",
		"file read a --format raw", "file read a --length 8 --all", "file read a --offset 0 --lines 1-2",
		"file open a --length 4", "diff read HEAD INDEX --path f --length 4", "file read a ../b",
		"file read a .git/config", "file read a b --cursor test", "file read a b --lines 1-3",
		"file read a b --rev HEAD --version index", "file read " + strings.Repeat("a ", 33),
	} {
		if _, _, _, err := parseObjectWords(strings.Fields(s)); err == nil {
			t.Fatal(s)
		}
	}
}

func TestFileReadReassemblesFragments(t *testing.T) {
	for _, kind := range []string{"lines", "patch"} {
		for _, offset := range []int{3, 4} {
			calls := 0
			got, err := readAllPages(func(cursor string) (json.RawMessage, error) {
				calls++
				last := cursor != ""
				text := "界"
				if last {
					text = "末"
				}
				src := map[string]any{"partialLine": !last}
				if kind == "lines" {
					src[kind] = []any{map[string]any{"number": 1, "text": text}}
				} else {
					src[kind] = text
				}
				v := map[string]any{"total": 1, "address": "a", "complete": last, "returned": calls - 1, "source": src}
				if last {
					src["lineByteOffset"] = offset
				} else {
					v["nextCursor"] = "next"
				}
				return json.Marshal(v)
			})
			if offset != 3 {
				if err == nil || got != nil {
					t.Fatal("accepted a gap")
				}
				continue
			}
			if err != nil || !strings.Contains(string(got), "界末") || strings.Contains(string(got), "partialLine") || strings.Contains(string(got), "lineByteOffset") || !strings.Contains(string(got), `"pages":2`) {
				t.Fatal(err, string(got))
			}
		}
	}
}

func TestBatchAllFollowsOnlyIncompleteMembers(t *testing.T) {
	dir := t.TempDir()
	const id = "aaaa0000-0000-4000-8000-000000000001"
	const fixed = "xggit://demo/git/blob/a?rev=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	s, err := automation.StartCLI(dir, id, "run", func(_ context.Context, req automation.Request) automation.Response {
		r, _, e := automation.DecodeObject(req.Arguments)
		if e != nil {
			t.Error(e)
		}
		if len(r.Paths) == 2 {
			return automation.Response{Data: json.RawMessage(fmt.Sprintf(`{"status":"partial","complete":false,"items":[{"path":"a","address":"%s","status":"current","total":1,"returned":0,"complete":false,"nextCursor":"abc","source":{"lines":[{"number":1,"text":"A"}],"partialLine":true}},{"path":"missing","address":"other","status":"path_unavailable","complete":false}]}`, fixed))}
		}
		if r.URI != fixed || r.Cursor != "abc" || len(r.Paths) != 0 {
			t.Error("lost fixed address", r)
		}
		return automation.Response{Data: json.RawMessage(fmt.Sprintf(`{"address":"%s","total":1,"returned":1,"complete":true,"source":{"lines":[{"number":1,"text":"B"}],"lineByteOffset":1}}`, fixed))}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, r, _, err := parseObjectWords([]string{"file", "read", "a", "missing", "--all"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := readAllFiles(t.Context(), connection{Directory: dir, Instance: id}, r)
	if err != nil || !strings.Contains(string(data), `"text":"AB"`) || !strings.Contains(string(data), `"status":"partial"`) || !strings.Contains(string(data), "path_unavailable") {
		t.Fatal(err, string(data))
	}
}
