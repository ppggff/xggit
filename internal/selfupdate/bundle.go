package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"syscall"
)

const bundleMismatch = "application identity, version or architecture mismatch"

type Bundle struct{ Identifier, Version, Executable, Target, Feed, PublicKey, Channel, Build, StateDirectory string }

func ReadBundle(ctx context.Context, path string) (Bundle, error) {
	command, canceled := bundleCommand(ctx, "/usr/bin/plutil", "-convert", "json", "-o", "-", filepath.Join(path, "Contents/Info.plist"))
	data, err := command.Output()
	if err != nil {
		return Bundle{}, fmt.Errorf("reading application metadata: %w", bundleCommandError(ctx, err, canceled.Load()))
	}
	var fields map[string]any
	if err = json.Unmarshal(data, &fields); err != nil {
		return Bundle{}, err
	}
	text := func(k string) string { s, _ := fields[k].(string); return s }
	v := Bundle{text("CFBundleIdentifier"), text("XGGitVersion"), text("CFBundleExecutable"), text("XGGitTarget"), text("XGGitUpdateFeed"), text("XGGitUpdateKey"), text("XGGitChannel"), text("CFBundleVersion"), text("XGGitStateDirectory")}
	if v.Version == "" {
		v.Version = text("CFBundleShortVersionString")
	}
	return v, nil
}
func VerifyBundle(ctx context.Context, path, identity, version, target string) error {
	return verifyBundle(ctx, path, identity, version, target, false)
}

// VerifyDistributionBundle checks the signed macOS app and both shipped executables.
func VerifyDistributionBundle(ctx context.Context, path string, bundle Bundle) error {
	if filepath.Ext(path) != ".app" || bundle.Identifier == "" || !ValidVersion(bundle.Version) {
		return fmt.Errorf("invalid macOS application identity or version")
	}
	var arch string
	switch bundle.Target {
	case "darwin-arm64":
		arch = "arm64"
	case "darwin-amd64":
		arch = "x86_64"
	default:
		return fmt.Errorf("unsupported release target %q", bundle.Target)
	}
	if err := verifyBundle(ctx, path, bundle.Identifier, bundle.Version, bundle.Target, true); err != nil {
		return err
	}
	for _, name := range []string{"xggit", "xggitctl"} {
		executable := filepath.Join(path, "Contents", "MacOS", name)
		info, err := os.Stat(executable)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
			return fmt.Errorf("%s is missing or not executable", name)
		}
		command, canceled := bundleCommand(ctx, "/usr/bin/lipo", executable, "-verify_arch", arch)
		if out, err := command.CombinedOutput(); err != nil {
			return fmt.Errorf("%s lacks %s: %w: %s", name, arch, bundleCommandError(ctx, err, canceled.Load()), out)
		}
	}
	return nil
}

func verifyBundle(ctx context.Context, path, identity, version, target string, deep bool) error {
	v, err := ReadBundle(ctx, path)
	if err != nil {
		return err
	}
	if v.Identifier != identity || v.Version != version || v.Executable != "xggit" || target != "" && v.Target != target {
		return errors.New(bundleMismatch)
	}
	fi, err := os.Stat(filepath.Join(path, "Contents/MacOS", v.Executable))
	if err != nil || !fi.Mode().IsRegular() || fi.Mode()&0111 == 0 {
		return fmt.Errorf("application executable is missing")
	}
	args := []string{"--verify", "--strict"}
	if deep {
		args = append(args, "--deep")
	}
	command, canceled := bundleCommand(ctx, "/usr/bin/codesign", append(args, path)...)
	if out, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("application signature verification failed: %w: %s", bundleCommandError(ctx, err, canceled.Load()), out)
	}
	return nil
}
func CopyBundle(ctx context.Context, from, to string) error {
	if _, err := os.Lstat(to); !os.IsNotExist(err) {
		return fmt.Errorf("backup destination already exists")
	}
	command, canceled := bundleCommand(ctx, "/usr/bin/ditto", from, to)
	out, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("copying application: %w: %s", bundleCommandError(ctx, err, canceled.Load()), out)
	}
	return nil
}
func Target() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	target := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(target) != ".app" {
		return "", fmt.Errorf("only a macOS application bundle can update in place")
	}
	return target, nil
}

var releaseVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$`)

func ValidVersion(version string) bool {
	return len(version) <= 64 && releaseVersion.MatchString(version)
}

// Record this command's actual context kill, rather than inferring it from a
// canceled context observed after an unrelated native process failure.
func bundleCommand(ctx context.Context, name string, args ...string) (*exec.Cmd, *atomic.Bool) {
	command := exec.CommandContext(ctx, name, args...)
	sent := &atomic.Bool{}
	terminate := command.Cancel
	command.Cancel = func() error {
		err := terminate()
		if err == nil {
			sent.Store(true)
		}
		return err
	}
	return command, sent
}
func bundleCommandError(ctx context.Context, err error, canceled bool) error {
	if err == nil {
		return nil
	}
	if cause := ctx.Err(); cause != nil {
		if errors.Is(err, cause) {
			return cause
		}
		var exited *exec.ExitError
		if canceled && errors.As(err, &exited) && exited.ProcessState != nil {
			if status, ok := exited.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() && status.Signal() == os.Kill {
				return cause
			}
		}
	}
	return err
}
