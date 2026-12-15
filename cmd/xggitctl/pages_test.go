package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestAllReadOptions(t *testing.T) {
	for _, args := range []string{
		"workspace list --scope untracked --all", "file read path --all", "diff files HEAD WORKTREE --all", "diff read HEAD INDEX --path path --all",
		"read xggit://git/diff?old=INDEX&new=WORKTREE --all", "diff files HEAD refs/heads/WORKTREE --all",
	} {
		o, r, _, err := parseObject(strings.Fields(args))
		if err != nil || !o.allPages || r.Limit != 200 {
			t.Fatal(args, err, r)
		}
	}
	for _, args := range []string{
		"file read path --lines 1-3 --all", "diff files HEAD INDEX --all --limit 1", "file read path --all --cursor foo",
		"file open path --all", "history list --all", "read xggit://git/blob/path#L1 --all",
		"diff files WORKTREE HEAD", "diff files foo INDEX", "compare HEAD WORKTREE",
	} {
		if _, _, _, err := parseObject(strings.Fields(args)); err == nil {
			t.Fatal(args)
		}
	}
}

func TestAllReadPages(t *testing.T) {
	for _, tc := range []struct{ first, last, want string }{
		{`"source":{"lines":[{"number":1,"text":"a"}],"truncated":true}`, `"source":{"lines":[{"number":2,"text":"b"}]}`, `"lines":[{"number":1,"text":"a"},{"number":2,"text":"b"}]`},
		{`"source":{"patch":"+a\n","truncated":true}`, `"source":{"patch":"-b"}`, `"patch":"+a\n-b"`},
		{`"kind":"workspace","source":{"files":[{"path":"a"}],"nextCursor":"c"}`, `"kind":"workspace","source":{"files":[{"path":"b"}]}`, `"files":[{"path":"a"},{"path":"b"}]`},
		{`"items":[{"path":"a"}]`, `"items":[{"path":"b"}]`, `"items":[{"path":"a"},{"path":"b"}]`},
	} {
		got, err := readAllPages(func(cursor string) (json.RawMessage, error) {
			switch cursor {
			case "":
				return json.RawMessage(`{"address":"a","total":2,"returned":1,"complete":false,"nextCursor":"c",` + tc.first + "}"), nil
			case "c":
				return json.RawMessage(`{"address":"a","total":2,"returned":1,"complete":true,` + tc.last + "}"), nil
			}
			return nil, errors.New("unexpected cursor")
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{tc.want, `"pages":2`, `"returned":2`, `"complete":true`} {
			if !strings.Contains(string(got), want) || strings.Contains(string(got), "nextCursor") || strings.Contains(string(got), "truncated") {
				t.Fatal(string(got))
			}
		}
	}
	empty, err := readAllPages(func(string) (json.RawMessage, error) {
		return json.RawMessage(`{"address":"a","total":0,"returned":0,"complete":true,"source":{}}`), nil
	})
	if err != nil || !strings.Contains(string(empty), `"lines":[]`) {
		t.Fatal(string(empty), err)
	}
}

func TestAllReadRejectsPartialResults(t *testing.T) {
	const first = `{"address":"a","total":2,"returned":1,"complete":false,"nextCursor":"c","source":{"lines":[{"number":1}]}}`
	const last = `{"address":"a","total":2,"returned":1,"complete":true,"source":{"lines":[{"number":2}]}}`
	for _, bad := range []string{"", first, strings.Replace(last, `"a"`, `"b"`, 1), strings.Replace(last, `"number":2`, `"number":1`, 1), strings.Replace(last, `"total":2`, `"total":3`, 1), strings.Replace(last, `"returned":1`, `"returned":0`, 1)} {
		got, err := readAllPages(func(cursor string) (json.RawMessage, error) {
			if cursor == "" {
				return json.RawMessage(first), nil
			}
			if bad == "" {
				return nil, errors.New("cursor_expired")
			}
			return json.RawMessage(bad), nil
		})
		if err == nil || got != nil {
			t.Fatal(bad, string(got))
		}
	}
	calls := 0
	got, err := readAllPages(func(string) (json.RawMessage, error) {
		calls++
		return json.RawMessage(fmt.Sprintf(`{"address":"a","total":500,"returned":1,"complete":false,"nextCursor":"%d","items":[{}]}`, calls)), nil
	})
	if err == nil || got != nil || calls != 256 {
		t.Fatal(err, calls)
	}
}
