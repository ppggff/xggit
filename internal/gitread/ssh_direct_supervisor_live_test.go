package gitread

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRealDirectSSHRegistrationWindowCleanup(t *testing.T) {
	host := os.Getenv("XGGIT_SSH_TEST_HOST")
	if host == "" {
		t.Skip("opt-in real SSH owned registration-window fixture")
	}
	transport, err := NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	cfg, err := transport.Bind(SSHConfig{Host: host, Python: "/must/not/run/python"})
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"input", "git"} {
		t.Run(phase, func(t *testing.T) {
			script, args := directRegistrationWindowScenario(phase)
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			cmd := sshDirectScriptCommand(ctx, cfg, script, args)
			cmd.Stdin = strings.NewReader("content\n")
			cmd.Stderr = io.Discard
			start := time.Now()
			raw, err := cmd.Output()
			if code, ok := exitStatus(err); !ok || code != 124 || time.Since(start) > 4*time.Second {
				t.Fatal("unregistered remote job delayed cleanup", err, time.Since(start))
			}
			var pid, directory string
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "owned-pid:") {
					pid = strings.TrimPrefix(line, "owned-pid:")
				}
				if strings.HasPrefix(line, "owned-temp:") {
					directory = strings.TrimPrefix(line, "owned-temp:")
				}
			}
			if !strings.HasPrefix(directory, "/tmp/xggit-direct-input.") || pid == "" || strings.Trim(pid, "0123456789") != "" {
				t.Fatal("invalid controlled resource identity", string(raw))
			}
			check := "[ ! -e " + shellQuote(directory) + " ] && ! /bin/kill -0 " + shellQuote(pid) + " 2>/dev/null"
			inspect := sshRemoteCommand(ctx, cfg, check)
			inspect.sshContext = nil
			inspect.Stdin = strings.NewReader("")
			if err := inspect.Run(); err != nil {
				t.Fatal("unregistered remote job or directory survived", err)
			}
			t.Log("forced pre-registration TERM: owned job and temp directory are gone")
		})
	}
}
