package versions

import (
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// change is a command that shows something else in the window.
type change struct {
	key   string // of the window that it was prepared for
	next  State
	shift shift
	stops *cmdexec.Slot // the reading that ends with it
	seq   uint64
}

// prepare makes a change out of what edit does with the state.
func prepare(h Host, id, token string, edit func(State, Repository) (State, shift, error)) (feature.Intent[Host], error) {
	c := h.Versions()
	admitted, err := c.admit(h, id, token)
	if err != nil {
		return nil, err
	}
	next, how, err := edit(c.State, admitted)
	if err != nil {
		return nil, err
	}
	v := &change{key: c.identity(h), shift: how}
	if r, ok := c.owner(h); ok && how.stop && r.Slot().Busy {
		v.stops, v.seq = r.Slot(), r.Slot().Seq
	}
	v.next = next.counted(c.State, how, v.stops != nil)
	return v, nil
}

func (v *change) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.next.facts(cmdkernel.Owner{}), Release: func() { v.next, v.stops = State{}, nil }}, nil
}

func (v *change) Apply(h Host, e *cmdexec.Execution) error {
	c := h.Versions()
	if h.Closing() || !e.Kernel.CheckContext() || c.identity(h) != v.key {
		return errChanged
	}
	if v.next.Summary() != c.State.Summary() {
		effects := []cmdkernel.Effect{{Kind: "version-files.changed", Before: c.State.facts(cmdkernel.Owner{}), After: v.next.facts(cmdkernel.Owner{})}}
		if v.stops != nil {
			effects = append(effects, stopping(v.stops))
		}
		if err := h.CommandWork().Answer(e).Commit(effects, func() {
			if v.stops != nil && v.stops.Seq == v.seq {
				v.stops.Stop()
			}
			c.Capture(h)
			c.State = c.State.became(v.next, v.shift)
		}); err != nil {
			return err
		}
	}
	if v.shift.focus {
		h.Uncover(e)
	}
	return nil
}

type openRequest struct {
	Revision   *string `json:"revision,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Worktree   string  `json:"worktree,omitempty"`
	Token      string  `json:"projectionToken,omitempty"`
}

func open(h Host, args openRequest) (feature.Intent[Host], error) {
	return prepare(h, openCommand, args.Token, func(s State, r Repository) (State, shift, error) {
		source := r.Source()
		if args.Repository != "" && !r.Is(args.Repository) || args.Worktree != "" && args.Worktree != source.Worktree {
			return s, shift{}, fmt.Errorf("仓库来源或工作区已变化，请重新打开版本文件选择")
		}
		if args.Revision != nil {
			if err := validDraft(*args.Revision); err != nil {
				return s, shift{}, err
			}
		}
		next, how := s.opened(r.ID(), source, h.Versions().matches(r), r.Shown())
		if args.Revision != nil {
			next, how = next.drafted(*args.Revision, how)
		}
		return next, how, nil
	})
}

type configureRequest struct {
	Revision *string `json:"revision,omitempty"`
	Kind     *string `json:"kind,omitempty"`
	Token    string  `json:"projectionToken,omitempty"`
}

func configure(h Host, args configureRequest) (feature.Intent[Host], error) {
	return prepare(h, configureCommand, args.Token, func(s State, _ Repository) (next State, how shift, err error) {
		if args.Revision == nil && args.Kind == nil {
			return s, how, fmt.Errorf("请提供版本或文件跳转方式")
		}
		if args.Revision != nil {
			if err := validDraft(*args.Revision); err != nil {
				return s, how, err
			}
			s, how = s.drafted(*args.Revision, how)
		}
		if args.Kind != nil {
			if !slices.Contains(kinds, *args.Kind) {
				return s, how, fmt.Errorf("文件跳转方式无效")
			}
			s.kind = *args.Kind
		}
		return s, how, nil
	})
}

type filterRequest struct {
	Query *string `json:"query,omitempty"`
	Token string  `json:"projectionToken,omitempty"`
}

func filter(h Host, args filterRequest) (feature.Intent[Host], error) {
	return prepare(h, filterCommand, args.Token, func(s State, _ Repository) (State, shift, error) {
		next, how := s.filtered(args.Query)
		return next, how, nil
	})
}

type selectRequest struct {
	Path  string `json:"path"`
	Token string `json:"projectionToken,omitempty"`
}

func selectFile(h Host, args selectRequest) (feature.Intent[Host], error) {
	return prepare(h, selectCommand, args.Token, func(s State, _ Repository) (State, shift, error) { return s.choosing(args.Path) })
}

type request struct {
	Token string `json:"projectionToken,omitempty"`
}

func cancel(h Host, args request) (feature.Intent[Host], error) {
	return prepare(h, cancelCommand, args.Token, func(s State, _ Repository) (State, shift, error) { return s, shift{stop: true}, nil })
}

func closeWindow(h Host, args request) (feature.Intent[Host], error) {
	return prepare(h, closeCommand, args.Token, func(s State, _ Repository) (State, shift, error) {
		next, how := s.closed()
		return next, how, nil
	})
}
