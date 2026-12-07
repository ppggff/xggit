// update-smoke exercises the real MyGo downloader and selfupdate transaction in
// disposable signed macOS bundles. It cannot target the daily application.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"xggit/internal/buildinfo"
	"xggit/internal/selfupdate"
)

const qaIdentity = "dev.xggit.qa.upgradefaults"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	mode := flag.String("mode", "install", "install or inspect")
	cancelAfter := flag.Int64("cancel-after", 0, "cancel after this many downloaded bytes")
	denyParent := flag.Bool("deny-parent", false, "temporarily deny writes next to the fixture app")
	flag.Parse()
	root := os.Getenv("XGGIT_UPDATE_QA_ROOT")
	state := os.Getenv("XGGIT_STATE_DIR")
	if root == "" || state == "" || buildinfo.Identifier != qaIdentity || runtime.GOOS != "darwin" {
		return fmt.Errorf("requires an isolated macOS QA bundle and explicit QA root/state")
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	target, err := selfupdate.Target()
	if err != nil {
		return err
	}
	for _, p := range []string{target, state} {
		p, err = filepath.EvalSymlinks(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return fmt.Errorf("QA paths must be inside the explicit disposable root")
		}
	}
	m, err := selfupdate.Open(target, state, qaIdentity, buildinfo.Version, "darwin-"+runtime.GOARCH)
	if err != nil {
		return err
	}
	defer m.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if *mode == "inspect" {
		t, err := m.Load()
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(t)
	}
	if *mode != "install" {
		return fmt.Errorf("unsupported mode")
	}
	mygo.App.SetVersion(buildinfo.Version)
	up, err := mygo.Updater.Check(ctx)
	if err != nil {
		return err
	}
	if up == nil {
		return fmt.Errorf("no update available")
	}
	var files []selfupdate.StateFile
	for _, name := range []string{"settings.json", "workspace/session.json", "workspace/window.json", "catalog.json"} {
		data, err := os.ReadFile(filepath.Join(state, name))
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		files = append(files, selfupdate.StateFile{Path: name, Data: data, Exists: err == nil})
	}
	t, err := m.Prepare(ctx, up.Version, files)
	if err != nil {
		return err
	}
	if *denyParent {
		parent := filepath.Dir(target)
		info, err := os.Stat(parent)
		if err != nil {
			return err
		}
		if err := os.Chmod(parent, 0500); err != nil {
			return err
		}
		defer os.Chmod(parent, info.Mode().Perm())
	}
	_, err = m.StageOnExit(ctx, t, func(ctx context.Context) error {
		return up.Install(ctx, func(done, total int64) {
			if *cancelAfter > 0 && done >= *cancelAfter {
				cancel()
			}
		})
	})
	current, loadErr := m.Load()
	json.NewEncoder(os.Stdout).Encode(current)
	if err != nil {
		return err
	}
	return loadErr
}
