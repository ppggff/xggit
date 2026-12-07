package gitread

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func directRegistrationWindowScenario(phase string) (string, []string) {
	// Deliver TERM at the exact scheduling boundary, before the production PID
	// assignment. A tracked-PID-only cleanup misses these children and waits30s.
	interrupt := "pending=$!\nprintf 'owned-pid:%s\\nowned-temp:%s\\n' \"$pending\" \"$tmp\"\nkill -TERM \"$$\"\n"
	script := directGitScript
	args := []string{"/bin/sleep", "30"}
	switch phase {
	case "input":
		script = strings.Replace(script, `head -c "$size" <&3 > "$input" &`, `sleep 30 &`, 1)
		script = strings.Replace(script, "inputpid=$!", interrupt+"inputpid=$!", 1)
	case "git":
		script = strings.Replace(script, "gitpid=$!", interrupt+"gitpid=$!", 1)
	}
	return script, args
}

func TestDirectSupervisorCancelBetweenLaunchAndRegistration(t *testing.T) {
	for _, phase := range []string{"input", "git"} {
		t.Run(phase, func(t *testing.T) {
			b := directFixtureBinding(t)
			script, args := directRegistrationWindowScenario(phase)
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			cmd := sshDirectScriptCommand(ctx, b.executor.SSH, script, args)
			cmd.Stdin = strings.NewReader("content\n")
			cmd.Stderr = io.Discard
			start := time.Now()
			raw, err := cmd.Output()
			if code, ok := exitStatus(err); !ok || code != 124 || time.Since(start) > 2*time.Second {
				t.Fatal("unregistered child delayed cancellation", err, time.Since(start), string(raw))
			}
			var pidText, temporary string
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "owned-pid:") {
					pidText = strings.TrimPrefix(line, "owned-pid:")
				}
				if strings.HasPrefix(line, "owned-temp:") {
					temporary = strings.TrimPrefix(line, "owned-temp:")
				}
			}
			pid, err := strconv.Atoi(pidText)
			if err != nil || pid <= 1 || !strings.HasPrefix(temporary, "/tmp/xggit-direct-input.") {
				t.Fatal("missing controlled resource identity", string(raw))
			}
			if _, err := os.Lstat(temporary); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unregistered job left temporary directory", temporary, err)
			}
			process, _ := os.FindProcess(pid)
			if err := process.Signal(syscall.Signal(0)); err == nil {
				t.Fatal("unregistered process survived", pid)
			} else if errors.Is(err, os.ErrPermission) {
				t.Skip("sandbox prevents owned PID observation")
			}
		})
	}
}

func TestDirectSupervisorReapsDescendantsAfterLeaderExit(t *testing.T) {
	b := directFixtureBinding(t)
	program := filepath.Join(t.TempDir(), "short-lived git")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nsleep 30 &\nchild=$!\nprintf '%s\\n' \"$child\"\nexit 7\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := b.executor.SSH
	cfg.Git = program
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := sshDirectCommand(ctx, cfg, nil)
	cmd.Stderr = io.Discard
	raw, err := cmd.Output()
	if code, ok := exitStatus(err); !ok || code != 7 {
		t.Fatal("leader exit changed", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 {
		t.Fatal("no owned descendant PID", string(raw))
	}
	process, _ := os.FindProcess(pid)
	if err := process.Signal(syscall.Signal(0)); err == nil {
		t.Fatal("completed leader left its descendant", pid)
	} else if errors.Is(err, os.ErrPermission) {
		t.Skip("sandbox prevents owned PID observation")
	}
}
