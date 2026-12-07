// Package appexec owns native application-process execution. It exposes copied
// metadata to the command owner, never an App, state store, or UI callback.
package appexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

const parentEnvironment = "XGGIT_RESTART_PARENT_PID"

var ErrRestartOwnerChanged = errors.New("restart belongs to another application process")
var ErrRestartPlanConsumed = errors.New("restart plan has already been consumed")

// Metadata contains values only. Executable names the next process at the
// admitted installation path, including a candidate which replaced that path.
type Metadata struct {
	Executable, Bundle, StateDir string
	ParentPID                    int
}
type LaunchResult struct {
	Started   bool
	ProcessID int
}
type Service interface {
	Metadata() Metadata
	Prepare(string) (Plan, error)
	Launch(context.Context, Plan) (LaunchResult, error)
}

type Native struct {
	metadata    Metadata
	environment []string
}
type launchState struct {
	mu       sync.Mutex
	consumed bool
}

// Plan is a private execution capability. UI and saved snapshots receive
// Metadata and scalar facts, not Plan or its shared single-consumption state.
type Plan struct {
	owner       *Native
	metadata    Metadata
	environment []string
	fingerprint string
	state       *launchState
}

func NewNative(stateDir string) (*Native, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return nil, err
	}
	executable = filepath.Clean(executable)
	if stateDir == "" {
		return nil, fmt.Errorf("restart state directory is unavailable")
	}
	stateDir, err = filepath.Abs(stateDir)
	if err != nil {
		return nil, err
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(executable)))
	if filepath.Ext(bundle) != ".app" {
		bundle = ""
	}
	return &Native{metadata: Metadata{Executable: executable, Bundle: bundle, StateDir: filepath.Clean(stateDir), ParentPID: os.Getpid()}, environment: append([]string(nil), os.Environ()...)}, nil
}
func (n *Native) Metadata() Metadata {
	if n == nil {
		return Metadata{}
	}
	return n.metadata
}
func validResumeToken(token string) bool {
	if len(token) != 24 {
		return false
	}
	decoded, err := hex.DecodeString(token)
	return err == nil && len(decoded) == 12 && token == strings.ToLower(token)
}
func (n *Native) Prepare(token string) (Plan, error) {
	if n == nil || n.metadata.ParentPID <= 1 || !filepath.IsAbs(n.metadata.Executable) || !filepath.IsAbs(n.metadata.StateDir) {
		return Plan{}, ErrRestartOwnerChanged
	}
	if !validResumeToken(token) {
		return Plan{}, fmt.Errorf("invalid restart resume token")
	}
	environment := make([]string, 0, len(n.environment)+3)
	for _, entry := range n.environment {
		key, _, _ := strings.Cut(entry, "=")
		if key != "XGGIT_RESUME_TOKEN" && key != "XGGIT_STATE_DIR" && key != parentEnvironment {
			environment = append(environment, entry)
		}
	}
	environment = append(environment, "XGGIT_RESUME_TOKEN="+token, "XGGIT_STATE_DIR="+n.metadata.StateDir, parentEnvironment+"="+strconv.Itoa(n.metadata.ParentPID))
	digest := sha256.Sum256([]byte(token))
	return Plan{owner: n, metadata: n.metadata, environment: environment, fingerprint: hex.EncodeToString(digest[:]), state: &launchState{}}, nil
}
func (p Plan) Metadata() Metadata        { return p.metadata }
func (p Plan) ResumeFingerprint() string { return p.fingerprint }
func (n *Native) Launch(ctx context.Context, p Plan) (LaunchResult, error) {
	if ctx == nil {
		return LaunchResult{}, fmt.Errorf("missing restart context")
	}
	if err := ctx.Err(); err != nil {
		return LaunchResult{}, err
	}
	if n == nil || p.owner != n || p.metadata != n.metadata || p.state == nil || p.metadata.ParentPID != os.Getpid() {
		return LaunchResult{}, ErrRestartOwnerChanged
	}
	executable, err := os.Executable()
	if err != nil {
		return LaunchResult{}, err
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return LaunchResult{}, err
	}
	if filepath.Clean(executable) != p.metadata.Executable {
		return LaunchResult{}, ErrRestartOwnerChanged
	}
	p.state.mu.Lock()
	defer p.state.mu.Unlock()
	if p.state.consumed {
		return LaunchResult{}, ErrRestartPlanConsumed
	}
	if err := ctx.Err(); err != nil {
		return LaunchResult{}, err
	}
	p.state.consumed = true
	return startRestartProcess(ctx, p.metadata.Executable, p.environment)
}
