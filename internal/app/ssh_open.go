package app

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

type sshOpenState struct {
	Open                                         bool
	Host, User, Port, Path, Git, Python, Adapter string
}

func sshArguments(args cmdexec.Args) (gitread.SSHConfig, string, error) {
	cfg := gitread.SSHConfig{Host: strings.TrimSpace(args.Host), User: strings.TrimSpace(args.User), Git: strings.TrimSpace(args.Git), Python: strings.TrimSpace(args.Python), Adapter: args.Adapter}
	if cfg.Adapter == "ssh-native" {
		cfg.Python = ""
	}
	if args.Port != "" {
		n, err := strconv.Atoi(args.Port)
		if err != nil || n < 1 || n > 65535 {
			return cfg, "", fmt.Errorf("SSH 端口无效")
		}
		cfg.Port = n
	}
	if err := cfg.Validate(); err != nil {
		return cfg, "", err
	}
	if args.Path == "" {
		return cfg, "", nil
	}
	if !path.IsAbs(args.Path) || strings.ContainsAny(args.Path, "\x00\r\n") {
		return cfg, "", fmt.Errorf("远程仓库须为绝对路径")
	}
	return cfg, cfg.Location(path.Clean(args.Path)), nil
}
func (a *App) sshConnections() []gitread.SSHConfig {
	var keys []string
	for key := range a.prefs.SSHProfiles {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := []gitread.SSHConfig{}
	for _, key := range keys {
		result = append(result, a.prefs.SSHProfiles[key])
	}
	return result
}
func (a *App) stopSSHDialogJobs() {
	// Once discovery has installed a repository, the required primary reading
	// belongs to that same open execution rather than the now-finished open slot.
	// An attached success close sets closed before arriving here.
	for _, execution := range a.commands.executions {
		if lifecycleOf(execution) == nil || lifecycleOf(execution).sshOpen == nil {
			continue
		}
		v := lifecycleOf(execution).sshOpen
		if !v.dialog || v.closed || v.dialogSession != a.sshDialogSession {
			continue
		}
		execution.Kernel.Cancel("panel_closed", "SSH 对话框已关闭")
		for _, ref := range a.commandJobRefs() {
			if ref.job.Busy && ref.job.Command != nil && ref.job.Command.Execution == execution {
				ref.job.Stop()
			}
		}
	}

	if a.openJob.Busy && a.openJob.Seq == a.sshDialogJob {
		a.openJob.Stop()
	}
	if a.sshProbe.Busy && a.sshProbeFromDialog {
		a.sshProbe.Stop()
	}
}
func (a *App) sshResultCanceled(fromDialog bool, session uint64) bool {
	if !fromDialog || a.ssh.Open && a.sshDialogSession == session {
		return false
	}
	a.openJob.Result = "canceled"
	a.openJob.Completed = false
	a.openJob.Err = ""
	if task := a.commands.activeTask; task != nil {
		task.Override = "canceled"
	}
	return true
}
func (a *App) sshDraftArgs() cmdexec.Args {
	return cmdexec.Args{Host: a.ssh.Host, Path: a.ssh.Path, User: a.ssh.User, Port: a.ssh.Port, Git: a.ssh.Git, Python: a.ssh.Python, Adapter: a.ssh.Adapter}
}
