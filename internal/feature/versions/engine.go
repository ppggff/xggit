package versions

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Engine keeps the window. There is one for the application, whichever
// repository it is open for.
type Engine struct{ State State }

func (c *Engine) owner(h Host) (Repository, bool) {
	if c.State.owner == 0 {
		return nil, false
	}
	return h.Repository(c.State.owner)
}

func (c *Engine) matches(r Repository) bool {
	return r.Front() && r.Available() && r.Source() == c.State.source
}

// current is the repository of the window while it is the one in front.
func (c *Engine) current(h Host) (Repository, bool) {
	r, ok := c.owner(h)
	return r, ok && c.matches(r)
}

// identity changes with everything that a command of the window depends on.
func (c *Engine) identity(h Host) string {
	v := struct {
		Run           string
		Fact          Summary
		Guard         cmdkernel.Guard
		Generation    uint64
		Configuration string
	}{Run: h.Run(), Fact: c.State.Summary()}
	if r, ok := c.owner(h); ok {
		v.Guard, v.Generation, v.Configuration = r.Guard(), r.Slot().Seq, r.Configuration()
	}
	return cmdkernel.Key(v)
}

func (c *Engine) Token(h Host) string {
	return fmt.Sprintf("version-files:%s:%d:%s", h.Run(), c.State.epoch, c.identity(h))
}

func (c *Engine) checkToken(h Host, token string) error {
	if token != "" && token != c.Token(h) {
		return errChanged
	}
	return nil
}

var errChanged = fmt.Errorf("版本文件选择已变化，请重新查询")

// Unavailable is why a command of the window cannot run, or "".
func (c *Engine) Unavailable(h Host, id string) string {
	_, reason := c.resolve(h, id)
	return reason
}

// resolve returns the exact repository that passed the window checks.
// Closing a window remains possible after its repository has gone.
func (c *Engine) resolve(h Host, id string) (Repository, string) {
	if h.Closing() {
		return nil, "应用正在关闭"
	}
	switch id {
	case closeCommand:
		return nil, ""
	case cancelCommand:
		r, ok := c.owner(h)
		if !ok || !r.Slot().Busy {
			return nil, "当前没有版本文件查询"
		}
		return r, ""
	case openCommand:
		r, ok := h.Front()
		if !ok {
			return nil, "请先打开仓库"
		}
		if !r.Available() {
			return nil, "仓库暂不可用，请重试"
		}
		return r, ""
	}
	if !c.State.open {
		return nil, "请先打开版本文件选择"
	}
	r, ok := c.current(h)
	if !ok {
		return nil, "仓库来源或工作区已变化，请重新打开版本文件选择"
	}
	if (id == ActivateCommand || id == selectCommand) && !c.State.loaded {
		return nil, "请先加载版本文件候选"
	}
	return r, ""
}

// admit checks the caller's token without selecting a different repository.
func (c *Engine) admit(h Host, id, token string) (Repository, error) {
	r, reason := c.resolve(h, id)
	if reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if err := c.checkToken(h, token); err != nil {
		return nil, err
	}
	return r, nil
}

// Capture takes over where the list is, before it goes or is saved.
func (c *Engine) Capture(h Host) {
	if r, ok := h.Reading(c.scene(h)); ok {
		c.State = c.State.at(r)
	}
}

func (c *Engine) Save(h Host) Saved {
	c.Capture(h)
	return c.State.Save()
}

// Restore shows a saved window again, without reading anything. It stays closed
// unless its repository is in front.
func (c *Engine) Restore(h Host, v Saved) {
	if !v.Present {
		return
	}
	if r, ok := c.owner(h); ok {
		r.Slot().Stop()
	}
	c.State = c.State.restored(v)
	owner := uint64(0)
	if r, ok := h.Front(); ok && c.matches(r) {
		owner = r.ID()
	}
	c.State = c.State.resumed(owner)
}

// stopping is what a receipt says about a reading that ends.
func stopping(slot *cmdexec.Slot) cmdkernel.Effect {
	before := cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&feature.TaskSummary{Name: "version-files", Generation: slot.Seq})}}
	if root, ok := slot.Root(); ok {
		feature.TaskFact.In(before).ExecutionID = root.RequestID
	}
	after := before.Clone()
	feature.TaskFact.In(after).Requested = true
	return cmdkernel.Effect{Kind: "task.cancel.requested", Before: before, After: after}
}

// Follow closes the window after a command has taken its repository away. That
// is a consequence of the command and belongs to its receipt.
func (c *Engine) Follow(h Host, e *cmdexec.Execution) error {
	if c.State.owner == 0 {
		return nil
	}
	r, found := c.owner(h)
	if found && (!c.State.open || c.matches(r)) {
		return nil
	}
	c.Capture(h)
	next := c.State.lost(!found)
	effects := []cmdkernel.Effect{{Kind: "version-files.context.invalidated", Before: c.State.facts(cmdkernel.Owner{}), After: next.facts(cmdkernel.Owner{})}}
	var slot *cmdexec.Slot
	if found && r.Slot().Busy {
		slot = r.Slot()
		effects = append(effects, stopping(slot))
	}
	return e.Kernel.CommitRelated("version-files", cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
		c.State = c.State.lost(!found)
		if slot != nil {
			slot.Stop()
		}
		return h.StateToken()
	})
}
