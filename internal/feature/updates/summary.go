package updates

import (
	"time"

	"xggit/internal/selfupdate"
	"xggit/internal/updatecheck"
)

// Summary is the answer of ui.state about updates.
type Summary struct {
	LocalRejected      bool   `json:"localRejected,omitempty"`
	AutomaticChecks    bool   `json:"automaticChecks"`
	CheckIntervalHours int    `json:"checkIntervalHours"`
	LatestCheckAt      string `json:"latestCheckAt,omitempty"`
	LatestCheckOutcome string `json:"latestCheckOutcome,omitempty"`
	LatestCheckVersion string `json:"latestCheckVersion,omitempty"`
	LastCheckedAt      string `json:"lastCheckedAt,omitempty"`
	AvailableVersion   string `json:"availableVersion,omitempty"`

	SwapOnExit        bool   `json:"swapOnExit"`
	HealthChecking    bool   `json:"healthChecking"`
	HealthError       string `json:"healthError,omitempty"`
	RecoveryError     string `json:"recoveryError,omitempty"`
	RecoveryRevealing bool   `json:"recoveryRevealing"`
	CancelToken       string `json:"cancelToken,omitempty"`
	CancelRequested   bool   `json:"cancelRequested"`
	Token             string `json:"token"`
	Configured        bool   `json:"configured"`
	Unavailable       string `json:"unavailable,omitempty"`
	Phase             string `json:"phase,omitempty"`
	TransactionID     string `json:"transactionId,omitempty"`
	From              string `json:"from,omitempty"`
	Version           string `json:"version,omitempty"`
	Candidate         string `json:"candidate,omitempty"`
	CandidateBuild    string `json:"candidateBuild,omitempty"`
	Pending           bool   `json:"pending"`
	FromBuild         string `json:"fromBuild,omitempty"`
	Build             string `json:"build,omitempty"`
	RecoveryAvailable bool   `json:"recoveryAvailable"`
	Checking          bool   `json:"checking"`
	Installing        bool   `json:"installing"`
	Downloaded        int64  `json:"downloaded"`
	Total             int64  `json:"total"`
	Error             string `json:"error,omitempty"`
}

func (u *Engine) Summary(h Host) Summary {
	run, now, t := h.Run(), h.Environment(), u.State.transaction
	done, total := u.control.Progress()
	v := Summary{
		LocalRejected: u.control.LocalRejected(), SwapOnExit: u.State.SwapArmed(), HealthChecking: u.Confirming(), HealthError: u.State.healthError,
		RecoveryError: u.reveal.Err, RecoveryRevealing: u.reveal.Busy, Token: u.Token(run), CancelToken: u.TaskToken(run), CancelRequested: u.control.CancelRequested(),
		Configured: configured(), Unavailable: u.State.unavailableText(h.Text), Phase: t.Phase, TransactionID: t.ID, From: t.From, Version: t.Version, FromBuild: t.FromBuild, Build: t.Build,
		Pending: u.State.Pending(), RecoveryAvailable: u.manager != nil && selfupdate.RecoveryAvailable(t),
		Checking: u.task.Busy && !u.State.installing, Installing: u.InstallRunning(), Downloaded: done, Total: total, Error: u.task.Err,
		AutomaticChecks: now.Automatic, CheckIntervalHours: updatecheck.Hours(now.Hours), AvailableVersion: u.AvailableVersion(),
	}
	if u.manager == nil && v.Unavailable == "" {
		v.Unavailable = h.Text("更新存储暂不可用")
	}
	if v.Error == "" {
		v.Error = t.Error
	}
	if offer, ok := u.control.Available(); ok {
		v.Candidate, v.CandidateBuild = offer.Version, offer.Build
	}
	if latest := u.checks.Latest(); !latest.At.IsZero() {
		v.LatestCheckAt = latest.At.Format(time.RFC3339Nano)
		v.LatestCheckOutcome, v.LatestCheckVersion = latest.Outcome, latest.Version
	}
	if last := u.checks.LastSuccess(); !last.IsZero() {
		v.LastCheckedAt = last.UTC().Format(time.RFC3339Nano)
	}
	return v
}
