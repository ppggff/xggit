// An isolated native acceptance bundle with an explicitly controlled stream of
// synthetic diagnostic records. This is never the production application.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"xggit/internal/app"
	"xggit/internal/buildinfo"
	"xggit/internal/diagnostic"
)

func main() {
	state := os.Getenv("XGGIT_STATE_DIR")
	if state == "" || (buildinfo.Identifier != "dev.xggit.qa.logfollow" && buildinfo.Identifier != "dev.xggit.qa.versionfiles") || !strings.HasPrefix(filepath.Base(filepath.Dir(state)), "xggit-logfollow-") {
		fmt.Fprintln(os.Stderr, "isolated QA state required")
		os.Exit(2)
	}
	root := filepath.Dir(state)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		var active struct {
			ID    string
			Count int
			Mode  string
		}
		generated := 0
		taskCtx := ctx
		finishTask := func(string, int) {}
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				var requested struct {
					ID    string
					Count int
					Mode  string
				}
				data, _ := os.ReadFile(filepath.Join(root, "control.json"))
				json.Unmarshal(data, &requested)
				if requested.ID != active.ID {
					finishTask("ok", 0)
					active = requested
					generated = 0
					taskCtx = ctx
					finishTask = func(string, int) {}
				}
				limit := 2000
				if active.Mode == "soak" {
					limit = 864000
				}
				if active.ID == "" || generated >= min(max(active.Count, 0), limit) {
					continue
				}
				if active.Mode == "soak" && generated%8 == 0 {
					finishTask("ok", 0)
					op := "load-history"
					if generated%64 == 0 {
						op = "search-code"
					}
					taskCtx, finishTask = diagnostic.Default.Begin(ctx, "/fixture", "app", op)
				} else {
					_, done := diagnostic.Default.BeginDetail(taskCtx, "/fixture", "git", "log", nil)
					var detail *diagnostic.Detail
					if active.Mode == "soak" && generated%100 == 1 {
						detail = &diagnostic.Detail{Executable: "git", Args: []string{"log", "--oneline"}, Stdout: []byte(strings.Repeat("synthetic output\n", 65536)), OutputBytes: 1114112}
					}
					done("ok", 0, detail)
				}
				generated++
				data, _ = json.Marshal(struct {
					PID       int
					ID        string
					Generated int
					Mode      string
				}{os.Getpid(), active.ID, generated, active.Mode})
				tmp := filepath.Join(root, "progress.tmp")
				os.WriteFile(tmp, data, 0600)
				os.Rename(tmp, filepath.Join(root, "progress.json"))
			}
		}
	}()
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
