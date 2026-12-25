package app

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/connections"
	"xggit/internal/repocatalog"
)

func TestSharedProfileRealSSHCompletedPrefixCancellationAndRetry(t *testing.T) {
	file := os.Getenv("XGGIT_APP_SSH_FIXTURE")
	if file == "" {
		t.Skip("opt-in owned SSH shared-profile fixture")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var f appSSHRecoveryFixture
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.Root, "/tmp/xggit-k5b.") || f.Repo != f.Root+"/repository" || f.Git != f.Root+"/controlled-git" || f.Host == "" {
		t.Fatal("not an owned shared-profile fixture")
	}
	root := sshRecoveryShellQuote(f.Root)
	if strings.TrimSpace(f.remote(t, "cat "+root+"/owner")) != "xggit-owned-k5b" {
		t.Fatal("fixture ownership missing")
	}
	dir := strings.TrimSpace(f.remote(t, "set -eu\ntest \"$(cat "+root+"/owner)\" = xggit-owned-k5b\nmktemp -d "+sshRecoveryShellQuote(f.Root+"/profiles.XXXXXXXX")))
	if !strings.HasPrefix(dir, f.Root+"/profiles.") || strings.ContainsAny(dir, "\r\n") {
		t.Fatal("invalid private profile fixture directory")
	}
	owned := sshRecoveryShellQuote(dir)
	defer f.remote(t, "test \"$(cat "+root+"/owner)\" = xggit-owned-k5b && rm -rf -- "+owned)
	script := "#!/bin/sh\nroot=$(dirname \"$0\")\nn=$(cat \"$root/count\" 2>/dev/null || printf 0)\nn=$((n+1))\nprintf '%s\\n' \"$n\" > \"$root/count\"\nmode=$(cat \"$root/mode\")\nif [ \"$n\" -ge 2 ]; then\n case $mode in fail-second) printf '%s\\n' 'owned second verification failed' >&2;exit 7;; slow-second) printf '%s\\n' \"$$\" >> \"$root/ready\";exec /bin/sleep 30;; esac\nfi\nexec /usr/bin/git \"$@\"\n"
	f.remote(t, "set -eu\nprintf '%s' "+sshRecoveryShellQuote(script)+" > "+owned+"/git\nchmod 700 "+owned+"/git\nprintf normal > "+owned+"/mode\nprintf 0 > "+owned+"/count")
	mode := func(m string) {
		f.remote(t, "set -eu\ntest \"$(cat "+root+"/owner)\" = xggit-owned-k5b\nprintf '%s' "+sshRecoveryShellQuote(m)+" > "+owned+"/mode\nprintf 0 > "+owned+"/count\nrm -f "+owned+"/ready")
	}
	fingerprint := func() string {
		return f.remote(t, "cd "+sshRecoveryShellQuote(f.Repo)+" && find . -type f -exec shasum -a 256 {} \\; | LC_ALL=C sort")
	}
	beforeGit := fingerprint()
	defer func() {
		if fingerprint() != beforeGit {
			t.Error("shared profile validation changed existing remote Git data")
		}
	}()
	a, q, wait := sharedProfileFixture(t)
	t.Cleanup(func() {
		a.cancelUICommands()
		if a.bindingFactory != nil {
			a.bindingFactory.Close()
		}
	})
	sessionKey := func() string {
		data, err := a.workspaceSnapshot()
		if err != nil {
			t.Fatal(err)
		}
		var state workspaceState
		if err = json.Unmarshal(data, &state); err != nil {
			t.Fatal(err)
		}
		return cmdkernel.Key(state.Sessions)
	}
	originalSessions := sessionKey()
	run := func(id string, args map[string]any) cmdexec.Result {
		raw, _ := json.Marshal(args)
		r := a.ExecuteUICommand(a.pageCommandRequest(id, string(raw)))
		return wait(r.RequestID)
	}
	r := run("connection.configure", map[string]any{"host": f.Host, "name": "owned first connection"})
	if r.Status != "completed" || len(presentationFacts(r, "connection.probed")) != 1 || len(presentationFacts(r, "connection.configured")) != 1 {
		t.Fatal("real connection save lacked verification/persistence", r.Status, r.Error)
	}
	first := connections.ProfileFact.In(*r.Target).ID
	r = run("connection.configure", map[string]any{"host": f.Host, "name": "owned second connection"})
	if r.Status != "completed" {
		t.Fatal("second connection", r.Status, r.Error)
	}
	second := connections.ProfileFact.In(*r.Target).ID
	revision := a.catalog.Store().Snapshot().Revision
	r = run("connection.probe", map[string]any{"target": first})
	if r.Status != "completed" || len(presentationFacts(r, "connection.probed")) != 1 || a.catalog.Store().Snapshot().Revision != revision {
		t.Fatal("read-only probe saved connection", r.Status, r.Error)
	}
	r = run("execution.configure", map[string]any{"name": "owned remote execution", "kind": "ssh-git", "adapter": "ssh-native", "connection": first, "git": dir + "/git"})
	if r.Status != "completed" {
		t.Fatal("initial execution verification", r.Status, r.Error)
	}
	execution := connections.ProfileFact.In(*r.Target).ID
	// Provisional catalog sources are data fixtures for reference enumeration.
	// Both verification tasks below use real OpenSSH and the owned remote Git
	// wrapper; this test does not claim repository-source reading acceptance.
	if err = a.catalog.Store().Update(a.catalog.Store().Snapshot().Revision, nil, func(c *repocatalog.Catalog) error {
		for i, id := range []string{first, second} {
			entry := "profile-reference-" + strconv.Itoa(i)
			source := entry + "-source"
			c.Entries[entry] = repocatalog.Entry{ID: entry, DefaultSourceID: source, Sources: map[string]repocatalog.Source{source: {ID: source, Kind: repocatalog.SSHGit, SSH: &repocatalog.SSHLocation{ConnectionID: id, Path: f.Repo}, ExecutionID: execution}}}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	baseline := cmdkernel.Key(a.catalog.Store().Snapshot())
	args := map[string]any{"target": execution, "name": "candidate after all probes"}
	mode("fail-second")
	r = run("execution.configure", args)
	if r.Status != "failed" || len(presentationFacts(r, "execution.probed")) != 1 || len(presentationFacts(r, "execution.configured")) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != baseline || len(r.Tasks) != 2 || r.Tasks[0].Status != "ok" || r.Tasks[1].Status != "exit" {
		t.Fatalf("second SSH failure status=%s error=%v probes=%d saved=%d sameCatalog=%t tasks=%d", r.Status, r.Error, len(presentationFacts(r, "execution.probed")), len(presentationFacts(r, "execution.configured")), cmdkernel.Key(a.catalog.Store().Snapshot()) == baseline, len(r.Tasks))
	}
	firstFact := connections.ProfileFact.In(presentationFacts(r, "execution.probed")[0].After)
	if firstFact.Completed != 1 || firstFact.Total != 2 || firstFact.ConnectionID == "" || firstFact.Version == "" {
		t.Fatal("real prefix missing target/progress")
	}

	foundPartial := false
	for _, record := range a.actions.Snapshot() {
		if record.Command != nil && record.Command.RequestID == r.RequestID {
			foundPartial = true
			if record.Status != "partial" || record.Receipts == nil || len(record.Receipts.Items) != 1 || len(record.Receipts.Items[0].Effects) != 1 || record.Receipts.Items[0].Effects[0].Kind != "execution.probed" {
				t.Fatal("second-step failure record lost its real completed prefix", record.Status)
			}
		}
	}
	if !foundPartial {
		t.Fatal("missing partially completed root record")
	}
	mode("slow-second")
	encoded, _ := json.Marshal(args)
	r = a.ExecuteUICommand(a.pageCommandRequest("execution.configure", string(encoded)))
	deadline := time.Now().Add(12 * time.Second)
	var pids []string
	for time.Now().Before(deadline) {
		pids = strings.Fields(f.remote(t, "cat "+owned+"/ready 2>/dev/null || :"))
		if len(pids) > 0 {
			break
		}
		select {
		case fn := <-q:
			fn()
		default:
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(pids) == 0 {
		t.Fatal("second real verification did not start")
	}
	id := r.RequestID
	inFlight, _ := a.UICommandResult(id)
	if len(presentationFacts(inFlight, "execution.probed")) != 1 || len(inFlight.Tasks) != 2 {
		t.Fatal("first SSH result not published before second task")
	}
	cancel := a.jobCancelRequest(a.catalog.Slot())
	if cancel == nil {
		t.Fatal("missing formal task.cancel")
	}
	if canceled := a.ExecuteUICommand(*cancel); canceled.Status != "completed" {
		t.Fatal("formal cancellation failed", canceled.Status)
	}
	r = wait(id)
	// Deliver the canceled worker's callback after the cancellation settled.
	receiveProfileCallback(t, q)()
	again, _ := a.UICommandResult(id)
	if r.Status != "canceled" || again.Status != "canceled" || len(presentationFacts(again, "execution.probed")) != 1 || len(presentationFacts(again, "execution.configured")) != 0 || cmdkernel.Key(a.catalog.Store().Snapshot()) != baseline || again.Tasks[0].Status != "ok" || again.Tasks[1].Status != "canceled" {
		t.Fatal("cancellation lost prefix or late callback saved configuration", again.Status, again.Error)
	}
	foundRecord := false
	for _, record := range a.actions.Snapshot() {
		if record.Command != nil && record.Command.RequestID == id {
			foundRecord = true
			if record.Status != "canceled" {
				t.Fatal("partial cancellation recorded as success", record.Status)
			}
		}
	}
	if !foundRecord {
		t.Fatal("missing root operation record")
	}
	for _, pid := range pids {
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatal("invalid owned PID")
		}
		if strings.TrimSpace(f.remote(t, "if /bin/kill -0 "+pid+" 2>/dev/null;then printf alive;fi")) != "" {
			t.Fatal("canceled SSH verification left owned process")
		}
	}
	mode("normal")
	r = run("execution.configure", args)
	if r.Status != "completed" || len(presentationFacts(r, "execution.probed")) != 2 || len(presentationFacts(r, "execution.configured")) != 1 || connections.ProfileFact.In(*r.Target).Total != 2 || a.catalog.Store().Snapshot().Executions[execution].Name != args["name"] {
		t.Fatal("explicit multi-target retry failed", r.Status, r.Error)
	}
	if sessionKey() != originalSessions {
		t.Fatal("profile commands replaced repository/page reading")
	}
	t.Log("real OpenSSH connection configure/probe, two-target execution prefix/failure/cancel/late callback/retry, actual records, owned PID release and unchanged existing Git data verified; source records are provisional enumeration fixtures")
}
