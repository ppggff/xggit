package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/durablefile"
	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

const (
	updateStartupWait       = 10 * time.Second
	defaultUpdateCheckHours = 24
	updateRetryWait         = time.Hour
	updateBusyWait          = time.Minute
)

var updateCheckIntervals = []int{1, 6, 12, defaultUpdateCheckHours, 48, 168}

func updateCheckIntervalHours(hours int) int {
	if slices.Contains(updateCheckIntervals, hours) {
		return hours
	}
	return defaultUpdateCheckHours
}

type updateCheckSummary struct {
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
	Version string    `json:"version,omitempty"`
}

type savedUpdateCheck struct {
	LastSuccess      time.Time          `json:"lastSuccess"`
	RunningVersion   string             `json:"runningVersion"`
	AvailableVersion string             `json:"availableVersion,omitempty"`
	Announced        []string           `json:"announced,omitempty"`
	LastCheck        updateCheckSummary `json:"lastCheck,omitzero"`
}

func (s savedUpdateCheck) latestCheck() updateCheckSummary {
	if !s.LastCheck.At.IsZero() || s.LastSuccess.IsZero() {
		return s.LastCheck
	}
	return successfulUpdateCheck(s.LastSuccess, s.AvailableVersion)
}

func successfulUpdateCheck(now time.Time, version string) updateCheckSummary {
	outcome := updateCheckUpToDate
	if version != "" {
		outcome = updateCheckAvailable
	}
	return updateCheckSummary{At: now.UTC(), Outcome: outcome, Version: version}
}

type automaticUpdateChecks struct {
	saved      savedUpdateCheck
	path       string
	started    bool
	timer      *time.Timer
	timerHours int
	generation uint64
	startAfter time.Time
	retryAfter time.Time
	inbox      os.FileInfo
}

func (a *App) loadUpdateChecks(stateDir string) {
	if buildinfo.Feed == "" || buildinfo.PublicKey == "" {
		return
	}
	key := sha256.Sum256([]byte(buildinfo.Channel + "\n" + buildinfo.Feed))
	state := &a.updates.checks
	state.path = filepath.Join(stateDir, "updates", fmt.Sprintf("checks-%x.json", key[:]))
	if data, err := os.ReadFile(state.path); err == nil {
		var saved savedUpdateCheck
		if json.Unmarshal(data, &saved) == nil {
			state.saved = saved
		}
	}
}

func (a *App) updateAvailableVersion() string {
	if offer := a.updates.candidate; offer != nil {
		return offer.Version
	}
	saved := a.updates.checks.saved
	if saved.RunningVersion == buildinfo.Version && saved.AvailableVersion != buildinfo.Version && selfupdate.ValidVersion(saved.AvailableVersion) {
		return saved.AvailableVersion
	}
	return ""
}

// Download authority belongs to the process-local offer returned by the checker.
func (a *App) recordUpdateCheck(now time.Time, version string, allowNotice bool) {
	state := &a.updates.checks
	next := state.saved
	next.LastSuccess, next.RunningVersion, next.AvailableVersion = now, buildinfo.Version, version
	next.LastCheck = successfulUpdateCheck(now, version)
	noticeVersion := version
	if offer := a.updates.candidate; offer != nil && offer.Version == version {
		noticeVersion = updateDisplayVersion(version, offer.Build)
		// The inbox is mutable. Keep its historical check result, but never
		// restore a local availability badge without a live verified offer.
		if offer.Build != "" {
			next.AvailableVersion = ""
		}
	}
	announce := version != "" && allowNotice && state.path != "" && !slices.Contains(next.Announced, noticeVersion)
	if announce {
		next.Announced = append(slices.Clone(next.Announced), noticeVersion)
	}
	state.retryAfter = time.Time{}
	if err := state.write(next); err != nil {
		// Retry recording the announcement on a later check before showing it.
		next.Announced = state.saved.Announced
		announce = false
	}
	state.saved = next
	if state.timer != nil {
		a.stopAutomaticUpdateChecks()
		a.reconcileAutomaticUpdateChecks()
	}
	if announce {
		a.notices.feedback = a.notices.record(updateNoticeKind, noticeVersion, now)
	}
}

func (a *App) recordUpdateCheckFailure(now time.Time) {
	state := &a.updates.checks
	state.saved.LastCheck = updateCheckSummary{At: now.UTC(), Outcome: updateCheckFailed}
	_ = state.write(state.saved)
}

func (state *automaticUpdateChecks) write(saved savedUpdateCheck) error {
	if state.path == "" {
		return nil
	}
	data, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	return durablefile.Write(state.path, "", data)
}

func (a *App) startAutomaticUpdateChecks() {
	state := &a.updates.checks
	state.started = true
	state.startAfter = time.Now().Add(updateStartupWait)
	a.reconcileAutomaticUpdateChecks()
}

func (a *App) stopAutomaticUpdateChecks() {
	state := &a.updates.checks
	state.generation++
	if state.timer != nil {
		state.timer.Stop()
		state.timer = nil
	}
}

func (a *App) automaticUpdateChecksEnabled() bool {
	return a.updates.checks.started && !a.closing && !a.prefs.AutoUpdateChecksDisabled &&
		(a.win != nil || a.uiPost != nil) &&
		a.updates.manager != nil && a.updates.unavailable == "" &&
		buildinfo.Feed != "" && buildinfo.PublicKey != ""
}

func (a *App) automaticUpdateDelay(now time.Time) time.Duration {
	state := &a.updates.checks
	delay := max(state.startAfter.Sub(now), state.retryAfter.Sub(now), 0)
	if last := state.saved.LastSuccess; state.saved.RunningVersion == buildinfo.Version && !last.After(now) {
		interval := time.Duration(updateCheckIntervalHours(a.prefs.AutoUpdateCheckIntervalHours)) * time.Hour
		delay = max(delay, last.Add(interval).Sub(now))
	}
	return delay
}

func (a *App) reconcileAutomaticUpdateChecks() {
	if !a.automaticUpdateChecksEnabled() {
		a.stopAutomaticUpdateChecks()
		return
	}
	state := &a.updates.checks
	hours := updateCheckIntervalHours(a.prefs.AutoUpdateCheckIntervalHours)
	if state.timer != nil {
		if state.timerHours == hours {
			return
		}
		a.stopAutomaticUpdateChecks()
	}
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	state.generation++
	generation := state.generation
	state.timerHours = hours
	state.timer = time.AfterFunc(a.automaticUpdateDelay(time.Now()), func() {
		post(func() {
			if a.updates.checks.generation != generation || !a.automaticUpdateChecksEnabled() {
				return
			}
			a.updates.checks.timer = nil
			a.runAutomaticUpdateCheck(time.Now())
			a.reconcileAutomaticUpdateChecks()
		})
	})
}

func (a *App) runAutomaticUpdateCheck(now time.Time) {
	if !a.automaticUpdateChecksEnabled() || a.automaticUpdateDelay(now) > 0 {
		return
	}
	state := &a.updates.checks
	if a.restartPending() || (a.resume != nil && a.resume.panels != nil) || a.updateCommandDisabled("updates.check") != "" {
		state.retryAfter = now.Add(updateBusyWait)
		return
	}
	state.retryAfter = now.Add(updateRetryWait)
	a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "updates.check", Source: "internal", automaticUpdate: true})
}

func (a *App) maintainLocalUpdateInbox() {
	if !a.automaticUpdateChecksEnabled() || a.restartPending() || a.resume != nil && a.resume.panels != nil ||
		a.updateCommandDisabled("updates.check") != "" {
		return
	}
	next, err := os.Lstat(updateexec.LocalInboxManifest(a.updates.manager.Metadata().StateDir))
	if err != nil && !os.IsNotExist(err) {
		return
	}
	previous := a.updates.checks.inbox
	if next == nil && previous == nil || next != nil && previous != nil &&
		os.SameFile(previous, next) && previous.Size() == next.Size() && previous.ModTime() == next.ModTime() {
		return
	}
	if result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "updates.check", Source: "internal", automaticUpdate: true}); result.Status == "accepted" {
		a.updates.checks.inbox = next
	}
}
