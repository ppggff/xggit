// Package updatecheck owns when the application looks for updates and what it
// remembers about past checks. It never downloads, installs or runs commands.
package updatecheck

import (
	"slices"
	"time"
)

const (
	UpToDate  = "up_to_date"
	Available = "update_available"
	Failed    = "failed"

	DefaultHours = 24
)

var intervals = []int{1, 6, 12, DefaultHours, 48, 168}

// Intervals returns the supported check intervals in hours.
func Intervals() []int { return slices.Clone(intervals) }

// Hours returns a supported interval, using the default for any other value.
func Hours(hours int) int {
	if slices.Contains(intervals, hours) {
		return hours
	}
	return DefaultHours
}

// Summary describes one finished check.
type Summary struct {
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"`
	Version string    `json:"version,omitempty"`
}

// Record is the saved history for one channel and feed.
type Record struct {
	LastSuccess      time.Time `json:"lastSuccess"`
	RunningVersion   string    `json:"runningVersion"`
	AvailableVersion string    `json:"availableVersion,omitempty"`
	Announced        []string  `json:"announced,omitempty"`
	LastCheck        Summary   `json:"lastCheck,omitzero"`
}

// latest derives the summary for records saved before LastCheck existed.
func (r Record) latest() Summary {
	if !r.LastCheck.At.IsZero() || r.LastSuccess.IsZero() {
		return r.LastCheck
	}
	return succeeded(r.LastSuccess, r.AvailableVersion)
}

func succeeded(now time.Time, version string) Summary {
	outcome := UpToDate
	if version != "" {
		outcome = Available
	}
	return Summary{At: now.UTC(), Outcome: outcome, Version: version}
}

// DisplayVersion adds the build number that distinguishes local updates.
func DisplayVersion(version, build string) string {
	if build == "" {
		return version
	}
	return version + " (" + build + ")"
}
