package gitread

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Explicit disposable remote fixture; never mutate a user's business repository.
func TestRealSSHRepositoryObservation(t *testing.T) {
	host, dir := os.Getenv("XGGIT_SSH_TEST_HOST"), os.Getenv("XGGIT_AUTO_CHECK_FIXTURE")
	if host == "" || !strings.HasPrefix(dir, "/tmp/xggit-auto-check-") {
		t.Skip("disposable SSH auto-check fixture not configured")
	}
	remote := func(script string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=10", host, script).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
	}
	for _, adapter := range []string{"ssh-native", "ssh-helper"} {
		t.Run(adapter, func(t *testing.T) {
			factory := NewBindingFactory(nil)
			defer factory.Close()
			cfg := SSHConfig{Host: host, Adapter: adapter}
			b, err := factory.Bind(Executor{SSH: cfg})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(WithBinding(context.Background(), b), 60*time.Second)
			defer cancel()
			r, err := Open(ctx, cfg.Location(dir))
			if err != nil {
				t.Fatal(err)
			}
			before, err := r.Observe(ctx, true, "current.txt")
			if err != nil {
				t.Fatal(err)
			}
			code := "import os; p=" + pythonQuote(dir+"/current.txt") + "; s=os.stat(p); x=open(p,'rb').read(); open(p,'wb').write(b'next\\n' if x!=b'next\\n' else b'edit\\n'); os.utime(p,ns=(s.st_atime_ns,s.st_mtime_ns))"
			remote("python3 -c " + shellQuote(code))
			after, err := r.Observe(ctx, true, "current.txt")
			if err != nil || before.Worktree == after.Worktree || before.References != after.References {
				t.Fatal("remote equal-size edit missed", err)
			}
			branch := "observe-" + adapter
			remote("git -C " + shellQuote(dir) + " branch -f " + shellQuote(branch) + " HEAD")
			changed, err := r.Observe(ctx, true, "current.txt")
			if err != nil || after.References == changed.References {
				t.Fatal("remote ref change missed", err)
			}
			remote("git -C " + shellQuote(dir) + " branch -D " + shellQuote(branch))
			canceled, stop := context.WithCancel(ctx)
			stop()
			if _, err := r.Observe(canceled, true, "current.txt"); err == nil {
				t.Fatal("canceled read published")
			}
			if _, err := r.Observe(ctx, true, "current.txt"); err != nil {
				t.Fatal("connection recovery", err)
			}
		})
	}
}
func pythonQuote(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, "\\", "\\\\"), "'", "\\'") + "'"
}
