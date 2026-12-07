package appexec

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const updateRestartFlag = "--xggit-update-restart"

// UpdateRelaunchArgs carries the normal restart handoff through Launch Services,
// which does not inherit the old GUI process's environment.
func UpdateRelaunchArgs(token, stateDir string) []string {
	return []string{updateRestartFlag, token, stateDir, strconv.Itoa(os.Getpid())}
}

func ReceiveUpdateRelaunch(args []string) ([]string, error) {
	if len(args) == 0 || args[0] != updateRestartFlag {
		return args, nil
	}
	if len(args) != 4 || !validResumeToken(args[1]) || !filepath.IsAbs(args[2]) {
		return nil, fmt.Errorf("invalid update restart handoff")
	}
	parent, err := strconv.Atoi(args[3])
	if err != nil || parent <= 1 || parent == os.Getpid() {
		return nil, fmt.Errorf("invalid update restart parent")
	}
	for i, key := range []string{"XGGIT_RESUME_TOKEN", "XGGIT_STATE_DIR", parentEnvironment} {
		if err := os.Setenv(key, args[i+1]); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// WaitForRestartParent runs before opening settings/session/operation stores.
// The barrier exists only in the new process's environment; it is never a saved
// action and does not launch, restore, or replay any command by itself.
func WaitForRestartParent(ctx context.Context) (bool, error) {
	text, present := os.LookupEnv(parentEnvironment)
	if !present {
		return false, nil
	}
	defer os.Unsetenv(parentEnvironment)
	parent, err := strconv.Atoi(text)
	if err != nil || parent <= 1 || parent == os.Getpid() || !validResumeToken(os.Getenv("XGGIT_RESUME_TOKEN")) || !filepath.IsAbs(os.Getenv("XGGIT_STATE_DIR")) {
		return true, fmt.Errorf("invalid restart parent handoff")
	}
	return true, waitForParent(ctx, parent)
}
func waitForParent(ctx context.Context, parent int) error {
	if ctx == nil {
		return fmt.Errorf("missing restart startup context")
	}
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		alive, err := parentAlive(parent)
		if err != nil {
			return err
		}
		if !alive {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
