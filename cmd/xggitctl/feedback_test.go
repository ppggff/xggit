package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/automation"
)

func TestFeedbackDiscoveryAndSubmission(t *testing.T) {
	dir := t.TempDir()
	const id = "aaaa0000-0000-4000-8000-000000000001"
	s, err := automation.StartCLI(dir, id, "run", func(_ context.Context, r automation.Request) automation.Response {
		if r.Method != "cli.object" {
			t.Errorf("unexpected method %s", r.Method)
		}
		return automation.Response{Error: &automation.Error{Code: "line_too_large", Message: "PRIVATE_DIAGNOSTIC"}}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	invoke := func(want int, args ...string) map[string]any {
		t.Helper()
		var out, diag bytes.Buffer
		args = append([]string{"--state-dir", dir, "--instance", id, "--json"}, args...)
		if exit := runCLI(t.Context(), args, nil, &out, &diag); exit != want {
			t.Fatal(exit, diag.String())
		}
		var data map[string]any
		if want != 0 {
			out = diag
		}
		if json.Unmarshal(out.Bytes(), &data) != nil {
			t.Fatal(out.String())
		}
		return data
	}
	read := func() map[string]any { return invoke(6, "file", "read", "PRIVATE_FILE", "--all") }
	if v := read(); v["feedback"] != nil || v["callId"] != nil {
		t.Fatal("off by default", v)
	}
	send := []string{"feedback", "send", "missing", "--problem", "No range reads for oversized lines", "--outcome", "blocked"}
	if v := invoke(6, send...); v["error"].(map[string]any)["code"] != "feedback_disabled" {
		t.Fatal(v)
	}
	if err = s.ConfigureReports(false, true, false); err != nil {
		t.Fatal(err)
	}
	if v := read(); v["feedback"] == nil || v["callId"] != nil {
		t.Fatal(v)
	}
	if v := invoke(0, send...); v["status"] != "saved" || v["localOnly"] != true {
		t.Fatal(v)
	}
	if v := invoke(0, send...); v["status"] != "duplicate" {
		t.Fatal(v)
	}
	if err = s.ConfigureReports(true, true, false); err != nil {
		t.Fatal(err)
	}
	v := read()
	call := v["callId"].(string)
	linked := []string{"feedback", "send", "inefficient", "--command", "file read", "--call", call, "--problem", "No way to continue reading", "--expected", "Support byte offsets"}
	if r := invoke(0, linked...); r["status"] != "saved" {
		t.Fatal(r)
	}
	for _, word := range []string{"list", "read", "clear", "get", "enable", "export"} {
		invoke(2, "feedback", word)
	}
	for _, unsafe := range []string{"/private/test", "https://example.invalid", "xggitctl file read notes", "`raw`", "token=xyz", "abc\ndef", "name@example.invalid", strings.Repeat("文", 241)} {
		invoke(2, "feedback", "send", "missing", "--problem", unsafe)
	}
	report := s.UsageReport()
	b, _ := json.Marshal(report)
	if len(report.Feedback) != 2 || len(report.Entries) != 1 || report.Feedback[1].CallID != call || report.Entries[0].CallID != call || strings.Contains(string(b), "PRIVATE") || !report.TextIsUntrusted {
		t.Fatal(string(b))
	}
	if err = s.ConfigureReports(false, true, false); err != nil {
		t.Fatal(err)
	}
	if r := s.UsageReport(); len(r.Entries) != 0 || len(r.Feedback) != 2 || r.Feedback[1].CallID != "" {
		t.Fatal(r)
	}
	if v := invoke(6, linked...); v["error"].(map[string]any)["code"] != "call_unavailable" {
		t.Fatal(v)
	}
}
func TestFeedbackHelpOffline(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		var out, diag bytes.Buffer
		if runCLI(t.Context(), []string{"--state-dir", t.TempDir(), "feedback", "--help", "--lang", lang}, nil, &out, &diag) != 0 || !strings.Contains(out.String(), "--problem") || strings.Contains(out.String(), "本机") != (lang == "zh") {
			t.Fatal(lang, out.String(), diag.String())
		}
	}
}
