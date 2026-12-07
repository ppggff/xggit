// Package updateexec owns framework update execution capabilities. UI and
// persisted state may use Summary values only, never Checker or Candidate.
package updateexec

import (
	"context"
	"errors"
	"runtime"

	"github.com/egoist/mygo"
	"xggit/internal/selfupdate"
)

type Summary struct {
	Version    string
	Notes      string
	SwapOnExit bool
}

type Checker interface {
	Target() string
	Check(context.Context) (Candidate, error)
}
type Candidate interface {
	Summary() Summary
	Install(context.Context, string, func(int64, int64)) error
}

var ErrTargetChanged = errors.New("update executable target differs from the admitted application")

type Native struct{ target string }

func NewNative(target string) *Native { return &Native{target: target} }
func (n *Native) Target() string      { return n.target }

func nativeTargetCurrent(target string) bool {
	if runtime.GOOS != "darwin" || target == "" {
		return false
	}
	current, err := selfupdate.Target()
	return err == nil && current == target
}
func (n *Native) Check(ctx context.Context) (Candidate, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !nativeTargetCurrent(n.target) {
		return nil, ErrTargetChanged
	}
	if mygo.IsDev() {
		return nil, errors.New("此应用构建未启用更新")
	}
	if !mygo.Updater.Enabled() {
		return nil, errors.New("应用安装位置不可写，请移到可写目录后重试")
	}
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

type nativeCandidate struct {
	target string
	update mygo.Update
}

func (c *nativeCandidate) Summary() Summary {
	return Summary{Version: c.update.Version, Notes: c.update.Notes, SwapOnExit: true}
}
func (c *nativeCandidate) Install(ctx context.Context, target string, progress func(int64, int64)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c == nil || !selfupdate.ValidVersion(c.update.Version) || target != c.target || !nativeTargetCurrent(target) {
		return ErrTargetChanged
	}
	return c.update.Install(ctx, progress)
}
