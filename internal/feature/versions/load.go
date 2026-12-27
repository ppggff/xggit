package versions

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// loading is the command that reads the files of the version that is typed.
type loading struct {
	h          Host
	key        string // of the window that it was prepared for
	next       State
	was        place
	repository Repository
	reader     Reader
	guard      cmdkernel.Guard
	draft      string
	generation uint64
	readEpoch  uint64
}

func load(h Host, args request) (feature.Intent[Host], error) {
	c := h.Versions()
	if err := c.admit(h, loadCommand, args.Token); err != nil {
		return nil, err
	}
	if !h.HasWindow() {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	r, _ := c.current(h)
	next, err := c.State.reading()
	if err != nil {
		return nil, err
	}
	reader, err := r.Reader()
	if err != nil {
		return nil, err
	}
	return &loading{h: h, key: c.identity(h), next: next, was: place{c.State.revision, c.State.selected}, repository: r, reader: reader, guard: r.Guard(), draft: next.draft, generation: r.Slot().Seq + 1, readEpoch: next.readEpoch}, nil
}

func (v *loading) Start(h Host) (feature.Start, error) {
	target := h.Versions().State.facts(v.guard.Owner)
	feature.LifecycleFact.Set(&target, &feature.LifecycleSummary{Operation: loadCommand, Phase: "requested", Location: v.reader.Location})
	return feature.Start{Target: target, Guard: v.guard, Binding: v.reader.Binding, Release: func() {
		v.next, v.repository, v.reader = State{}, nil, Reader{}
	}}, nil
}

// TaskGuard lets the files arrive while the window waits for that version. The
// search and the way to open a file may change meanwhile.
func (v *loading) TaskGuard(generation uint64) cmdkernel.Guard {
	c := v.h.Versions()
	r, ok := c.current(v.h)
	if !ok || v.h.Closing() || generation != v.generation || r.Slot().Seq != generation || !c.State.open || c.State.readEpoch != v.readEpoch || c.State.draft != v.draft {
		return feature.Gone()
	}
	live := r.Guard()
	if !v.guard.Matches(live) {
		return feature.Gone()
	}
	live.Requests = []cmdkernel.RequestFence{{Lane: "version-files-load", Generation: generation}, {Lane: "version-files-data", Generation: v.readEpoch}}
	return live
}

func (v *loading) Apply(h Host, e *cmdexec.Execution) error {
	c := h.Versions()
	if c.identity(h) != v.key {
		return errChanged
	}
	if err := e.Kernel.CommitGuard(v.guard, v.repository.Guard(), []cmdkernel.Effect{{Kind: "version-files.read.requested", Before: c.State.facts(v.guard.Owner), After: v.next.facts(v.guard.Owner)}}, func() cmdkernel.StateToken {
		c.State = c.State.became(v.next, shift{})
		return h.StateToken()
	}); err != nil {
		return err
	}
	draft, source, files := v.draft, c.State.source, v.reader.Files
	h.CommandWork().Worker(e, v.repository.Slot())(feature.Work{Name: "load-version-files", Binding: v.reader.Binding, Location: v.reader.Location, Do: func(ctx context.Context) (func(feature.Answer), error) {
		commit, entries, err := files(ctx, draft)
		if err != nil {
			return nil, err
		}
		found, err := list(ctx, entries, source, commit)
		if err != nil {
			return nil, err
		}
		return func(answer feature.Answer) { v.install(answer, found) }, nil
	}})
	return nil
}

func (v *loading) install(answer feature.Answer, found listing) {
	c := v.h.Versions()
	next, how := c.State.holding(found, v.was)
	// A failure to publish has been reported with the command.
	_ = answer.Commit([]cmdkernel.Effect{{Kind: "version-files.loaded", Before: c.State.facts(v.guard.Owner), After: next.facts(v.guard.Owner)}}, func() {
		c.State = c.State.became(next, how)
	})
}
