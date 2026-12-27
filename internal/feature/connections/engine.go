package connections

import (
	"context"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Engine keeps the state of the connections and runs the tests of Git programs
// and SSH servers. Shared profiles are verified in the slot of the catalog.
type Engine struct {
	State   State
	git     cmdexec.Slot
	ssh     cmdexec.Slot
	running []command
}

// command is a running command of this package.
type command interface {
	// owner publishes for the command, and names the slot of its work.
	owner() (feature.Answer, *cmdexec.Slot)
	valid() bool
	changed() string // what to tell the user when it is not
}

// Slots are the tests of a Git program and of an SSH server.
func (c *Engine) Slots() (git, ssh *cmdexec.Slot) { return &c.git, &c.ssh }

// Stop ends the tests when the application closes.
func (c *Engine) Stop() {
	c.git.Stop()
	c.ssh.Stop()
}

// Restore installs a saved window. It starts nothing.
func (c *Engine) Restore(v SavedWindow) { c.State = c.State.restored(v) }

// VerifiesProgram reports whether a Git program is being tested.
func (c *Engine) VerifiesProgram() bool { return c.git.Busy }

// VerifiesSettings reports whether the settings wait for their program.
func (c *Engine) VerifiesSettings() bool { return c.git.Busy && c.State.git.mode == settingsMode }

// SettingsProbe names that work, or the last one if it has ended.
func (c *Engine) SettingsProbe() (generation uint64, running bool) {
	if c.State.git.mode != settingsMode {
		return 0, false
	}
	return c.git.Seq, c.git.Busy
}

// StopSettings ends that, because their window closes.
func (c *Engine) StopSettings() {
	if c.VerifiesSettings() {
		c.git.Stop()
	}
}

// StopWindow ends the test that the SSH window has started.
func (c *Engine) StopWindow() {
	if c.ssh.Busy && c.State.server.fromWindow {
		c.ssh.Stop()
	}
}

// ForgetProgram leaves out what the last test of a program found, unless one is
// running.
func (c *Engine) ForgetProgram() {
	if !c.git.Busy {
		c.git.ReportError("")
		c.State = c.State.ForgetProgram()
	}
}

// Retire ends the commands, other than the current one, that no longer have the
// target they were given.
func (c *Engine) Retire(current string) {
	for _, v := range slices.Clone(c.running) {
		answer, slot := v.owner()
		if answer.Request() == current || v.valid() {
			continue
		}
		answer.Cancel("superseded", v.changed())
		if root, ok := slot.Root(); ok && root.RequestID == answer.Request() {
			slot.Stop()
		}
	}
}

func (c *Engine) began(v command) { c.running = append(c.running, v) }

func (c *Engine) ended(v command) {
	c.running = slices.DeleteFunc(c.running, func(x command) bool { return x == v })
}

// VerifyStartup learns where the program in use is. It belongs to the start of
// the application; no command is restored.
func (c *Engine) VerifyStartup(h Host) {
	value := h.Settings().Git()
	c.State = c.State.trying("startup", value)
	h.Background("verify-startup-git", &c.git, func(ctx context.Context) (func(), error) {
		info, err := gitread.ProbeExecutable(ctx, value)
		if err != nil {
			return nil, err
		}
		return func() {
			if !h.Closing() && h.Settings().Git() == value {
				c.State = c.State.tried(info, value)
			}
		}, nil
	})
}

// failure is a problem that callers know by a code of its own.
type failure struct {
	code  string
	cause error
}

func (e *failure) Error() string { return e.cause.Error() }

// fail ends a command with an error, and the work that led to it.
func fail(answer feature.Answer, err error) {
	code := "execution_failed"
	if f, ok := err.(*failure); ok {
		code = f.code
	}
	answer.FailWork(code, err.Error())
}
