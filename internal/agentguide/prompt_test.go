package agentguide

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Exercise the literal blocks sent to the AI, including argument boundaries in
// both shells. Substitute only the transport so this test never calls a host.
func TestHandoffShells(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX command blocks")
	}
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	exe := write("Reviewer's $HOME & CLI", `
[ "$1" = --state-dir ] && [ "$2" = "$EXPECTED_DIR" ] &&
[ "$3" = --instance ] && [ "$4" = test-id ] || exit 4
shift 4
printf '%s\n' "$*"
if [ "$1" = status ] && [ "$FAIL_STATUS" = yes ]; then exit 3; fi
`)
	write("ssh", `
[ "$#" = 5 ] && [ "$1" = -T ] && [ "$2" = -- ] && [ "$3" = my-desktop ] &&
[ "$4" = sh ] && [ "$5" = -s ] || exit 5
echo connected
exec /bin/sh -s
`)
	state := filepath.Join(dir, "User's State $(exit 7) & #1")
	run := func(script, host, fail string) (string, error) {
		cmd := exec.Command("/bin/sh", "-c", script)
		cmd.Env = []string{"PATH=" + dir + ":/bin:/usr/bin", "EXPECTED_DIR=" + state, "XGGIT_SSH=" + host, "FAIL_STATUS=" + fail}
		out, err := cmd.Output()
		return string(out), err
	}
	for _, lang := range []string{"zh", "en"} {
		text := handoff(Command(exe, state, "test-id"), "my-mac.local", lang, false)
		header, rest, ok := strings.Cut(text, "\n\n")
		if !ok || !strings.Contains(header, "my-mac.local") || strings.Count(text, "--instance") != 1 {
			t.Fatal(text)
		}
		local, _, _ := strings.Cut(rest, "\n\n")
		local += "\n"
		_, body, _ := strings.Cut(local, "\n")
		offset := strings.Index(header, "ssh -T --")
		if offset < 0 {
			t.Fatal(text)
		}
		remote := header[offset:] + "\n" + body
		for _, tc := range []struct{ script, prefix string }{{local, ""}, {remote, "connected\n"}} {
			got, err := run(tc.script, "my-desktop", "")
			if err != nil || got != tc.prefix+"guide --lang "+lang+"\nstatus --brief --json\nui state --json\n" {
				t.Fatal(err, got, tc.script)
			}
			got, err = run(tc.script, "my-desktop", "yes")
			if err == nil || got != tc.prefix+"guide --lang "+lang+"\nstatus --brief --json\n" {
				t.Fatal("continued after failed status", err, got)
			}
		}
		if out, err := run(remote, "", ""); err == nil || out != "" {
			t.Fatal("missing destination was used", out, err)
		}
	}
}
func TestHandoffHostAndPlatform(t *testing.T) {
	for _, lang := range []string{"en", "zh"} {
		text := handoff("pinned", "bad\ncommand", lang, false)
		if strings.Contains(text, "bad\ncommand") || !strings.Contains(text, "guide --lang "+lang) {
			t.Fatal(text)
		}
		windows := handoff("& 'C:\\Program Files\\xggitctl.exe'", "desktop", lang, true)
		if !strings.Contains(windows, "PowerShell") || strings.Contains(windows, "sh -s") || strings.Count(windows, "xggitctl.exe") != 1 || !strings.Contains(windows, "guide --lang "+lang) {
			t.Fatal(windows)
		}
	}
}
