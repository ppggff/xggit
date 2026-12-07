package selfupdate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"xggit/internal/buildinfo"
)

func StateDir() string {
	if dir := buildinfo.FixedStateDirectory; dir != "" {
		return dir
	}
	if dir := os.Getenv("XGGIT_STATE_DIR"); dir != "" {
		return dir
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "xggit")
}

// RecoveryCLI is intentionally independent of GUI startup and failed migrations.
func RecoveryCLI(args []string, identity string) (bool, error) {
	if len(args) == 0 || args[0] != "--xggit-recover-update" {
		return false, nil
	}
	if len(args) != 2 {
		return true, fmt.Errorf("expected a recovery identity")
	}
	dir := StateDir()
	if dir == "" {
		return true, fmt.Errorf("state directory unavailable")
	}
	data, err := readLimited(filepath.Join(dir, "updates/transaction.json"), 32<<10)
	if err != nil {
		return true, err
	}
	if len(data) > 32<<10 {
		return true, fmt.Errorf("invalid recovery transaction")
	}
	var t Transaction
	if err = json.Unmarshal(data, &t); err != nil {
		return true, err
	}
	m, err := Open(t.Target, dir, identity, t.From, t.Architecture)
	if err != nil {
		return true, fmt.Errorf("quit xggit before recovering: %w", err)
	}
	t, err = m.Load()
	if err != nil {
		m.Close()
		return true, err
	}
	exe, err := os.Executable()
	if err != nil {
		m.Close()
		return true, err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	expected, _ := filepath.EvalSymlinks(filepath.Join(m.Backup(t), "Contents/MacOS/xggit"))
	if exe == "" || exe != expected {
		m.Close()
		return true, fmt.Errorf("run the retained recovery tool for this update")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err = m.Recover(ctx, args[1])
	m.Close()
	if err != nil {
		return true, err
	}
	return true, exec.Command("/usr/bin/open", "-n", "-a", t.Target, "--env", "XGGIT_STATE_DIR="+dir).Run()
}
