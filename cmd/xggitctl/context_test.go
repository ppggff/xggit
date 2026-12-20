package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/automation"
)

func TestCLIDiscoveryRestartAndLegacyRejection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XGGIT_STATE_DIR", dir)
	const id = "aaaa0000-0000-4000-8000-000000000001"
	const other = "aaaa0000-0000-4000-8000-000000000002"
	call := func(want int, contains string, args ...string) {
		t.Helper()
		var out, diag bytes.Buffer
		code := runCLI(context.Background(), append(args, "--json"), strings.NewReader(""), &out, &diag)
		if code != want || !strings.Contains(out.String()+diag.String(), contains) {
			t.Fatalf("args=%v exit=%d %s%s", args, code, &out, &diag)
		}
	}
	call(3, "app_unavailable", "status")
	for _, run := range []string{"first-run", "second-run"} {
		server, err := automation.StartCLI(dir, id, run, func(_ context.Context, r automation.Request) automation.Response {
			if !r.Local || r.Grant != "" || r.Author != "" || r.Run != run || r.Instance != id || r.Method != "cli.object" {
				t.Error("unexpected registration or stale connection")
			}
			b, _ := json.Marshal(map[string]string{"run": run})
			return automation.Response{Data: b, Ready: true}
		})
		if err != nil {
			t.Fatal(err)
		}
		call(0, run, "status")
		call(0, run, "--instance", id, "status")
		call(3, "instance_mismatch", "--instance", other, "status")
		call(2, "context_removed", "--context", "review", "status")
		call(2, "removed", "ai", "register")
		call(2, "removed", "context", "add", "review")
		server.Close()
		call(3, "app_unavailable", "status")
	}
	legacy, err := automation.Start(dir, func(context.Context, automation.Request) automation.Response {
		t.Error("old service invoked")
		return automation.Response{}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	call(3, "version_mismatch", "--instance", id, "status")
}

func TestCLIUIOperationExitStatus(t *testing.T) {
	dir := t.TempDir()
	const instance = "aaaa0000-0000-4000-8000-000000000001"
	t.Setenv("XGGIT_STATE_DIR", dir)
	for _, tc := range []struct {
		status      string
		ready, wait bool
		exit        int
		code        string
	}{
		{"running", false, true, 7, "wait_timeout"}, {"failed", true, true, 6, "execution_failed"},
		{"canceled", true, false, 6, "execution_failed"}, {"arrived", true, true, 0, ""}, {"accepted", false, false, 0, ""},
	} {
		t.Run(tc.status, func(t *testing.T) {
			server, err := automation.StartCLI(dir, instance, "test-run", func(context.Context, automation.Request) automation.Response {
				data, _ := json.Marshal(map[string]string{"status": tc.status, "operationId": "op-123"})
				return automation.Response{Data: data, Ready: tc.ready}
			})
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			for _, command := range [][]string{{"ui", "result", "op-123"}, {"ui", "show", "example", "--if-view", strings.Repeat("a", 64)}} {
				args := append([]string{"--json"}, command...)
				if tc.wait {
					args = append(args, "--wait")
				}
				var out, diagnostic bytes.Buffer
				if exit := runTyped(context.Background(), parseInvocation(args), strings.NewReader(""), &out, &diagnostic); exit != tc.exit {
					t.Fatalf("exit %d stdout=%s stderr=%s", exit, &out, &diagnostic)
				}
				if tc.exit == 0 {
					if diagnostic.Len() != 0 || !strings.Contains(out.String(), tc.status) {
						t.Fatalf("unexpected output %s %s", &out, &diagnostic)
					}
					continue
				}
				var got struct {
					OperationID, OperationStatus string
					Error                        automation.Error
				}
				if json.Unmarshal(diagnostic.Bytes(), &got) != nil || got.OperationID != "op-123" || got.OperationStatus != tc.status || got.Error.Code != tc.code || out.Len() != 0 {
					t.Fatalf("unexpected diagnostic %s", &diagnostic)
				}
			}
		})
	}
}
