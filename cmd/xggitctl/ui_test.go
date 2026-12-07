package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/automation"
)

func TestCLIUIFindRequestAndValidation(t *testing.T) {
	dir := t.TempDir()
	const instance = "aaaa0000-0000-4000-8000-000000000001"
	t.Setenv("XGGITCTL_CONTEXT_DIR", filepath.Join(dir, "contexts"))
	path, err := contextPath("review", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveContext(path, connection{Directory: dir, Instance: instance, ClientKey: strings.Repeat("a", 64), AuthorKey: strings.Repeat("b", 64), AuthorConfirmed: true}); err != nil {
		t.Fatal(err)
	}
	requests := make(chan automation.UIRequest, 5)
	view := strings.Repeat("c", 64)
	s, err := automation.StartCLI(dir, instance, "test-run", func(_ context.Context, req automation.Request) automation.Response {
		r, err := automation.DecodeUIRequest(req)
		if err != nil || req.Method != "cli.ui.find" || r.View != view || req.Grant == "" || req.Author == "" {
			t.Errorf("unexpected find request: method=%s error=%v", req.Method, err)
			return automation.Response{Error: &automation.Error{Code: "invalid_arguments"}}
		}
		requests <- r
		return automation.Response{Ready: true, Data: json.RawMessage(`{"mode":"locate","matchCount":2}`)}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, tc := range []struct {
		words       []string
		action, val string
		exit        int
	}{
		{[]string{"set", "--query", "--测试"}, "set", "--测试", 0},
		{[]string{"set", "--query", ""}, "set", "", 0},
		{[]string{"next"}, "next", "", 0},
		{[]string{"previous"}, "previous", "", 0},
		{[]string{"mode", "filter"}, "mode", "filter", 0},
		{[]string{"next", "--wait"}, "", "", 2},
		{[]string{"previous", "--query", "extra"}, "", "", 2},
		{[]string{"set"}, "", "", 2},
		{[]string{"set", "--query", "multiple\nlines"}, "", "", 2},
		{[]string{"next", "--page", "background"}, "", "", 2},
		{[]string{"mode", "unknown"}, "", "", 2},
	} {
		var out, diag bytes.Buffer
		args := append([]string{"--context", "review", "ui", "find", "--if-view", view}, tc.words...)
		if exit := run(context.Background(), args, strings.NewReader(""), &out, &diag); exit != tc.exit {
			t.Fatalf("%v: got exit %d, want %d: %s", tc.words, exit, tc.exit, &diag)
		}
		if tc.exit != 0 {
			if len(requests) != 0 {
				t.Fatalf("invalid arguments reached transport: %v", tc.words)
			}
			continue
		}
		r := <-requests
		if r.Find.Action != tc.action ||
			tc.action == "set" && (r.Find.Query == nil || *r.Find.Query != tc.val) ||
			tc.action == "mode" && r.Find.Mode != tc.val || !strings.Contains(out.String(), "matchCount") {
			t.Fatalf("incorrect find request or output: %+v %s", r.Find, &out)
		}
	}
}
