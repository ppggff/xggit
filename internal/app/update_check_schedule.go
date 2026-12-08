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
)

const (
	updateStartupWait = 10 * time.Second
	updateCheckPeriod = 24 * time.Hour
	updateRetryWait   = time.Hour
	updateBusyWait    = time.Minute
)

type savedUpdateCheck struct {
	LastSuccess      time.Time `json:"lastSuccess"`
	RunningVersion   string    `json:"runningVersion"`
	AvailableVersion string    `json:"availableVersion,omitempty"`
	Announced        []string  `json:"announced,omitempty"`
}

type automaticUpdateChecks struct {
	saved      savedUpdateCheck
	path       string
	started    bool
	timer      *time.Timer
	generation uint64
	startAfter time.Time
	retryAfter time.Time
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

// Only a real successful command updates the stored summary. Download
// authority belongs to the process-local offer returned by the checker.
func (a *App) recordUpdateCheck(now time.Time, version string, allowNotice bool) {
	state := &a.updates.checks
	next := state.saved
	next.LastSuccess, next.RunningVersion, next.AvailableVersion = now, buildinfo.Version, version
	announce := version != "" && allowNotice && state.path != "" && !slices.Contains(next.Announced, version)
	if announce {
		next.Announced = append(slices.Clone(next.Announced), version)
	}
	state.retryAfter = time.Time{}
	if state.path != "" {
		data, err := json.Marshal(next)
		if err == nil {
			err = durablefile.Write(state.path, "", data)
		}
		if err != nil {
			// Keep the successful result in this session. Retry recording the
			// announcement on a later check before showing it to the user.
			next.Announced = state.saved.Announced
			announce = false
		}
	}
	state.saved = next
	if announce {
		a.notices.feedback = a.notices.record(updateNoticeKind, version, now)
	}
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
		delay = max(delay, last.Add(updateCheckPeriod).Sub(now))
	}
	return delay
}

func (a *App) reconcileAutomaticUpdateChecks() {
	if !a.automaticUpdateChecksEnabled() {
		a.stopAutomaticUpdateChecks()
		return
	}
	state := &a.updates.checks
	if state.timer != nil {
		return
	}
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	state.generation++
	generation := state.generation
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
