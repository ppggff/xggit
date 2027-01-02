package crashlog

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

const child = "XGGIT_CRASHLOG_CHILD"

func TestMain(m *testing.M) {
	dir, mode, ok := strings.Cut(os.Getenv(child), "|")
	if !ok {
		os.Exit(m.Run())
	}
	l, _, err := Open(dir, "xggit 1.2.3 (45)", time.Now())
	if err != nil {
		panic(err)
	}
	switch mode {
	case "panic":
		go func() { panic("background failure") }()
		select {}
	case "redirected":
		other, _ := os.Create(filepath.Join(dir, "other"))
		_ = debug.SetCrashOutput(other, debug.CrashOptions{})
		if err := l.Arm(); err != nil {
			panic(err)
		}
		panic("after another redirect")
	case "wait":
		os.Stdout.WriteString("ready")
		_, _ = os.Stdin.Read(make([]byte, 1))
		panic("still running")
	}
}

func run(t *testing.T, dir, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), child+"="+dir+"|"+mode)
	return cmd
}

func reports(t *testing.T, dir string) []string {
	t.Helper()
	l, found, err := Open(dir, "test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
	l.file.Close()
	return found
}

func TestReportSurvivesUntilTheNextRun(t *testing.T) {
	for mode, message := range map[string]string{"panic": "background failure", "redirected": "after another redirect"} {
		dir := filepath.Join(t.TempDir(), "a[b]*", "crash")
		if run(t, dir, mode).Run() == nil {
			t.Fatal("did not crash")
		}
		found := reports(t, dir)
		if len(found) != 1 {
			t.Fatal(mode, found)
		}
		text, err := os.ReadFile(found[0])
		if err != nil || !strings.HasPrefix(string(text), "xggit 1.2.3 (45), started ") || !strings.Contains(string(text), "panic: "+message) || !strings.Contains(string(text), "crashlog_test.go") {
			t.Fatalf("%s: %s %v", mode, text, err)
		}
		if info, _ := os.Stat(found[0]); info.Mode().Perm() != 0o600 {
			t.Error("others can read the report", info.Mode())
		}
		if again := reports(t, dir); len(again) != 0 {
			t.Error("reported twice", again)
		}
	}
}

func TestOrdinaryExitLeavesNoReport(t *testing.T) {
	dir := t.TempDir()
	if err := run(t, dir, "exit").Run(); err != nil {
		t.Fatal(err)
	}
	if found := reports(t, dir); len(found) != 0 {
		t.Fatal(found)
	}
	left, err := files(dir, "run-")
	if own := filepath.Join(dir, fmt.Sprintf("run-%d.log", os.Getpid())); err != nil || len(left) != 1 || left[0] != own {
		t.Fatal("kept the file of a run that ended normally", left, err)
	}
}

func TestStartsTakeTurns(t *testing.T) {
	dir := t.TempDir()
	other, err := lock(filepath.Join(dir, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	// Another start has created its file and not locked it yet.
	path := filepath.Join(dir, "run-other.log")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := run(t, dir, "exit")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		t.Fatal("did not wait for the other start", err)
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := os.Stat(path); err != nil {
		t.Error("removed the file of a run that is starting", err)
	}
	other.Close()
	if err := <-ended; err != nil {
		t.Fatal(err)
	}
}

func TestRunningApplicationKeepsItsFile(t *testing.T) {
	dir := t.TempDir()
	cmd := run(t, dir, "wait")
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Read(make([]byte, 5)); err != nil {
		t.Fatal(err)
	}
	if found := reports(t, dir); len(found) != 0 {
		t.Error("took the file of a running application", found)
	}
	in.Close()
	_ = cmd.Wait()
	if found := reports(t, dir); len(found) != 1 {
		t.Error("lost the later crash", found)
	}
}

func TestOnlyTheLatestReportsAreKept(t *testing.T) {
	dir := t.TempDir()
	for i := range kept + 2 {
		path := filepath.Join(dir, "run-"+string(rune('a'+i))+".log")
		if err := os.WriteFile(path, []byte("build\npanic: x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Date(2001, 1, 1, 0, i, 0, 0, time.UTC)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	found := reports(t, dir)
	left, _ := filepath.Glob(filepath.Join(dir, "crash-*.log"))
	if len(found) != kept || len(left) != kept || !strings.HasSuffix(found[kept-1], "-g.log") {
		t.Fatal(found, left)
	}
}

func TestMissingLogCanBeArmed(t *testing.T) {
	if err := (*Log)(nil).Arm(); err != nil {
		t.Fatal(err)
	}
}
