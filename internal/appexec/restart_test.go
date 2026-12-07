package appexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const testResumeToken = "0123456789abcdef01234567"

type childObservation struct {
	Parent, Token, State, Marker string
	Arguments                    int
	OwnEnvironment               map[string]int
}

// Only this test executable consumes these keys; production has no helper mode
// or runtime switch. Native.Launch really starts its admitted current executable.
func TestMain(m *testing.M) {
	switch os.Getenv("XGGIT_APPEXEC_TEST_CHILD") {
	case "record":
		observed := childObservation{Parent: os.Getenv(parentEnvironment), Token: os.Getenv("XGGIT_RESUME_TOKEN"), State: os.Getenv("XGGIT_STATE_DIR"), Marker: os.Getenv("XGGIT_APPEXEC_MARKER"), Arguments: len(os.Args), OwnEnvironment: map[string]int{}}
		for _, entry := range os.Environ() {
			key, _, _ := strings.Cut(entry, "=")
			if key == parentEnvironment || key == "XGGIT_RESUME_TOKEN" || key == "XGGIT_STATE_DIR" {
				observed.OwnEnvironment[key]++
			}
		}
		data, _ := json.Marshal(observed)
		f, err := os.OpenFile(os.Getenv("XGGIT_APPEXEC_OUTPUT"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			os.Exit(31)
		}
		_, err = f.Write(append(data, '\n'))
		if err != nil {
			os.Exit(32)
		}
		if f.Close() != nil {
			os.Exit(33)
		}
		os.Exit(0)
	case "blocked-parent":
		path := os.Getenv("XGGIT_APPEXEC_OUTPUT")
		if os.WriteFile(path+".entered", []byte("ready"), 0600) != nil {
			os.Exit(34)
		}
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(path + ".release"); err == nil {
				os.Exit(0)
			}
			time.Sleep(5 * time.Millisecond)
		}
		os.Exit(35)
	}
	os.Exit(m.Run())
}
func waitOwnedFile(t *testing.T, path string) []byte {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return data
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("owned helper did not write its result")
	return nil
}

func TestRestartNativeLaunchesExactlyOneOwnedProcessWithFrozenEnvironment(t *testing.T) {
	root := t.TempDir()
	output := filepath.Join(root, "child.jsonl")
	t.Setenv("XGGIT_APPEXEC_TEST_CHILD", "record")
	t.Setenv("XGGIT_APPEXEC_OUTPUT", output)
	t.Setenv("XGGIT_APPEXEC_MARKER", "captured marker")
	t.Setenv("XGGIT_STATE_DIR", "old state")
	t.Setenv("XGGIT_RESUME_TOKEN", "old token")
	t.Setenv(parentEnvironment, "old parent")
	n, err := NewNative(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_APPEXEC_MARKER", "later marker")
	plan, err := n.Prepare(testResumeToken)
	if err != nil {
		t.Fatal(err)
	}
	metadata := plan.Metadata()
	metadata.Executable = "caller modified copy"
	digest := sha256.Sum256([]byte(testResumeToken))
	if plan.Metadata() != n.Metadata() || plan.ResumeFingerprint() != hex.EncodeToString(digest[:]) {
		t.Fatal("plan projection changed native authority")
	}
	if os.Getenv("XGGIT_STATE_DIR") != "old state" || os.Getenv("XGGIT_RESUME_TOKEN") != "old token" || os.Getenv(parentEnvironment) != "old parent" {
		t.Fatal("preparing changed parent environment")
	}
	copied := plan
	var wg sync.WaitGroup
	results := make(chan LaunchResult, 2)
	errs := make(chan error, 2)
	for _, value := range []Plan{plan, copied} {
		wg.Add(1)
		go func(p Plan) { defer wg.Done(); r, err := n.Launch(context.Background(), p); results <- r; errs <- err }(value)
	}
	wg.Wait()
	close(results)
	close(errs)
	started, consumed := 0, 0
	for r := range results {
		if r.Started && r.ProcessID > 1 {
			started++
		} else if r != (LaunchResult{}) {
			t.Fatal(r)
		}
	}
	for err := range errs {
		if errors.Is(err, ErrRestartPlanConsumed) {
			consumed++
		} else if err != nil {
			t.Fatal(err)
		}
	}
	if started != 1 || consumed != 1 {
		t.Fatal("copied plan started multiple processes", started, consumed)
	}
	data := waitOwnedFile(t, output)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatal("more than one child result")
	}
	var observed childObservation
	if err := json.Unmarshal([]byte(lines[0]), &observed); err != nil {
		t.Fatal(err)
	}
	if observed.Parent != strconv.Itoa(os.Getpid()) || observed.State != root || observed.Token != testResumeToken || observed.Marker != "captured marker" || observed.Arguments != 1 {
		t.Fatal("child received a retargeted or replayed launch", observed)
	}
	for _, key := range []string{parentEnvironment, "XGGIT_STATE_DIR", "XGGIT_RESUME_TOKEN"} {
		if observed.OwnEnvironment[key] != 1 {
			t.Fatal("duplicate handoff environment", observed.OwnEnvironment)
		}
	}
	if os.Getenv("XGGIT_APPEXEC_MARKER") != "later marker" {
		t.Fatal("launch changed parent environment")
	}
}

func TestRestartNativeRejectsCanceledForeignAndRestoredPlansWithoutLaunch(t *testing.T) {
	root := t.TempDir()
	n, err := NewNative(root)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := n.Prepare(testResumeToken)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if result, err := n.Launch(ctx, plan); !errors.Is(err, context.Canceled) || result != (LaunchResult{}) {
		t.Fatal(result, err)
	}
	if plan.state.consumed {
		t.Fatal("canceled request consumed plan before execution")
	}
	other, err := NewNative(root)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := other.Launch(t.Context(), plan); !errors.Is(err, ErrRestartOwnerChanged) || result != (LaunchResult{}) {
		t.Fatal(result, err)
	}
	encoded, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	var restored Plan
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if result, err := n.Launch(t.Context(), restored); !errors.Is(err, ErrRestartOwnerChanged) || result != (LaunchResult{}) {
		t.Fatal("snapshot recovered execution authority", result, err)
	}
	for _, mode := range []string{"target", "pid", "owner"} {
		p := plan
		switch mode {
		case "target":
			p.metadata.Executable = filepath.Join(root, "other")
		case "pid":
			p.metadata.ParentPID++
		case "owner":
			p.owner = nil
		}
		if result, err := n.Launch(t.Context(), p); !errors.Is(err, ErrRestartOwnerChanged) || result != (LaunchResult{}) {
			t.Fatal(mode, result, err)
		}
	}
	if _, err := n.Launch(nil, plan); err == nil {
		t.Fatal("missing context accepted")
	}
	if _, err := NewNative(""); err == nil {
		t.Fatal("missing state directory accepted")
	}
	for _, token := range []string{"", strings.Repeat("x", 24), strings.Repeat("A", 24), "1234"} {
		if _, err := n.Prepare(token); err == nil {
			t.Fatal("invalid nonce accepted")
		}
	}
	if _, err := (*Native)(nil).Prepare(testResumeToken); err == nil {
		t.Fatal("missing native owner accepted")
	}
}

func TestRestartProcessFailureOrCancellationDoesNotReportCreated(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if result, err := startRestartProcess(t.Context(), missing, nil); err == nil || result != (LaunchResult{}) {
		t.Fatal(result, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if result, err := startRestartProcess(ctx, os.Args[0], nil); !errors.Is(err, context.Canceled) || result != (LaunchResult{}) {
		t.Fatal(result, err)
	}
}

func ownedBarrierParent(t *testing.T) (int, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "parent")
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), "XGGIT_APPEXEC_TEST_CHILD=blocked-parent", "XGGIT_APPEXEC_OUTPUT="+path)
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan struct{})
	go func() { _ = command.Wait(); close(waited) }()
	t.Cleanup(func() { _ = command.Process.Kill(); <-waited })
	waitOwnedFile(t, path+".entered")
	return command.Process.Pid, path
}
func installBarrierEnvironment(t *testing.T, parent int, path string) {
	t.Helper()
	t.Setenv(parentEnvironment, strconv.Itoa(parent))
	t.Setenv("XGGIT_RESUME_TOKEN", testResumeToken)
	t.Setenv("XGGIT_STATE_DIR", filepath.Dir(path))
}
func TestRestartStartupWaitsForOriginalProcessExitBeforeProceeding(t *testing.T) {
	pid, path := ownedBarrierParent(t)
	installBarrierEnvironment(t, pid, path)
	done := make(chan error, 1)
	go func() {
		present, err := WaitForRestartParent(t.Context())
		if !present && err == nil {
			err = errors.New("missing barrier")
		}
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatal("startup proceeded while original process held state", err)
	case <-time.After(60 * time.Millisecond):
	}
	if err := os.WriteFile(path+".release", []byte("exit"), 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("startup did not observe original exit")
	}
	if _, present := os.LookupEnv(parentEnvironment); present {
		t.Fatal("runtime parent identity survived startup handoff")
	}
}
func TestRestartStartupCancellationDoesNotContinueOrKillOriginalProcess(t *testing.T) {
	pid, path := ownedBarrierParent(t)
	installBarrierEnvironment(t, pid, path)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if present, err := WaitForRestartParent(ctx); !present || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(present, err)
	}
	if alive, err := parentAlive(pid); err != nil || !alive {
		t.Fatal("waiting modified original process", alive, err)
	}
	if _, present := os.LookupEnv(parentEnvironment); present {
		t.Fatal("canceled handoff was retained for replay")
	}
}
func TestRestartStartupRejectsInvalidRuntimeHandoffAndOrdinaryStartupDoesNothing(t *testing.T) {
	t.Setenv(parentEnvironment, "")
	os.Unsetenv(parentEnvironment)
	if present, err := WaitForRestartParent(t.Context()); present || err != nil {
		t.Fatal(present, err)
	}
	for _, mode := range []string{"self", "pid", "token", "state"} {
		t.Run(mode, func(t *testing.T) {
			installBarrierEnvironment(t, 123456, filepath.Join(t.TempDir(), "state"))
			switch mode {
			case "self":
				t.Setenv(parentEnvironment, strconv.Itoa(os.Getpid()))
			case "pid":
				t.Setenv(parentEnvironment, "-1")
			case "token":
				t.Setenv("XGGIT_RESUME_TOKEN", "wrong")
			case "state":
				t.Setenv("XGGIT_STATE_DIR", "relative")
			}
			if present, err := WaitForRestartParent(t.Context()); !present || err == nil {
				t.Fatal("invalid handoff accepted", mode, present, err)
			}
			if _, present := os.LookupEnv(parentEnvironment); present {
				t.Fatal("invalid handoff retained")
			}
		})
	}
}

func TestUpdateRelaunchCarriesOnlyRestartState(t *testing.T) {
	for _, key := range []string{"XGGIT_STATE_DIR", "XGGIT_RESUME_TOKEN", parentEnvironment} {
		t.Setenv(key, "before")
	}
	args := UpdateRelaunchArgs("0123456789abcdef01234567", filepath.Join(t.TempDir(), "work space"))
	args[3] = "2" // synthetic parent in this receiver test
	if _, err := ReceiveUpdateRelaunch(args[:3]); err == nil || os.Getenv("XGGIT_STATE_DIR") != "before" {
		t.Fatal("accepted malformed handoff")
	}
	paths, err := ReceiveUpdateRelaunch(args)
	if err != nil || len(paths) != 0 || os.Getenv("XGGIT_STATE_DIR") != args[2] || os.Getenv("XGGIT_RESUME_TOKEN") != args[1] || os.Getenv(parentEnvironment) != "2" {
		t.Fatal(paths, err)
	}
	paths, err = ReceiveUpdateRelaunch([]string{"a repo"})
	if err != nil || len(paths) != 1 || paths[0] != "a repo" {
		t.Fatal(paths, err)
	}
}
