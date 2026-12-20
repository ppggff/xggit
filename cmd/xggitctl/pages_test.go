package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"xggit/internal/automation"
)

func TestAllReadOptions(t *testing.T) {
	for _, args := range []string{
		"file list --all", "file list --rev HEAD --all", "read xggit://ui/current/files --all", "read xggit://ui/tabs/123/files/items --all",
		"read xggit://git/tree?rev=HEAD --all", "workspace list --scope untracked --all", "file read path --all", "diff files HEAD WORKTREE --all", "diff read HEAD INDEX --path path --all",
		"read xggit://git/diff?old=INDEX&new=WORKTREE --all", "diff files HEAD refs/heads/WORKTREE --all",
	} {
		o, r, _, err := parseObjectWords(strings.Fields(args))
		if err != nil || !o.allPages || r.Limit != 200 {
			t.Fatal(args, err, r)
		}
	}
	for _, args := range []string{
		"file read path --lines 1-3 --all", "diff files HEAD INDEX --all --limit 1", "file read path --all --cursor foo",
		"file list --limit 10 --all", "file list --cursor abc --all", "read xggit://ui/current/files/selection --all",
		"read xggit://ui/current/list --all", "read xggit://ui/tabs/bad/more/files --cursor abc", "read xggit://ui/current/files/selection --cursor abc",
		"read xggit://git/tag/bad?oid=abc", "file open path --all", "history list --all", "read xggit://git/blob/path#L1 --all",
		"diff files WORKTREE HEAD", "diff files foo INDEX", "compare HEAD WORKTREE",
	} {
		if _, _, _, err := parseObjectWords(strings.Fields(args)); err == nil {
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

func TestFileListCursorOptions(t *testing.T) {
	for _, args := range []string{"file list --cursor next", "file list --rev HEAD --cursor next", "read xggit://ui/current/files/items --cursor next", "read xggit://ui/tabs/p/files --cursor next"} {
		_, r, _, err := parseObjectWords(strings.Fields(args))
		if err != nil || r.Cursor != "next" || r.Action != "read" {
			t.Fatal(args, err, r)
		}
	}
}

func TestFileListAllAcrossPages(t *testing.T) {
	dir := t.TempDir()
	const id = "aaaa0000-0000-4000-8000-000000000001"
	server, err := automation.StartCLI(dir, id, "run", func(_ context.Context, req automation.Request) automation.Response {
		q, uri, err := automation.DecodeObject(req.Arguments)
		if err != nil || !uri.UIFileList() || q.Limit != 200 || (q.Cursor != "" && q.Cursor != "more") {
			return automation.Response{Error: &automation.Error{Code: "invalid_arguments"}}
		}
		start, end := 0, 200
		page := map[string]any{"address": q.URI, "kind": "history", "total": 235, "complete": q.Cursor != ""}
		if q.Cursor == "" {
			page["nextCursor"] = "more"
		} else {
			start, end = 200, 235
		}
		rows := make([]map[string]any, 0, end-start)
		for i := start; i < end; i++ {
			rows = append(rows, map[string]any{"path": fmt.Sprint(i), "selected": i == 232})
		}
		page["items"], page["returned"] = rows, len(rows)
		raw, _ := json.Marshal(page)
		return automation.Response{Data: raw}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	var out, diag bytes.Buffer
	if status := runCLI(t.Context(), []string{"--state-dir", dir, "file", "list", "--all", "--json"}, strings.NewReader(""), &out, &diag); status != 0 {
		t.Fatal(status, diag.String())
	}
	var got struct {
		Items []struct {
			Path     string
			Selected bool
		}
		Pages, Total, Returned int
		Complete               bool
		NextCursor             string
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || !got.Complete || got.NextCursor != "" || got.Pages != 2 || got.Total != 235 || got.Returned != 235 || len(got.Items) != 235 {
		t.Fatal(err, got.Pages, got.Total, got.Returned)
	}
	for i, v := range got.Items {
		if v.Path != fmt.Sprint(i) || v.Selected != (i == 232) {
			t.Fatal(i, v)
		}
	}
}
