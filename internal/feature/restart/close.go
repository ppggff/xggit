package restart

import "fmt"

// The application calls these while it closes, whether or not it restarts.

// Closable reports whether the application may save and close. A restart that
// was asked for another state of it ends here.
func (c *Controller) Closable(h Host) error {
	v := c.current
	if v == nil || v.current() && !h.Closing() && v.stage == requested && h.Environment().ResumeToken == v.plan.token {
		return nil
	}
	err := fmt.Errorf("原重启现场已变化，当前窗口已保留")
	v.finish("restart_target_changed", err)
	return err
}

// Saved continues the restart after the last save of the workspace and the
// settings, or ends it with the error of that save.
func (c *Controller) Saved(err error) error {
	v := c.current
	if v == nil {
		return err
	}
	if err != nil {
		v.finish("restart_close_save_failed", err)
		return err
	}
	next := v.done
	next.CloseSaved = true
	if err := v.record("app.restart.close.saved", next); err != nil {
		v.finish("restart_target_changed", err)
		return err
	}
	return nil
}

// Shutdown begins once the windows are gone.
func (c *Controller) Shutdown() {
	v := c.current
	if v == nil {
		return
	}
	if !v.current() || !v.done.QuitRequested || !v.done.CloseSaved {
		v.finish("restart_close_contract_missing", fmt.Errorf("缺少重启关闭保存合同"))
		return
	}
	v.stage = closing
}

// Survives reports whether the command of request is the restart that goes on
// although every other command ends.
func (c *Controller) Survives(request string) bool {
	return c.current != nil && c.current.task.Request() == request && c.current.survives()
}

// HandedOver records that another process can open the workspace.
func (c *Controller) HandedOver() {
	v := c.current
	if v == nil {
		return
	}
	next := v.done
	next.WorkspaceReleased = true
	err := fmt.Errorf("原重启关闭现场已变化")
	if v.survives() {
		err = v.record("app.restart.workspace.released", next)
	}
	if err != nil {
		v.finish("restart_target_changed", err)
		return
	}
	v.stage = closed
}
