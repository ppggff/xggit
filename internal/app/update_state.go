package app

import (
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/selfupdate"
)

const (
	updateCheckUpToDate  = "up_to_date"
	updateCheckAvailable = "update_available"
	updateCheckFailed    = "failed"
)

// Detached display values for the settings, panel and installed update state.
type UIUpdateState struct {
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

func updateDisplayVersion(version, build string) string {
	if build == "" {
		return version
	}
	return version + " (" + build + ")"
}

func (a *App) updateUIState() UIUpdateState {
	u := &a.updates
	t := u.transaction
	done, total := a.updateProgressValues()
	v := UIUpdateState{LocalRejected: u.localRejected, SwapOnExit: u.swapArmed(), HealthChecking: u.health != nil, HealthError: u.healthError, RecoveryError: u.revealJob.err, RecoveryRevealing: u.revealJob.busy, Token: a.updateProjectionToken(), CancelToken: a.updateCancelToken(), CancelRequested: a.updateCancellationPending(), Configured: buildinfo.Feed != "" && buildinfo.PublicKey != "", Unavailable: u.unavailable, Phase: t.Phase, TransactionID: t.ID, From: t.From, Version: t.Version, FromBuild: t.FromBuild, Build: t.Build, Pending: selfupdate.Pending(t.Phase) || t.CanConfirm(buildinfo.Version), RecoveryAvailable: u.manager != nil && selfupdate.RecoveryAvailable(t), Checking: u.job.busy && !u.installing, Installing: u.job.busy && u.installing, Downloaded: done, Total: total, Error: u.job.err}
	if u.manager == nil && v.Unavailable == "" {
		v.Unavailable = a.tr("更新存储暂不可用")
	}
	if v.Error == "" {
		v.Error = t.Error
	}
	if u.candidate != nil {
		v.Candidate, v.CandidateBuild = u.candidate.Version, u.candidate.Build
	}
	v.AutomaticChecks = !a.prefs.AutoUpdateChecksDisabled
	v.CheckIntervalHours = updateCheckIntervalHours(a.prefs.AutoUpdateCheckIntervalHours)
	if latest := u.checks.saved.latestCheck(); !latest.At.IsZero() {
		v.LatestCheckAt = latest.At.Format(time.RFC3339Nano)
		v.LatestCheckOutcome, v.LatestCheckVersion = latest.Outcome, latest.Version
	}
	v.AvailableVersion = a.updateAvailableVersion()
	if last := u.checks.saved.LastSuccess; !last.IsZero() {
		v.LastCheckedAt = last.UTC().Format(time.RFC3339Nano)
	}
	return v
}
