// Command localupgrade installs a locally built macOS application and waits for
// the new GUI to confirm the same update transaction after workspace recovery.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
	"xggit/internal/collaboration"
	"xggit/internal/filelock"
	"xggit/internal/selfupdate"
)

//go:embed process.js
var processScript string

func main() {
	candidate := flag.String("candidate", "", "signed candidate .app")
	target := flag.String("target", "", "installed .app")
	state := flag.String("state-dir", selfupdate.StateDir(), "application state directory")
	flag.Parse()
	if *candidate == "" || *target == "" || *state == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if err := upgrade(context.Background(), *candidate, *target, *state); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func canonical(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}
func overlaps(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+string(filepath.Separator)) || strings.HasPrefix(b, a+string(filepath.Separator))
}

type signedBundle struct {
	selfupdate.Bundle
	cdhash, team string
}

func inspect(ctx context.Context, path string) (signedBundle, error) {
	var b signedBundle
	info, err := selfupdate.ReadBundle(ctx, path)
	if err != nil {
		return b, err
	}
	b.Bundle = info
	if info.Target != "darwin-"+runtime.GOARCH {
		return b, fmt.Errorf("unsupported application at %s", path)
	}
	if err := selfupdate.VerifyDistributionBundle(ctx, path, info); err != nil {
		return b, err
	}
	out, err := exec.CommandContext(ctx, "/usr/bin/codesign", "-d", "--verbose=4", path).CombinedOutput()
	if err != nil {
		return b, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(line, "CDHash="); ok {
			b.cdhash = v
		}
		if v, ok := strings.CutPrefix(line, "TeamIdentifier="); ok {
			b.team = v
		}
	}
	if b.cdhash == "" || b.team == "" {
		return b, errors.New("missing code signature identity")
	}
	return b, nil
}
func compatible(old, next signedBundle, state string) error {
	if old.Identifier != next.Identifier || old.Target != next.Target || old.Channel != next.Channel || old.Feed != next.Feed || old.PublicKey != next.PublicKey || old.team != next.team || old.StateDirectory != next.StateDirectory {
		return errors.New("candidate identity, channel, signature team or state configuration differs from installed application")
	}
	if old.StateDirectory != "" {
		fixed, err := canonical(old.StateDirectory)
		if err != nil || fixed != state {
			return errors.New("this application requires its own fixed state directory")
		}
	}
	return selfupdate.CheckBuildUpgrade(old.Build, next.Build)
}
func lock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = filelock.TryLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("busy: %s: %w", path, err)
	}
	return f, nil
}
func appPID(ctx context.Context, action, target, identifier string) (int, error) {
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", processScript, "--", action, target, identifier).CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("application %s: %w: %s", action, err, out)
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}
func quit(ctx context.Context, target, identifier string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pid, err := appPID(ctx, "quit", target, identifier)
	if err != nil {
		return err
	}
	for pid != 0 {
		err := unix.Kill(pid, 0)
		if errors.Is(err, unix.ESRCH) {
			return nil
		}
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.New("application has not quit; complete any pending save or dialog and retry")
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

func upgrade(ctx context.Context, candidate, target, state string) error {
	candidate, err := canonical(candidate)
	if err != nil {
		return err
	}
	target, err = canonical(target)
	if err != nil {
		return err
	}
	state, err = canonical(state)
	if err != nil {
		return fmt.Errorf("locating the existing state directory: %w", err)
	}
	if overlaps(candidate, target) || overlaps(target, state) || overlaps(candidate, state) {
		return errors.New("candidate, target and state directory must be separate")
	}
	guard, err := lock(filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+".local-upgrade.lock"))
	if err != nil {
		return err
	}
	defer guard.Close()
	old, err := inspect(ctx, target)
	if err != nil {
		return err
	}
	next, err := inspect(ctx, candidate)
	if err != nil {
		return err
	}
	if err = compatible(old, next, state); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(target), ".xggit-local-upgrade-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	staged := filepath.Join(tmp, "candidate.app")
	if err = selfupdate.CopyBundle(ctx, candidate, staged); err != nil {
		return err
	}
	copyInfo, err := inspect(ctx, staged)
	if err != nil {
		return err
	}
	if copyInfo != next {
		return errors.New("signed candidate changed while being copied")
	}
	if err = quit(ctx, target, old.Identifier); err != nil {
		return err
	}
	tx, recovery, err := install(ctx, target, state, staged, old, next)
	if recovery != "" {
		fmt.Fprintln(os.Stderr, "Recovery tool:", recovery)
	}
	if err != nil {
		return err
	}
	if out, err := exec.CommandContext(ctx, "/usr/bin/open", "-n", "-a", target, "--env", "XGGIT_STATE_DIR="+state).CombinedOutput(); err != nil {
		return fmt.Errorf("opening installed application: %w: %s", err, out)
	}
	if err = waitHealthy(ctx, state, tx); err != nil {
		return err
	}
	pid, err := appPID(ctx, "status", target, next.Identifier)
	if err != nil {
		return err
	}
	if pid <= 1 {
		return errors.New("healthy application is no longer running at target")
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"transaction": tx.ID, "phase": "healthy", "version": tx.Version, "fromBuild": tx.FromBuild, "build": tx.Build, "pid": pid, "recovery": recovery})
}

func install(ctx context.Context, target, state, staged string, old, next signedBundle) (selfupdate.Transaction, string, error) {
	var tx selfupdate.Transaction
	m, err := selfupdate.Open(target, state, old.Identifier, old.Version, old.Target)
	if err != nil {
		return tx, "", err
	}
	defer m.Close()
	for _, name := range []string{"workspace/session.lock", "catalog.lock", "collaboration.lock", "operations/.writer.lock", "commands/definitions.lock"} {
		path := filepath.Join(state, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return tx, "", err
		}
		f, err := lock(path)
		if err != nil {
			return tx, "", err
		}
		defer f.Close()
	}
	if _, err := os.Stat(filepath.Join(state, "workspace/paired-snapshot.json")); err == nil {
		return tx, "", errors.New("workspace recovery pending: open and quit the old application before installing")
	} else if !os.IsNotExist(err) {
		return tx, "", err
	}
	current, err := inspect(ctx, target)
	if err != nil {
		return tx, "", err
	}
	if current != old {
		return tx, "", errors.New("installed application changed before backup")
	}
	backup, err := collaboration.ReadOfflineBackup(state)
	if err != nil {
		return tx, "", err
	}
	files, err := selfupdate.OfflineStateFiles(state, backup)
	if err != nil {
		return tx, "", err
	}
	tx, err = m.PrepareLocal(ctx, next.Version, old.Build, next.Build, files)
	if err != nil {
		return tx, "", err
	}
	recovery := m.RecoveryScript(tx)
	_, err = m.Install(ctx, tx, func(ctx context.Context) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return unix.RenamexNp(target, staged, unix.RENAME_SWAP)
	})
	return tx, recovery, err
}

func waitHealthy(ctx context.Context, state string, expected selfupdate.Transaction) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		data, err := os.ReadFile(filepath.Join(state, "updates", "transaction.json"))
		if err != nil {
			return err
		}
		var tx selfupdate.Transaction
		if err = json.Unmarshal(data, &tx); err != nil {
			return err
		}
		if tx.ID != expected.ID || tx.Target != expected.Target || tx.Version != expected.Version || tx.Build != expected.Build {
			return errors.New("startup transaction changed")
		}
		switch tx.Phase {
		case "healthy":
			return nil
		case "installed":
		default:
			return fmt.Errorf("unexpected startup phase %s: %s", tx.Phase, tx.Error)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("build %s has not confirmed startup: %w", tx.Build, ctx.Err())
		case <-time.After(200 * time.Millisecond):
		}
	}
}
