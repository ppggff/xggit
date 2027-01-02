// Package updates checks for new versions, installs them, shows the recovery
// tool of the last one and confirms that a new version works.
package updates

import (
	"xggit/internal/buildinfo"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/selfupdate"
)

// State is the update window and what is known about the last installation. It
// is not saved: the journal of the installation is, and the window is closed
// or open as the workspace says.
type State struct {
	open          bool
	session       uint64
	actionSession uint64 // the window that actionError belongs to
	actionError   string

	unavailable string
	other       selfupdate.OtherInstallationError // the installation that unavailable is about, if any
	transaction selfupdate.Transaction
	staged      string // transaction handed to the runtime by this process
	installing  bool

	confirmed   bool // this run has tried to confirm its version
	healthError string
}

func (s State) Open() bool                          { return s.open }
func (s State) Session() uint64                     { return s.session }
func (s State) Unavailable() string                 { return s.unavailable }
func (s State) Transaction() selfupdate.Transaction { return s.transaction }
func (s State) Installing() bool                    { return s.installing }
func (s State) HealthError() string                 { return s.healthError }
func (s State) Confirmed() bool                     { return s.confirmed }

// SwapArmed reports an update that this process installs when it quits.
func (s State) SwapArmed() bool {
	return s.transaction.AwaitingSwap() && s.staged != "" && s.staged == s.transaction.ID
}

// Pending reports an installation that has not been completed or confirmed.
func (s State) Pending() bool {
	return selfupdate.Pending(s.transaction.Phase) || s.transaction.CanConfirm(buildinfo.Version)
}

// WithOpen opens or closes the window as another session.
func (s State) WithOpen(open bool, session uint64) State {
	s.open, s.session = open, session
	return s
}

// WithActionError keeps why a control of a window was refused, or "".
func (s State) WithActionError(session uint64, message string) State {
	s.actionSession, s.actionError = session, message
	return s
}

func (s State) WithUnavailable(reason string) State {
	s.unavailable, s.other = reason, selfupdate.OtherInstallationError{}
	return s
}

func (s State) withOther(other selfupdate.OtherInstallationError) State {
	s.other = other
	return s
}

// unavailableText is the reason with the installation it is about.
func (s State) unavailableText(text func(string) string) string {
	if s.other.Target == "" {
		return text(s.unavailable)
	}
	return text(s.unavailable) + " · " + s.other.Target
}

func (s State) WithTransaction(t selfupdate.Transaction) State {
	s.transaction = t
	return s
}

func (s State) WithInstalling(installing bool) State {
	s.installing = installing
	return s
}

// WithStaged records that this process hands over the transaction id.
func (s State) WithStaged(id string) State {
	s.staged = id
	return s
}

// WithConfirmation records that this run has tried, and why it failed, or "".
func (s State) WithConfirmation(problem string) State {
	s.confirmed, s.healthError = true, problem
	return s
}

// SavedPanel only remembers visibility. The transaction comes from its
// journal, and the next window session is allocated by the current process.
type SavedPanel struct{ Updates bool }

func (s State) Save() SavedPanel            { return SavedPanel{s.open} }
func RestorePanel(v SavedPanel) State       { return State{}.Restored(v) }
func (s State) Restored(v SavedPanel) State { return s.WithOpen(v.Updates, s.session+1) }

func (s State) WindowFact() *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "updates", Visible: s.Open(), Session: s.Session(), Key: cmdkernel.Key(s.Transaction())}
}
