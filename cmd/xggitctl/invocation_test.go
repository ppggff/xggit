package main

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/automation"
)

func TestCLISeparatesOptionsFromLiteralOperands(t *testing.T) {
	dir := t.TempDir()
	requests := make(chan automation.Request, 1)
	server, err := automation.StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", "test-run", func(_ context.Context, r automation.Request) automation.Response {
		requests <- r
		return automation.Response{Ready: true, Data: json.RawMessage(`{"matchCount":7}`)}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err = server.SetUsageRecording(true); err != nil {
		t.Fatal(err)
	}
	run := func(want int, args ...string) (string, string) {
		t.Helper()
		var out, diag bytes.Buffer
		argv := append([]string{"--state-dir", dir}, args...)
		if exit := runCLI(t.Context(), argv, nil, &out, &diag); exit != want {
			t.Fatalf("%v: exit %d want %d, %s", args, exit, want, &diag)
		}
		return out.String(), diag.String()
	}
	for i, literal := range []string{"", "--help", "-h", "--context", "--json", "--all", "--if-view", "--"} {
		out, _ := run(0, "ui", "find", "set", "--query", literal)
		if len(requests) != 1 || !strings.Contains(out, "matchCount") {
			t.Fatalf("literal %q did not reach the search: %s", literal, out)
		}
		req := <-requests
		v, err := automation.DecodeUIRequest(req)
		if err != nil || req.Method != "cli.ui.find" || v.Find == nil || v.Find.Query == nil || *v.Find.Query != literal {
			t.Fatalf("wrong request for %q: %+v %v", literal, v, err)
		}
		events := server.UsageReport().Entries
		if len(events) != i+1 || events[i].JSON || events[i].All || events[i].Guarded {
			t.Fatalf("literal %q was recorded as an option: %+v", literal, events)
		}
	}
	out, _ := run(0, "file", "--json", "read", "--", "--context", "--json", "-h")
	if !json.Valid([]byte(out)) || len(requests) != 1 {
		t.Fatalf("file operands did not reach the reader: %s", out)
	}
	req := <-requests
	obj, _, e := automation.DecodeObject(req.Arguments)
	if e != nil || !reflect.DeepEqual(obj.Paths, []string{"--context", "--json", "-h"}) {
		t.Fatalf("wrong file operands: %+v %v", obj, e)
	}
	if events := server.UsageReport().Entries; len(events) != 9 || !events[8].JSON {
		t.Fatal("actual JSON option was not recorded", events)
	}
	_, diag := run(2, "--context", "old", "status", "--json")
	if !json.Valid([]byte(diag)) || !strings.Contains(diag, "context_removed") || len(requests) != 0 {
		t.Fatal("removed option reached the transport", diag)
	}
	out, _ = run(0, "--help", "--lang", "en")
	if len(requests) != 0 || !strings.Contains(out, "history latest") {
		t.Fatal("actual help did not remain offline")
	}
}
