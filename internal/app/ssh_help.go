package app

import "fmt"

const sshSetupGuideURL = aboutRepositoryURL + "/blob/main/README.md#open-a-repository-over-ssh"

func (a *App) resolveSSHHelp() (*auxiliaryIntent, error) {
	if !a.ssh.Open {
		return nil, fmt.Errorf("%s", a.tr("请先打开 SSH 仓库窗口"))
	}
	panel := &commandKernelAuxiliary{Panel: "ssh", Visible: true, Session: a.sshDialogSession}
	return &auxiliaryIntent{after: commandKernelTarget{Auxiliary: panel}}, nil
}

func (a *App) applySSHHelp(e *uiCommandExecution) error {
	target := e.auxiliary.after
	if a.closing || !a.ssh.Open || target.Auxiliary == nil || target.Auxiliary.Session != a.sshDialogSession || !e.kernel.checkContext() {
		return fmt.Errorf("%s", a.tr("SSH 窗口已变化"))
	}
	const effect = "ssh.help.opened"
	if err := e.kernel.requireEffects(effect); err != nil {
		return err
	}
	if a.openExternal == nil {
		return fmt.Errorf("%s", a.tr("无法打开浏览器"))
	}
	if err := a.openExternal(sshSetupGuideURL); err != nil {
		return fmt.Errorf("%s: %w", a.tr("无法打开浏览器"), err)
	}
	return e.kernel.commitGuard(commandKernelGuard{}, commandKernelGuard{}, []commandKernelEffect{{Kind: effect, After: target}}, a.uiStateToken)
}
