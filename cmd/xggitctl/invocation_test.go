package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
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
	// The event is judged before it is sent, because delivery may drop it.
	recorded := func(args ...string) automation.UsageEvent {
		t.Helper()
		u := beginUsage(parseInvocation(append([]string{"--state-dir", dir}, args...)), io.Discard)
		if u == nil || u.endpoint.UsageEpoch == "" {
			t.Fatal("call is not recorded", args)
		}
		return u.event
	}
	for _, literal := range []string{"", "--help", "-h", "--context", "--json", "--all", "--if-view", "--"} {
		args := []string{"ui", "find", "set", "--query", literal}
		out, _ := run(0, args...)
		if len(requests) != 1 || !strings.Contains(out, "matchCount") {
			t.Fatalf("literal %q did not reach the search: %s", literal, out)
		}
		req := <-requests
		v, err := automation.DecodeUIRequest(req)
		if err != nil || req.Method != "cli.ui.find" || v.Find == nil || v.Find.Query == nil || *v.Find.Query != literal {
			t.Fatalf("wrong request for %q: %+v %v", literal, v, err)
		}
		if event := recorded(args...); event.JSON || event.All || event.Guarded {
			t.Fatalf("literal %q was recorded as an option: %+v", literal, event)
		}
	}
	args := []string{"file", "--json", "read", "--", "--context", "--json", "-h"}
	out, _ := run(0, args...)
	if !json.Valid([]byte(out)) || len(requests) != 1 {
		t.Fatalf("file operands did not reach the reader: %s", out)
	}
	req := <-requests
	obj, _, e := automation.DecodeObject(req.Arguments)
	if e != nil || !reflect.DeepEqual(obj.Paths, []string{"--context", "--json", "-h"}) {
		t.Fatalf("wrong file operands: %+v %v", obj, e)
	}
	if event := recorded(args...); !event.JSON {
		t.Fatal("actual JSON option was not recorded", event)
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
