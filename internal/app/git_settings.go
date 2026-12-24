package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

type gitExecutionState struct {
	job             cmdexec.Slot
	mode, candidate string
	active          *gitread.Executor
	probe           *gitread.Executor
}

func (a *App) gitExecutor() gitread.Executor {
	if a.git.active != nil && a.git.active.Executable == a.prefs.GitExecutable {
		return *a.git.active
	}
	return gitread.Executor{Executable: a.prefs.GitExecutable}
}

type UIGitExecutionState struct {
	Configured string            `json:"configuredExecutable"`
	Active     gitread.Executor  `json:"active"`
	Verified   bool              `json:"verified"`
	Candidate  string            `json:"candidateExecutable"`
	Mode       string            `json:"mode"`
	Probe      *gitread.Executor `json:"probe,omitempty"`
	Loading    bool              `json:"loading"`
	Error      string            `json:"error,omitempty"`
}

func (a *App) gitUIState() UIGitExecutionState {
	var probe *gitread.Executor
	if a.git.probe != nil {
		x := *a.git.probe
		probe = &x
	}
	return UIGitExecutionState{Configured: a.prefs.GitExecutable, Active: a.gitExecutor(), Verified: a.git.active != nil && a.git.active.Executable == a.prefs.GitExecutable, Candidate: a.git.candidate, Mode: a.git.mode, Probe: probe, Loading: a.git.job.Busy, Error: a.git.job.Err}
}
