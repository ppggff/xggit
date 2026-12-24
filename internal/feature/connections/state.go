// Package connections runs what decides how xggit reaches Git: the program on
// this computer, the SSH servers, and the profiles that repositories share.
package connections

import (
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// State is what the user has typed and what testing has found. Methods that
// change something return a copy.
type State struct {
	form    Form
	session uint64 // of the SSH window; it changes when the window opens or closes
	opening uint64 // generation of the task that opens a repository for the window

	server tested
	git    program
	check  *Check
}

// Form is the window that opens a repository over SSH. Its order is part of the
// tokens that callers keep.
type Form struct {
	Open bool
	connectionform.Address
}

// server is an SSH server and the programs to use there. What a connection to it
// needs while it runs is no part of the state.
type server struct {
	host, user           string
	port                 int
	git, python, adapter string
}

func serverOf(c gitread.SSHConfig) server {
	return server{c.Host, c.User, c.Port, c.Git, c.Python, c.Adapter}
}

func (s server) config() gitread.SSHConfig {
	return gitread.SSHConfig{Host: s.host, User: s.user, Port: s.port, Git: s.git, Python: s.python, Adapter: s.adapter}
}

// tested is the last SSH server that was tried.
type tested struct {
	at         server
	found      *gitread.Capabilities // nil until it has answered
	fromWindow bool
}

// program is the Git program that was tried last, and the one in use.
type program struct {
	mode      string // why it was tried: startup, probe, configure or settings
	candidate string
	found     *installed // nil until it has answered
	used      *installed
}

// installed is a Git program that has answered.
type installed struct{ executable, path, version string }

func (v installed) executor() gitread.Executor {
	return gitread.Executor{Executable: v.executable, Path: v.path, Version: v.version}
}

// Check is the last shared profile that has been verified.
type Check struct{ Kind, Target, Version string }

// SavedWindow is the state in the workspace file.
type SavedWindow struct{ SSH Form }

var saved = feature.NewPart("AppSavedPanels", Restore)

func (s State) Save() SavedWindow { return SavedWindow{SSH: s.form} }

// Restore starts a session with a saved state.
func Restore(v SavedWindow) State { return State{}.restored(v) }

func (s State) restored(v SavedWindow) State {
	s.form = v.SSH
	return s
}

func (s State) Form() Form      { return s.form }
func (s State) Open() bool      { return s.form.Open }
func (s State) Session() uint64 { return s.session }

// Prepared is the form as the window opens with it.
func (s State) Prepared() Form {
	f := s.form
	f.Open = true
	if f.Adapter == "" && f.Host == "" && f.Path == "" {
		f.Adapter = "ssh-native"
	}
	if f.Git == "" {
		f.Git = "git"
	}
	if f.Python == "" {
		f.Python = "python3"
	}
	return f
}

// WithWindow shows a form, or hides it, in a session of its own.
func (s State) WithWindow(f Form, session uint64) State {
	s.form, s.session = f, session
	return s
}

// WithForm changes what has been typed.
func (s State) WithForm(f Form) State {
	s.form = f
	return s
}

// With fills fields of the form.
func (f Form) With(fields []cmdexec.FormField) (Form, error) {
	for _, field := range fields {
		value := map[string]*string{"host": &f.Host, "path": &f.Path, "user": &f.User, "port": &f.Port, "git": &f.Git, "python": &f.Python, "adapter": &f.Adapter}[field.Name]
		if value == nil {
			return f, fmt.Errorf("未知或重复的草稿字段：%s", field.Name)
		}
		if field.Name == "adapter" && !slices.Contains([]string{"", "ssh-native", "ssh-helper"}, field.Value) {
			return f, fmt.Errorf("SSH 策略无效")
		}
		*value = field.Value
	}
	return f, nil
}

// Opening is the task that opens a repository for the window.
func (s State) Opening() uint64 { return s.opening }

func (s State) WithOpening(generation uint64) State {
	s.opening = generation
	return s
}

// Executor runs the configured program. Once that has been verified it is known
// where it is and which version it has.
func (s State) Executor(configured string) gitread.Executor {
	if s.verified(configured) {
		return s.git.used.executor()
	}
	return gitread.Executor{Executable: configured}
}

func (s State) verified(configured string) bool {
	return s.git.used != nil && s.git.used.executable == configured
}

// Check is the last profile that has been verified, or nil.
func (s State) Check() *Check { return clone(s.check) }

func (s State) checked(v *Check) State {
	s.check = v
	return s
}

// trying starts to verify a program.
func (s State) trying(mode, candidate string) State {
	s.git.mode, s.git.candidate, s.git.found = mode, candidate, nil
	return s
}

// tried has verified the program that runs as configured, or another one.
func (s State) tried(info gitread.Executor, configured string) State {
	s.git.found = &installed{info.Executable, info.Path, info.Version}
	if info.Executable == configured {
		s.git.used = s.git.found
	}
	return s
}

// ForgetProgram leaves out what the last test found.
func (s State) ForgetProgram() State {
	s.git.found = nil
	return s
}

func (s State) connecting(cfg gitread.SSHConfig, fromWindow bool) State {
	s.server = tested{at: serverOf(cfg), fromWindow: fromWindow}
	return s
}

func (s State) connected(info gitread.Capabilities) State {
	s.server.found = &info
	return s
}

func clone[T any](v *T) *T {
	if v == nil {
		return nil
	}
	x := *v
	return &x
}
