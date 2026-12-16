// Package updateexec owns framework update execution capabilities. UI and
// persisted state may use Summary values only, never Checker or Candidate.
package updateexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"xggit/internal/selfupdate"
)

type Summary struct {
	Version    string
	Build      string
	Notes      string
	SwapOnExit bool
}

// CheckInfo carries no paths or installer authority. A local failure can
// coexist with a successful remote check, even when no update is available.
type CheckInfo struct {
	LocalRejected bool
}

type Checker interface {
	Target() string
	Check(context.Context) (Candidate, CheckInfo, error)
}
type Candidate interface {
	Summary() Summary
	Install(context.Context, string, func(int64, int64), selfupdate.InstallTransaction) error
}

var ErrTargetChanged = errors.New("update executable target differs from the admitted application")

type Native struct {
	target string
	state  string
}

func NewNative(target, state string) *Native { return &Native{target: target, state: state} }
func (n *Native) Target() string             { return n.target }

func nativeTargetCurrent(target string) bool {
	if runtime.GOOS != "darwin" || target == "" {
		return false
	}
	current, err := selfupdate.Target()
	return err == nil && current == target
}
func (n *Native) Check(ctx context.Context) (Candidate, CheckInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, CheckInfo{}, err
	}
	if !nativeTargetCurrent(n.target) {
		return nil, CheckInfo{}, ErrTargetChanged
	}
	if mygo.IsDev() {
		return nil, CheckInfo{}, errors.New("此应用构建未启用更新")
	}
	if !mygo.Updater.Enabled() {
		return nil, CheckInfo{}, errors.New("应用安装位置不可写，请移到可写目录后重试")
	}
	return checkSources(ctx, n.checkLocal, n.checkRemote)
}

func checkSources(ctx context.Context, local, remote func(context.Context) (Candidate, error)) (Candidate, CheckInfo, error) {
	offer, err := local(ctx)
	if ctx.Err() != nil {
		return nil, CheckInfo{}, ctx.Err()
	}
	if err == nil && offer != nil {
		return offer, CheckInfo{}, nil
	}
	info := CheckInfo{LocalRejected: err != nil}
	offer, err = remote(ctx)
	return offer, info, err
}

func (n *Native) checkRemote(ctx context.Context) (Candidate, error) {
	up, err := mygo.Updater.Check(ctx)
	if err != nil || up == nil {
		return nil, err
	}
	if !selfupdate.ValidVersion(up.Version) {
		return nil, errors.New("更新版本格式无效")
	}
	// The framework's private manifest slices originate in this one Check and
	// remain hidden here. No mutable *mygo.Update is returned to the model/UI.
	return &nativeCandidate{target: n.target, update: *up}, nil
}

func (n *Native) checkLocal(ctx context.Context) (Candidate, error) {
	if n.state == "" {
		return nil, nil
	}
	path := LocalInboxManifest(n.state)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	running, err := selfupdate.ReadBundle(ctx, n.target)
	if err != nil {
		return nil, err
	}
	offer, err := selfupdate.CheckLocalRelease(ctx, n.state, running)
	if err != nil || offer == nil {
		return nil, err
	}
	return &localCandidate{n.target, n.state, running, *offer}, nil
}

func LocalInboxManifest(state string) string {
	return filepath.Join(state, selfupdate.LocalUpdateDirectory, selfupdate.LocalManifestName("darwin-"+runtime.GOARCH))
}

type localCandidate struct {
	target, state string
	running       selfupdate.Bundle
	offer         selfupdate.LocalManifest
}

func (c *localCandidate) Summary() Summary {
	return Summary{Version: c.offer.Version, Build: c.offer.Build, Notes: c.offer.Notes}
}

func (c *localCandidate) Install(ctx context.Context, target string, progress func(int64, int64), transact selfupdate.InstallTransaction) error {
	if target != c.target || !nativeTargetCurrent(target) {
		return ErrTargetChanged
	}
	return selfupdate.InstallLocalRelease(ctx, c.state, target, c.running, c.offer, progress, transact)
}

type nativeCandidate struct {
	target string
	update mygo.Update
}

func (c *nativeCandidate) Summary() Summary {
	return Summary{Version: c.update.Version, Notes: c.update.Notes, SwapOnExit: true}
}
func (c *nativeCandidate) Install(ctx context.Context, target string, progress func(int64, int64), transact selfupdate.InstallTransaction) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c == nil || !selfupdate.ValidVersion(c.update.Version) || target != c.target || !nativeTargetCurrent(target) {
		return ErrTargetChanged
	}
	return transact(func(ctx context.Context) error {
		if !nativeTargetCurrent(target) {
			return ErrTargetChanged
		}
		return c.update.Install(ctx, progress)
	})
}
