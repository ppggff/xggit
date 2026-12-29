package sidebar

import (
	"errors"
	"xggit/internal/cmdexec"
)

// A directory expansion belongs either to the file list (with its own
// address and scope validation) or to a particular page's sidebar.
type ExpansionTarget[O, P any] struct {
	Files bool
	Owner O
	Page  P
}

func ExpansionFor[O, P any](r Expand, covered func() bool, lookup func(cmdexec.Address) (O, P, error)) (ExpansionTarget[O, P], error) {
	var target ExpansionTarget[O, P]
	if r.Tree == "files" {
		target.Files = true
		return target, nil
	}
	if covered() {
		return target, errors.New("请先关闭当前面板")
	}
	s, p, err := lookup(cmdexec.Address{Repository: r.Repository, Page: r.Page})
	if err != nil {
		return target, err
	}
	if err = r.CheckScope(); err != nil {
		return target, err
	}
	target.Owner, target.Page = s, p
	return target, nil
}

// A request captures no mutable host. It reads the detached rows only
// after checking the owner, projection and workspace storage.
type Request struct {
	Direction, Key, Token string
	Expanded              *bool
}
type Environment struct {
	Epoch               uint64
	Available, Writable bool
	Token               func() string
	Snapshot            func() ([]Row, Folds)
	Containers          func([]Row, Folds) []Row
	Project             func(State) []Row
}

func (r Request) Plan(s State, env Environment) (Interaction, error) {
	if env.Epoch == 0 {
		return Interaction{}, errors.New("缺少正式侧栏仓库身份")
	}
	if !env.Available {
		return Interaction{}, errors.New("仓库暂不可用，请重试")
	}
	if r.Token != "" && r.Token != env.Token() {
		return Interaction{}, errors.New("侧栏视图已变化，请重新查询")
	}
	if !env.Writable {
		return Interaction{}, errors.New("会话状态存储不可用，侧栏状态已保留")
	}
	rows, view := env.Snapshot()
	projected := s.WithCollapsed(view.Collapsed).WithFilterCollapsed(view.FilterCollapsed)
	var containers []Row
	if r.Expanded != nil && r.Key == "" {
		containers = env.Containers(rows, view)
	}
	return projected.Prepare(r.Direction, r.Key, r.Expanded, rows, containers, env.Project)
}
