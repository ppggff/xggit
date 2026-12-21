package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"xggit/internal/automation"
)

func TestCLIUIFindRequestAndValidation(t *testing.T) {
	dir := t.TempDir()
	const instance = "aaaa0000-0000-4000-8000-000000000001"
	t.Setenv("XGGIT_STATE_DIR", dir)
	requests := make(chan automation.UIRequest, 5)
	view := strings.Repeat("c", 64)
	s, err := automation.StartCLI(dir, instance, "test-run", func(_ context.Context, req automation.Request) automation.Response {
		r, err := automation.DecodeUIRequest(req)
		if err != nil || req.Method != "cli.ui.find" || r.View != view || !req.Local || req.Grant != "" || req.Author != "" {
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
		{[]string{"next", "--wait"}, "next", "", 0},
		{[]string{"previous", "--query", "extra"}, "", "", 2},
		{[]string{"set"}, "", "", 2},
		{[]string{"set", "--query", "multiple\nlines"}, "", "", 2},
		{[]string{"next", "--page", "background"}, "", "", 2},
		{[]string{"mode", "unknown"}, "", "", 2},
	} {
		var out, diag bytes.Buffer
		args := append([]string{"ui", "find", "--if-view", view}, tc.words...)
		if exit := runCLI(context.Background(), args, strings.NewReader(""), &out, &diag); exit != tc.exit {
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

func TestCLIHistorySearchOptions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XGGIT_STATE_DIR", dir)
	received := make(chan automation.Request, 4)
	s, err := automation.StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", "test-run", func(_ context.Context, req automation.Request) automation.Response {
		if req.Method == "cli.usage" {
			return automation.Response{Ready: true}
		}
		received <- req
		return automation.Response{Ready: true, Data: json.RawMessage(`{"status":"complete","matchCount":1}`)}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, args := range [][]string{
		{"ui", "filter", "add", "--expr", "/author Alice", "--join", "OR", "--wait"},
		{"ui", "find", "set", "--expr", "/message fix", "--no-wait"},
		{"ui", "background", "resume"},
		{"history", "list", "--expr", "/message fix"},
		{"ui", "state", "--include", "search,find"},
	} {
		var out, diag bytes.Buffer
		if exit := runCLI(t.Context(), args, nil, &out, &diag); exit != 0 {
			t.Fatalf("%v %d %s", args, exit, diag.String())
		}
		req := <-received
		if req.Method == "cli.ui.find" {
			r, err := automation.DecodeUIRequest(req)
			if err != nil || r.Find.Action != args[2] || args[1] != "find" && r.Find.Scope != args[1] || args[2] == "add" && (r.Find.Join != "or" || req.WaitMillis != 8000) {
				t.Fatal(args, r.Find, err)
			}
		} else {
			r, uri, err := automation.DecodeObject(req.Arguments)
			if err != nil || args[0] == "history" && uri.Get("expr") != "/message fix" || args[0] == "ui" && strings.Join(r.Include, ",") != "search,find" {
				t.Fatal(args, r, uri, err)
			}
		}
	}
	for _, line := range []string{"ui filter set --query abc", "ui filter join 0", "ui find add --expr a --join xor", "ui find set --expr a --query b", "ui find clear --wait --no-wait", "ui background next", "history list --query x --expr y"} {
		var out, diag bytes.Buffer
		if exit := runCLI(t.Context(), strings.Fields(line), nil, &out, &diag); exit == 0 || len(received) != 0 {
			t.Fatalf("%s: %d %s", line, exit, diag.String())
		}
	}
}

// Drop the reply after accepting an append. Only a read of its receipt may follow.
func TestCLIHistoryLostResponse(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XGGIT_STATE_DIR", dir)
	calls := make(chan automation.Request, 4)
	server, err := automation.StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", "test-run", func(_ context.Context, req automation.Request) automation.Response {
		calls <- req
		if req.Method == "cli.ui.find" {
			panic(http.ErrAbortHandler)
		}
		return automation.Response{Ready: true, Data: json.RawMessage(`{"status":"complete","matchCount":2}`)}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	var out, diag bytes.Buffer
	if exit := runCLI(t.Context(), []string{"ui", "filter", "add", "--expr", "/message Second", "--wait", "--json"}, nil, &out, &diag); exit != 0 || len(calls) != 2 {
		t.Fatalf("%d %d %s", exit, len(calls), diag.String())
	}
	sent, observed := <-calls, <-calls
	a, e := automation.DecodeUIRequest(sent)
	b, f := automation.DecodeUIRequest(observed)
	if e != nil || f != nil || a.Operation == "" || b.Operation != a.Operation || observed.Method != "cli.ui.find.result" || b.Find != nil || !strings.Contains(out.String(), `"matchCount":2`) {
		t.Fatal(a, b, out.String(), e, f)
	}
}

// The same terminal phase can be an acknowledged cancellation or a
// rejected move. Check the actual CLI exit and JSON, not just the RPC.
func TestCLIHistoryLocateOutcomes(t *testing.T) {
	const instance = "aaaa0000-0000-4000-8000-000000000001"
	view := strings.Repeat("d", 64)
	for _, tc := range []struct {
		name, scope, action string
		data, rejected      string
		exit                int
		code                string
	}{
		{"acknowledge cancel", "find", "cancel", `{"scope":"locate","status":"canceled","canRetry":true,"incomplete":true}`, "", 0, ""},
		{"failed retry", "find", "retry", `{"scope":"locate","status":"failed","canRetry":true,"error":"bad pattern"}`, "", 6, "search_failed"},
		{"stale retry", "find", "retry", "", "invalid_arguments", 2, "invalid_arguments"},
		{"canceled move", "find", "previous", "", "search_canceled", 6, "search_canceled"},
		{"invalid move", "find", "next", "", "search_invalid", 6, "search_invalid"},
		{"empty results", "find", "next", `{"scope":"locate","status":"complete","matchCount":0,"currentIndex":0}`, "", 0, ""},
		{"separate filter", "filter", "retry", `{"scope":"filter","mode":"locate","status":"complete","locateStatus":"canceled","matchCount":1}`, "", 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("XGGIT_STATE_DIR", dir)
			calls := make(chan struct{}, 1)
			s, err := automation.StartCLI(dir, instance, "test-run", func(_ context.Context, req automation.Request) automation.Response {
				if req.Method == "cli.usage" {
					return automation.Response{Ready: true}
				}
				select {
				case calls <- struct{}{}:
				default:
					t.Error("unexpected additional operation")
				}
				r, err := automation.DecodeUIRequest(req)
				if err != nil || req.Method != "cli.ui.find" || r.Find == nil || r.View != view || req.WaitMillis <= 0 ||
					r.Find.Action != tc.action || (r.Find.Scope == "filter") != (tc.scope == "filter") {
					t.Errorf("unexpected history action %s %+v %v", req.Method, r.Find, err)
				}
				if tc.rejected != "" {
					return automation.Response{Error: &automation.Error{Code: tc.rejected}}
				}
				return automation.Response{Ready: true, Data: json.RawMessage(tc.data)}
			})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			var out, diag bytes.Buffer
			args := []string{"ui", tc.scope, tc.action, "--if-view", view, "--wait", "--json"}
			exit := runCLI(t.Context(), args, nil, &out, &diag)
			if exit != tc.exit || len(calls) != 1 {
				t.Fatalf("exit=%d calls=%d stdout=%s stderr=%s", exit, len(calls), &out, &diag)
			}
			if exit == 0 {
				if diag.Len() != 0 || strings.TrimSpace(out.String()) != tc.data {
					t.Fatalf("changed search outcome: %s %s", &out, &diag)
				}
				return
			}
			var failure struct{ Error automation.Error }
			if out.Len() != 0 || json.Unmarshal(diag.Bytes(), &failure) != nil || failure.Error.Code != tc.code {
				t.Fatalf("wrong failure: %s %s", &out, &diag)
			}
		})
	}
}
