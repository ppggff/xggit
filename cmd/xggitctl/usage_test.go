package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"xggit/internal/automation"
)

func TestUsageRecordsOneSafeEventPerCLIInvocation(t *testing.T) {
	dir := t.TempDir()
	const id = "aaaa0000-0000-4000-8000-000000000001"
	var queries atomic.Int32
	s, err := automation.StartCLI(dir, id, "run", func(_ context.Context, r automation.Request) automation.Response {
		queries.Add(1)
		obj, _, e := automation.DecodeObject(r.Arguments)
		if e != nil || !strings.Contains(obj.URI, "diff") {
			return automation.Response{Error: &automation.Error{Code: "path_unavailable", Message: "PRIVATE_SERVER_ERROR"}}
		}
		raw := `{"address":"PRIVATE_URI","total":2,"returned":1,"complete":false,"items":[{"path":"PRIVATE_FILE"}],"nextCursor":"PRIVATE_CURSOR"}`
		if obj.Cursor != "" {
			raw = `{"address":"PRIVATE_URI","total":2,"returned":1,"complete":true,"items":[{"path":"PRIVATE_OTHER"}]}`
		}
		return automation.Response{Data: json.RawMessage(raw)}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	invoke := func(exit int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		if n := runCLI(t.Context(), append([]string{"--state-dir", dir, "--json"}, args...), strings.NewReader("PRIVATE_STDIN"), &out, &diag); n != exit {
			t.Fatal(n, diag.String())
		}
		return out.String() + diag.String()
	}
	invoke(5, "file", "read", "PRIVATE_PATH")
	if state := s.ReportState(); state.Usage || state.Calls != 0 {
		t.Fatal("enabled by default")
	}
	if err := s.SetUsageRecording(true); err != nil {
		t.Fatal(err)
	}
	invoke(0, "guide")
	invoke(0, "--help")
	invoke(3, "--instance", "bbbb0000-0000-4000-8000-000000000002", "ui", "state")
	if n := s.ReportState().Calls; n != 0 {
		t.Fatal("offline or mismatched instance recorded", n)
	}
	if out := invoke(0, "diff", "files", "HEAD", "WORKTREE", "--all"); !strings.Contains(out, `"pages":2`) {
		t.Fatal(out)
	}
	if out := invoke(5, "file", "read", "PRIVATE_PATH", "--repo", "PRIVATE_REPO"); !strings.Contains(out, "PRIVATE_SERVER_ERROR") {
		t.Fatal("diagnostics changed", out)
	}
	invoke(2, "workspace", "list", "--all", "--limit", "5")
	invoke(2, "PRIVATE_UNKNOWN", "PRIVATE_MORE")
	report := s.UsageReport()
	b, _ := json.Marshal(report)
	if strings.Contains(string(b), "PRIVATE") || strings.Contains(string(b), dir) || strings.Contains(string(b), id) || len(report.Entries) != 4 || report.Failures != 3 || queries.Load() != 4 {
		t.Fatal(string(b), queries.Load())
	}
	events := report.Entries
	if report.Commands["diff files"] != 1 || report.Errors["invalid_arguments"] != 2 || events[2].Issue != "all_conflict" || events[3].Issue != "unknown_command" || events[0].Resource != "git/diff" || events[0].Command != "diff files" || events[0].Comparison != "HEAD WORKTREE" || !events[0].All || !events[0].JSON || events[0].Result != "ok" || events[1].Result != "path_unavailable" || events[2].Result != "invalid_arguments" || events[3].Command != "unknown" {
		t.Fatal(events)
	}
	if err := s.SetUsageRecording(false); err != nil {
		t.Fatal(err)
	}
	invoke(5, "file", "read", "PRIVATE_PATH")
	if state := s.ReportState(); state.Usage || state.Calls != 0 {
		t.Fatal("disable did not erase usage")
	}
}
