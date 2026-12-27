//go:build !windows

package gitread

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stalledWriter stands in for an application that stops running for a moment
// right after Git has exited.
type stalledWriter struct {
	data    bytes.Buffer
	stalled bool
}

func (w *stalledWriter) Write(p []byte) (int, error) {
	if !w.stalled {
		w.stalled = true
		time.Sleep(3 * cancelGrace / 2)
	}
	return w.data.Write(p)
}

// readCommands runs the same script as local Git and as the SSH client.
func readCommands(t *testing.T, script string) map[string]func(context.Context) *readCommand {
	t.Helper()
	work := t.TempDir()
	program := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return map[string]func(context.Context) *readCommand{
		"local": func(ctx context.Context) *readCommand {
			return command(WithExecutor(ctx, Executor{Executable: program, Path: program}), work, "version")
		},
		"ssh": func(ctx context.Context) *readCommand {
			return sshCommand(ctx, SSHConfig{Host: "fixture", client: program}, remoteRequest{Op: "git", Args: []string{"version"}})
		},
	}
}

func TestReadCommandFinishesOutputAfterNormalExit(t *testing.T) {
	for name, start := range readCommands(t, "printf output; printf warning >&2") {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cmd := start(t.Context())
			stdout, stderr := &stalledWriter{}, &stalledWriter{}
			cmd.Stdout, cmd.Stderr = stdout, stderr
			if err := cmd.Run(); err != nil || stdout.data.String() != "output" || stderr.data.String() != "warning" {
				t.Fatal("a stalled reader turned success into failure", err, stdout.data.String(), stderr.data.String())
			}
		})
	}
	for name, start := range readCommands(t, "(/bin/sleep 0.4; printf late) &\nprintf early-") {
		t.Run(name+"/inherited", func(t *testing.T) {
			t.Parallel()
			if out, err := start(t.Context()).Output(); err != nil || string(out) != "early-late" {
				t.Fatal("output after exit was dropped", err, string(out))
			}
		})
	}
}

func TestReadCommandCancelStopsWaitingForInheritedPipes(t *testing.T) {
	for state, script := range map[string]string{
		"exited":  "/bin/sleep 15 &\nprintf partial",
		"running": "/bin/sleep 15 &\nprintf partial\nwait",
	} {
		for name, start := range readCommands(t, script) {
			t.Run(name+"/"+state, func(t *testing.T) {
				t.Parallel()
				ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
				defer cancel()
				began := time.Now()
				_, err := start(ctx).Output()
				if err == nil || ctx.Err() == nil {
					t.Fatal("an unfinished read reported success", err)
				}
				if state == "exited" && !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal(err)
				}
				if elapsed := time.Since(began); elapsed > 8*time.Second {
					t.Fatal("inherited pipes outlived cancellation", elapsed)
				}
			})
		}
	}
}

// A caller may be blocked on its own pipe before it can reach Wait.
func TestReadCommandCancelReleasesCallerPipes(t *testing.T) {
	for name, start := range readCommands(t, "/bin/sleep 15 &\nprintf partial\nwait") {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			cmd := start(ctx)
			cmd.Stderr = &bytes.Buffer{}
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			began := time.Now()
			out, _ := io.ReadAll(stdout)
			if err := cmd.Wait(); err == nil || ctx.Err() == nil {
				t.Fatal("a canceled read reported success", err)
			}
			if elapsed := time.Since(began); elapsed > 8*time.Second || !strings.HasPrefix("partial", string(out)) {
				t.Fatal("the caller stayed blocked after cancellation", elapsed, string(out))
			}
		})
	}
}

func TestReadCommandReportsCopyErrorsAndExitStatus(t *testing.T) {
	for name, start := range readCommands(t, "printf output") {
		t.Run(name, func(t *testing.T) {
			cmd := start(t.Context())
			cmd.Stdout = &capped{limit: 1}
			if err := cmd.Run(); !errors.Is(err, ErrLimit) {
				t.Fatal(err)
			}
		})
	}
	for name, start := range readCommands(t, "printf output; exit 3") {
		t.Run(name+"/status", func(t *testing.T) {
			cmd := start(t.Context())
			cmd.Stdin = strings.NewReader(strings.Repeat("unread", 1<<16))
			if out, err := cmd.Output(); !isExitStatus(normalizedExit(err), 3) || string(out) != "output" {
				t.Fatal(err, string(out))
			}
		})
	}
}
