package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Each real-SSH test gets a fresh wrapper/mode/PID directory. Never change the
// shared fixture's executable, mode, repository, profiles or authentication.
func ownedCatalogReadSSHFixture(t *testing.T, label string) (appSSHRecoveryFixture, string) {
	t.Helper()
	file := os.Getenv("XGGIT_APP_SSH_FIXTURE")
	if file == "" {
		t.Skip("opt-in owned SSH catalog read fixture")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var f appSSHRecoveryFixture
	if err = json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(f.Root, "/tmp/xggit-k5b.") || f.Repo != f.Root+"/repository" || f.Host == "" || label != "close" && label != "activate" && label != "write" && label != "source" && label != "undo" && label != "sidebar" && label != "completion-worktree" && label != "logs" && label != "command-ui" && label != "picker-ui" && label != "history-ui" && label != "filetree-ui" && label != "filebody-ui" && label != "blame-ui" && label != "search-ui" && label != "page-ui" && label != "detail-ui" && label != "shell-ui" && label != "keyboard-ui" && label != "working-comments" {
		t.Fatal("not an owned catalog fixture")
	}
	root := sshRecoveryShellQuote(f.Root)
	if strings.TrimSpace(f.remote(t, "cat "+root+"/owner")) != "xggit-owned-k5b" {
		t.Fatal("missing fixture owner")
	}
	dir := strings.TrimSpace(f.remote(t, "set -eu\ntest \"$(cat "+root+"/owner)\" = xggit-owned-k5b\nmktemp -d "+sshRecoveryShellQuote(f.Root+"/"+label+".XXXXXXXX")))
	if !strings.HasPrefix(dir, f.Root+"/"+label+".") || strings.ContainsAny(dir, "\r\n") {
		t.Fatal("invalid owned read directory")
	}
	owned := sshRecoveryShellQuote(dir)
	t.Cleanup(func() { f.remote(t, "test \"$(cat "+root+"/owner)\" = xggit-owned-k5b && rm -rf -- "+owned) })
	wrapper := "#!/bin/sh\nroot=$(dirname \"$0\")\ncase \"$(cat \"$root/mode\")\" in\nslow) printf '%s\\n' \"$$\" >> \"$root/ready\";exec /bin/sleep 30;;\nfail) printf 'owned catalog Git failure\\n' >&2;exit 7;;\nesac\nexec /usr/bin/git \"$@\"\n"
	f.remote(t, "set -eu\nprintf '%s' "+sshRecoveryShellQuote(wrapper)+" > "+owned+"/git\nchmod 700 "+owned+"/git\nprintf normal > "+owned+"/mode")
	fingerprint := func() string {
		return f.remote(t, "cd "+sshRecoveryShellQuote(f.Repo)+" && find . -type f -exec shasum -a 256 {} \\; | LC_ALL=C sort")
	}
	before := fingerprint()
	t.Cleanup(func() {
		if fingerprint() != before {
			t.Error("catalog read changed original remote Git data")
		}
	})
	return f, dir
}
