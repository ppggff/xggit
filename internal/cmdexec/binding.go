package cmdexec

import (
	"xggit/internal/gitread"
)

// BoundSource keeps the exact executor selected for a sequence. Acquire
// resolves its binding lazily, once per source, before running a leaf.
type BoundSource struct {
	executor gitread.Executor
	binding  *gitread.Binding
}

func CaptureSource(executor gitread.Executor) BoundSource { return BoundSource{executor: executor} }
func (s *BoundSource) Acquire(resolve func(gitread.Executor) (*gitread.Binding, error)) (*gitread.Executor, *gitread.Binding, error) {
	if s.binding == nil {
		var err error
		s.binding, err = resolve(s.executor)
		if err != nil {
			return nil, nil, err
		}
	}
	return &s.executor, s.binding, nil
}

// TaskBindings contains the candidates already bound to an execution.
// Choosing a binding also determines which program the worker actually uses.
type TaskBindings struct {
	Replay, Selection, Reading    *gitread.Binding
	ReplaySource, SelectionSource string
}

func (v TaskBindings) Resolve(base gitread.Executor, explicit *gitread.Executor, source string, acquire func(gitread.Executor) (*gitread.Binding, error)) (gitread.Executor, *gitread.Binding, string, error) {
	if explicit != nil {
		base = *explicit
	}
	var selected *gitread.Binding
	var err error
	switch {
	case v.Replay != nil:
		selected, source = v.Replay, v.ReplaySource
	case v.Selection != nil:
		selected, source = v.Selection, v.SelectionSource
	case v.Reading != nil:
		selected = v.Reading
	default:
		selected, err = acquire(base)
	}
	if err == nil {
		base = selected.Executor()
	}
	return base, selected, source, err
}
