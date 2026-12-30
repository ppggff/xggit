package app

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func largeRepositoryFixture(b *testing.B) string {
	b.Helper()
	const commits, lines = 50_000, 50_000
	b.Setenv("XGGIT_STATE_DIR", b.TempDir())
	b.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	b.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	dir := b.TempDir()
	git := func(input string, args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		if out, err := cmd.CombinedOutput(); err != nil {
			b.Fatal(args, err, string(out))
		}
	}
	git("", "init", "-qb", "main")
	var stream, body strings.Builder
	for i := range lines {
		fmt.Fprintf(&body, "line %d of a large file\n", i)
	}
	text := body.String()
	for i := range commits {
		subject := fmt.Sprintf("Change %d", i)
		fmt.Fprintf(&stream, "commit refs/heads/main\ncommitter Bench <bench@example.test> %d +0000\ndata %d\n%s\n", 1700000000+i, len(subject), subject)
		if i%(commits/20) == 0 {
			text = strings.Replace(text, fmt.Sprintf("line %d of", i), fmt.Sprintf("edited %d of", i), 1)
			fmt.Fprintf(&stream, "M 100644 inline large.txt\ndata %d\n%s\n", len(text), text)
		}
	}
	git(stream.String(), "fast-import", "--quiet")
	git("", "reset", "-q", "--hard")
	if err := os.WriteFile(filepath.Join(dir, "large.txt"), []byte(strings.Replace(text, "line 7 of", "changed 7 of", 1)), 0o644); err != nil {
		b.Fatal(err)
	}
	return dir
}

func largeRepositoryCommands(b *testing.B, r *behaviorRun) func(string, string) {
	return func(command, args string) {
		b.Helper()
		result := r.a.ExecuteUICommand(r.a.pageCommandRequest(command, args))
		deadline := time.After(time.Minute)
		for {
			for len(r.queue) > 0 {
				(<-r.queue)()
			}
			latest, ok := r.a.UICommandResult(result.RequestID)
			if ok {
				result = latest
			}
			if result.Error != nil {
				b.Fatal(command, result.Error)
			}
			busy := slices.ContainsFunc(r.a.commandJobRefs(), func(j commandJobRef) bool { return j.job.Busy })
			if !busy && result.Status != "running" && result.Status != "queued" {
				return
			}
			// Only a delivery can advance the command here. Polling while Git
			// runs would charge repeated result snapshots to the benchmark.
			select {
			case fn := <-r.queue:
				fn()
			case <-deadline:
				b.Fatal(command, result.Status)
			}
		}
	}
}

// BenchmarkLargeRepository reads and scrolls large pages through commands and
// the window's root view only, so the same source measures every version.
func BenchmarkLargeRepository(b *testing.B) {
	dir := largeRepositoryFixture(b)

	r := startBehaviorRun(b, newBehaviorRecorder(b, dir))
	defer r.stop()
	tt := ui.NewTester(r.a.view, 1400, 900)
	run := largeRepositoryCommands(b, r)
	saved := func() string {
		v, err := r.a.workspaceSnapshot()
		if err != nil {
			b.Fatal(err)
		}
		text, err := json.Marshal(v)
		if err != nil {
			b.Fatal(err)
		}
		return string(text)
	}
	scroll := func(y float32) func(*testing.B) {
		return func(b *testing.B) {
			for range 5 {
				tt.Frame()
				r.settle()
			}
			move := func(i int) {
				tt.Scroll(800, y, 0, float32(40*(1-2*(i/200%2))))
				tt.Frame()
			}
			before := saved()
			for i := range 10 {
				move(i)
			}
			if saved() == before {
				b.Fatal("nothing scrolled")
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				move(i)
			}
		}
	}
	run("repo.open", fmt.Sprintf(`{"path":%q}`, dir))
	run("file.blame", `{"path":"large.txt"}`)
	run("history.main", `{}`)
	run("workspace.open", `{}`)
	run("file.select", `{"path":"large.txt"}`)
	for i, page := range []struct {
		name string
		y    float32 // inside the page's main list or text
	}{{"file", 500}, {"history", 250}, {"blame", 500}} {
		if i > 0 {
			run("page.activate", fmt.Sprintf(`{"page":%q}`, r.a.current().pages.At(i-1).ID()))
		}
		b.Run("read/"+page.name, func(b *testing.B) {
			for range b.N {
				run("page.refresh", `{}`)
				tt.Frame()
			}
		})
		if page.name == "file" {
			run("file.view", `{"mode":"source"}`) // the difference has a single line
		}
		b.Run("scroll/"+page.name, scroll(page.y))
	}
}

// BenchmarkOpenLargeRepository measures the first successful command(s)
// and one frame on a fresh application state. Repository construction and
// opening the containing repository for a file or Blame are not timed.
func BenchmarkOpenLargeRepository(b *testing.B) {
	dir := largeRepositoryFixture(b)
	open := fmt.Sprintf(`{"path":%q}`, dir)
	for _, kind := range []string{"file", "history", "blame"} {
		b.Run(kind, func(b *testing.B) {
			b.ReportAllocs()
			b.StopTimer()
			for range b.N {
				b.Setenv("XGGIT_STATE_DIR", b.TempDir())
				r := startBehaviorRun(b, newBehaviorRecorder(b, dir))
				run := largeRepositoryCommands(b, r)
				tt := ui.NewTester(r.a.view, 1400, 900)
				if kind != "history" {
					run("repo.open", open)
				}
				b.StartTimer()
				switch kind {
				case "history":
					run("repo.open", open)
				case "file":
					run("workspace.open", `{}`)
					run("file.select", `{"path":"large.txt"}`)
					run("file.view", `{"mode":"source"}`)
				case "blame":
					run("file.blame", `{"path":"large.txt"}`)
				}
				tt.Frame()
				b.StopTimer()
				p := r.a.current().current()
				if p.primaryJob.Err != "" || p.detailJob.Err != "" || p.fileJob.Err != "" ||
					kind == "file" && (p.CurrentPath() != "large.txt" || !p.hasSource()) ||
					kind == "history" && p.timeline.Len() == 0 ||
					kind == "blame" && p.blame.Count() != 50000 {
					b.Fatalf("first %s frame unavailable: %s %s %s", kind, p.primaryJob.Err, p.detailJob.Err, p.fileJob.Err)
				}
				r.stop()
			}
		})
	}
}
