package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

func TestCLIContextRegistrationRestartMismatchAndRevocation(t *testing.T) {
	t.Setenv("XGGITCTL_CONTEXT_DIR", filepath.Join(t.TempDir(), "contexts"))
	dir, other := t.TempDir(), t.TempDir()
	ctx := context.Background()
	store, err := collaboration.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	key := strings.Repeat("a", 64)
	state := store.Snapshot()
	state.Grants["client"] = collaboration.Grant{ID: "client", Hash: collaboration.Hash(key), CLIAccess: collaboration.CLIRead}
	if err := store.Commit(state.Revision, state); err != nil {
		t.Fatal(err)
	}
	instance, _ := store.PublicIdentity()
	const otherInstance = "aaaa0000-0000-4000-8000-000000000001"
	var loseResponse atomic.Bool
	loseResponse.Store(true)
	start := func(run string) *automation.Server {
		t.Helper()
		s, err := automation.StartCLI(dir, instance, run, func(_ context.Context, req automation.Request) automation.Response {
			if req.Method == "cli.ai.register" {
				a, err := store.RegisterCLIAuthor(req.Grant, req.AuthorHash, req.Name)
				if err != nil {
					return automation.Response{Error: &automation.Error{Code: "permission_denied"}}
				}
				if loseResponse.Swap(false) {
					return automation.Response{Error: &automation.Error{Code: "execution_failed"}}
				}
				payload, _ := json.Marshal(a)
				return automation.Response{Data: payload}
			}
			_, author, err := store.AuthenticateCLI(req.Grant, req.Author)
			if err != nil && req.Grant != "" {
				return automation.Response{Error: &automation.Error{Code: "permission_denied"}}
			}
			payload, _ := json.Marshal(map[string]any{"instanceId": instance, "runId": run, "author": author})
			return automation.Response{Data: payload}
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s
	}
	s := start("run-before")
	otherServer, err := automation.StartCLI(other, otherInstance, "unrelated", func(_ context.Context, _ automation.Request) automation.Response {
		t.Error("wrong instance received request")
		return automation.Response{}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer otherServer.Close()
	invoke := func(want int, input string, args ...string) string {
		t.Helper()
		var out, diagnostic bytes.Buffer
		if got := run(ctx, append(args, "--json"), strings.NewReader(input), &out, &diagnostic); got != want {
			t.Fatalf("%q exited %d, want %d: %s", args, got, want, diagnostic.String())
		}
		if strings.Contains(out.String(), key) || strings.Contains(diagnostic.String(), key) {
			t.Fatal("client credential leaked")
		}
		if want != 0 {
			return diagnostic.String()
		}
		return out.String()
	}
	for _, name := range []string{"first", "second"} {
		invoke(0, key, "--instance", instance, "--state-dir", dir, "context", "add", name)
	}
	invoke(6, "", "--context", "first", "ai", "register")
	invoke(0, "", "--context", "first", "ai", "register")
	invoke(0, "", "--context", "second", "ai", "register", "--name", "Second")
	if len(store.Snapshot().Authors) != 2 {
		t.Fatal("registration retry created extra authors")
	}
	type status struct {
		RunID  string
		Author collaboration.CLIAuthorIdentity
	}
	statusOf := func(name string) status {
		t.Helper()
		var v status
		if err := json.Unmarshal([]byte(invoke(0, "", "--context", name, "status")), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	first, second := statusOf("first"), statusOf("second")
	if first.Author.Number == 0 || second.Author.Number == 0 || first.Author.Number == second.Author.Number || first.Author.ID == second.Author.ID {
		t.Fatal(first, second)
	}
	if mismatch := invoke(3, "", "--instance", instance, "--state-dir", other, "status"); !strings.Contains(mismatch, "instance_mismatch") {
		t.Fatal(mismatch)
	}
	s.Close()
	if stopped := invoke(3, "", "--context", "first", "status"); !strings.Contains(stopped, "app_unavailable") {
		t.Fatal(stopped)
	}
	store.Close()
	store, err = collaboration.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s = start("run-after")
	for name, before := range map[string]status{"first": first, "second": second} {
		after := statusOf(name)
		if after.RunID == before.RunID || after.Author != before.Author {
			t.Fatal(before, after)
		}
	}
	state = store.Snapshot()
	delete(state.Grants, "client")
	if err := store.Commit(state.Revision, state); err != nil {
		t.Fatal(err)
	}
	if revoked := invoke(4, "", "--context", "first", "status"); !strings.Contains(revoked, "permission_denied") {
		t.Fatal(revoked)
	}
	s.Close()
	legacy, err := automation.Start(dir, func(_ context.Context, _ automation.Request) automation.Response { return automation.Response{} })
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	if mismatch := invoke(3, "", "--context", "second", "status"); !strings.Contains(mismatch, "version_mismatch") {
		t.Fatal(mismatch)
	}
}

func TestCLIUIOperationExitStatus(t *testing.T) {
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
				args := append([]string{"--context", "review", "--json"}, command...)
				if tc.wait {
					args = append(args, "--wait")
				}
				var out, diagnostic bytes.Buffer
				if exit := run(context.Background(), args, strings.NewReader(""), &out, &diagnostic); exit != tc.exit {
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
