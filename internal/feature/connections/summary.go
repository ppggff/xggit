package connections

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// ProgramSummary names in receipts what runs Git, and what was tested.
type ProgramSummary struct {
	Configured      string `json:"configuredExecutable"`
	Candidate       string `json:"candidateExecutable"`
	Path            string `json:"verifiedPath,omitempty"`
	Version         string `json:"verifiedVersion,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	AppliedKey      string `json:"appliedSettingsKey,omitempty"`
	DraftKey        string `json:"draftKey,omitempty"`
	SettingsSession uint64 `json:"settingsSession"`
	DialogSession   uint64 `json:"dialogSession"`
	SettingsVisible bool   `json:"settingsVisible"`
}

// ProfileSummary names a shared profile in receipts.
type ProfileSummary struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	Key          string `json:"key"`
	AppliedKey   string `json:"appliedKey,omitempty"`
	Endpoint     string `json:"endpoint,omitempty"`
	ConnectionID string `json:"connectionId,omitempty"`
	Version      string `json:"verifiedVersion,omitempty"`
	Exists       bool   `json:"exists"`
	Completed    int    `json:"completed"`
	Total        int    `json:"total"`
}

// ServerSummary names a remembered SSH server in receipts.
type ServerSummary struct {
	Endpoint string `json:"endpoint"`
	Key      string `json:"key"`
	Exists   bool   `json:"exists"`
}

var (
	ServerFact  = cmdkernel.NewFact[ServerSummary](10, "sshConnection")
	ProfileFact = cmdkernel.NewFact[ProfileSummary](140, "profile")
	ProgramFact = cmdkernel.NewFact[ProgramSummary](160, "executionConfiguration")
)

func programTarget(s ProgramSummary) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{ProgramFact.Of(&s)}}
}

// Describe summarizes the program in use and the one that was tested last.
func Describe(h Host) ProgramSummary {
	return h.Connections().State.program(currentSettings(h))
}

// The settings may be applied by a separate commit after a successful probe.
// Observe the whole form once so each pair of facts uses the same draft.
func currentSettings(h Host) settingsIdentity {
	settings := h.Settings()
	form := settings.Form()
	return settingsIdentity{program: settings.Git(), applied: settings.Key(), form: form}
}

func (s State) program(settings settingsIdentity) ProgramSummary {
	form := settings.form
	v := ProgramSummary{Configured: settings.program, Candidate: s.git.candidate, AppliedKey: settings.applied, DraftKey: form.Key, SettingsSession: form.Session, DialogSession: s.session, SettingsVisible: form.Open}
	if found := s.git.found; found != nil {
		v.Path, v.Version = found.path, found.version
	}
	return v
}

// describeServer names the server that was tested last instead of a program.
func describeServer(h Host) ProgramSummary {
	return h.Connections().State.serverSummary(currentSettings(h))
}

func (s State) serverSummary(settings settingsIdentity) ProgramSummary {
	v, server := s.program(settings), s.server
	v.Candidate, v.Path, v.Version = "", "", ""
	if server.at != (connectionform.Server{}) {
		v.Endpoint = server.at.Config().ID()
	}
	if server.found != nil {
		v.Version = server.found.GitVersion
	}
	return v
}

func describeProfile(c repocatalog.Catalog, kind, id string) ProfileSummary {
	v := ProfileSummary{Kind: kind, ID: id}
	if kind == Connection {
		p, ok := c.Connections[id]
		v.Exists = ok
		if ok {
			v.Key, v.Endpoint = cmdkernel.Key(p), p.Endpoint()
		}
	} else {
		p, ok := c.Executions[id]
		v.Exists = ok
		if ok {
			v.Key = cmdkernel.Key(p)
		}
	}
	v.AppliedKey = v.Key
	return v
}

func describeSaved(servers map[string]gitread.SSHConfig, id string) ServerSummary {
	v := ServerSummary{Endpoint: id}
	if cfg, ok := servers[id]; ok {
		v.Key, v.Exists = cmdkernel.Key(Plain(cfg)), true
	}
	return v
}

// ProgramState is what queries show about the program that runs Git.
type ProgramState struct {
	Configured string            `json:"configuredExecutable"`
	Active     gitread.Executor  `json:"active"`
	Verified   bool              `json:"verified"`
	Candidate  string            `json:"candidateExecutable"`
	Mode       string            `json:"mode"`
	Probe      *gitread.Executor `json:"probe,omitempty"`
	Loading    bool              `json:"loading"`
	Error      string            `json:"error,omitempty"`
}

func (c *Engine) Program(configured string) ProgramState {
	s := c.State
	v := ProgramState{Configured: configured, Active: s.Executor(configured), Verified: s.verified(configured), Candidate: s.git.candidate, Mode: s.git.mode, Loading: c.git.Busy, Error: c.git.Err}
	if s.git.found != nil {
		found := s.git.found.executor()
		v.Probe = &found
	}
	return v
}

// Tested is the server that was tried last, and what it answered, if it did.
func (s State) Tested() (gitread.SSHConfig, *gitread.Capabilities) {
	return s.server.at.Config(), clone(s.server.found)
}
