// Package export writes what a page shows to a file: the results of a search, a
// list of commits, or a Diff or Patch. It also saves the files that other
// features produce.
package export

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/exportfile"
	"xggit/internal/feature"
)

// State is where the last file was saved, until the user has seen it.
type State struct{ path string }

func (s State) Path() string { return s.path }

// Seen takes the notice away.
func (s State) Seen() State { return State{} }

// Saved says where another file has been saved.
func (s State) Saved(path string) State { return State{path} }

// Engine saves one file at a time.
type Engine struct {
	State State
	slot  cmdexec.Slot
}

func (c *Engine) Slot() *cmdexec.Slot { return &c.slot }

// Saving is a command that asks where a file goes, writes it and puts it there.
type Saving struct {
	h          Host
	export     feature.Export
	target     cmdkernel.Target
	generation uint64
	handoff    exportfile.Handoff
}

// Save prepares to write x.
func Save(h Host, x feature.Export) (*Saving, error) {
	if x.Write == nil {
		return nil, fmt.Errorf("缺少正式导出内容合同")
	}
	if err := exportfile.Unused(x.Destination); err != nil {
		return nil, err
	}
	return &Saving{h: h, export: x, target: cmdkernel.Target{Facts: cmdkernel.Facts{feature.ExportFact.Of(&x.Summary)}}, generation: h.Exports().slot.Seq + 1}, nil
}

func (v *Saving) lane() cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "export", Generation: v.generation}}}
}

func (v *Saving) Start(Host) (feature.Start, error) {
	return feature.Start{Target: v.target, Guard: v.lane(), Binding: v.export.Binding, Release: func() {
		v.handoff.Discard()
		v.export = feature.Export{}
	}}, nil
}

// TaskGuard belongs to this file only. The page it comes from may be closed.
func (v *Saving) TaskGuard(uint64) cmdkernel.Guard {
	if v.h.Closing() || v.h.Exports().slot.Seq != v.generation {
		return feature.Gone()
	}
	return v.lane()
}

func (v *Saving) Apply(h Host, e *cmdexec.Execution) error {
	if err := e.Kernel.RequireEffects(feature.FileExported); err != nil {
		return err
	}
	c, x := h.Exports(), v.export
	if c.slot.Busy || c.slot.Seq+1 != v.generation {
		return fmt.Errorf("保存任务已变化，请重试")
	}
	c.State = c.State.Seen()
	h.Retry()
	ask := h.Ask(x.Name)
	h.Worker(e, &c.slot)(feature.Work{Name: "export-file", Location: x.Location, Binding: x.Binding, Do: func(ctx context.Context) (func(feature.Answer), error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		destination := x.Destination
		if destination == "" {
			var err error
			if destination, err = ask(); err != nil {
				return nil, err
			}
		}
		if destination == "" {
			return nil, context.Canceled
		}
		file, err := exportfile.Prepare(ctx, destination, x.Write)
		if err != nil {
			return nil, err
		}
		if err = v.handoff.Put(file); err != nil {
			return nil, err
		}
		return func(answer feature.Answer) { v.install(h, answer) }, nil
	}})
	return nil
}

// install puts the file in its place and says so, both on the goroutine that
// also cancels commands. So a command that has replaced a file never ends as
// canceled.
func (v *Saving) install(h Host, answer feature.Answer) {
	file := v.handoff.Take()
	if file == nil {
		return
	}
	defer file.Discard()
	c, x := h.Exports(), v.export
	if h.Closing() || c.slot.Seq != v.generation || !answer.Live() {
		return
	}
	if err := file.Install(x.Destination != ""); err != nil {
		c.slot.SetOutcome("failed", c.slot.Completed, err.Error())
		answer.FailContent("content_read_failed", err.Error())
		return
	}
	after := v.target.Clone()
	saved := feature.ExportFact.In(after)
	saved.Destination, saved.Bytes, saved.Key = file.Destination, file.Bytes, file.Key
	if x.Count != nil {
		saved.Count, saved.CountPending = x.Count(), false
	}
	// A failure to publish has been reported with the command.
	_ = answer.Commit([]cmdkernel.Effect{{Kind: feature.FileExported, Before: v.target.Clone(), After: after}}, func() {
		c.State = c.State.Saved(file.Destination)
		h.Tell(file.Destination)
	})
}
