package updatecheck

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
	StartupWait = 10 * time.Second
	RetryWait   = time.Hour
	BusyWait    = time.Minute
)

// Schedule holds the check history and the single pending timer. All methods
// run on the owner thread; timer callbacks return there through post.
type Schedule struct {
	saved      Record
	path       string
	started    bool
	timer      *time.Timer
	timerHours int
	generation uint64
	startAfter time.Time
	retryAfter time.Time
	inbox      os.FileInfo
}

// Load reads the record for the configured feed. A build without a feed keeps
// no record.
func (s *Schedule) Load(stateDir string) {
	if buildinfo.Feed == "" || buildinfo.PublicKey == "" {
		return
	}
	key := sha256.Sum256([]byte(buildinfo.Channel + "\n" + buildinfo.Feed))
	s.path = filepath.Join(stateDir, "updates", fmt.Sprintf("checks-%x.json", key[:]))
	if data, err := os.ReadFile(s.path); err == nil {
		var saved Record
		if json.Unmarshal(data, &saved) == nil {
			s.Restore(saved)
		}
	}
}

// Restore replaces the history in memory without writing it.
func (s *Schedule) Restore(saved Record) { s.saved = saved }

func (s *Schedule) Latest() Summary        { return s.saved.latest() }
func (s *Schedule) LastSuccess() time.Time { return s.saved.LastSuccess }

// AvailableVersion returns the remembered version while it still applies to the
// running build. It is a reminder only and grants no download authority.
func (s *Schedule) AvailableVersion() string {
	if s.saved.RunningVersion == buildinfo.Version && s.saved.AvailableVersion != buildinfo.Version && selfupdate.ValidVersion(s.saved.AvailableVersion) {
		return s.saved.AvailableVersion
	}
	return ""
}

// RecordSuccess saves a finished check and returns the version to announce, or
// an empty string when there is nothing new to say. A pending timer keeps its
// old due time, so the caller must Stop and Arm again.
func (s *Schedule) RecordSuccess(now time.Time, version, build string, announce bool) string {
	next := s.saved
	next.LastSuccess, next.RunningVersion, next.AvailableVersion = now, buildinfo.Version, version
	next.LastCheck = succeeded(now, version)
	if build != "" {
		// The inbox is mutable. Keep its historical check result, but never
		// restore a local availability badge without a live verified offer.
		next.AvailableVersion = ""
	}
	notice := DisplayVersion(version, build)
	announce = announce && version != "" && s.path != "" && !slices.Contains(next.Announced, notice)
	if announce {
		next.Announced = append(slices.Clone(next.Announced), notice)
	}
	s.retryAfter = time.Time{}
	if err := s.write(next); err != nil {
		// Retry recording the announcement on a later check before showing it.
		next.Announced = s.saved.Announced
		announce = false
	}
	s.saved = next
	if !announce {
		return ""
	}
	return notice
}

// RecordFailure saves a failed check without losing the last success.
func (s *Schedule) RecordFailure(now time.Time) {
	s.saved.LastCheck = Summary{At: now.UTC(), Outcome: Failed}
	_ = s.write(s.saved)
}

func (s *Schedule) write(saved Record) error {
	if s.path == "" {
		return nil
	}
	data, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	return durablefile.Write(s.path, "", data)
}

// Start allows automatic checks once the startup wait has passed.
func (s *Schedule) Start(now time.Time) {
	s.started = true
	s.startAfter = now.Add(StartupWait)
}

func (s *Schedule) Started() bool { return s.started }

// Defer blocks automatic checks until now plus wait.
func (s *Schedule) Defer(now time.Time, wait time.Duration) { s.retryAfter = now.Add(wait) }

// Delay returns how long to wait before the next automatic check.
func (s *Schedule) Delay(now time.Time, hours int) time.Duration {
	delay := max(s.startAfter.Sub(now), s.retryAfter.Sub(now), 0)
	if last := s.saved.LastSuccess; s.saved.RunningVersion == buildinfo.Version && !last.After(now) {
		delay = max(delay, last.Add(time.Duration(Hours(hours))*time.Hour).Sub(now))
	}
	return delay
}

// Arm starts the timer, keeping a pending one that already uses this interval.
// When it expires, fire runs through post unless the timer was replaced or
// enabled now reports false.
func (s *Schedule) Arm(hours int, post func(func()), enabled func() bool, fire func()) {
	hours = Hours(hours)
	if s.timer != nil {
		if s.timerHours == hours {
			return
		}
		s.Stop()
	}
	s.generation++
	generation := s.generation
	s.timerHours = hours
	s.timer = time.AfterFunc(s.Delay(time.Now(), hours), func() {
		post(func() {
			if s.generation != generation || !enabled() {
				return
			}
			s.timer = nil
			fire()
		})
	})
}

// Armed returns the pending timer's interval.
func (s *Schedule) Armed() (hours int, armed bool) { return s.timerHours, s.timer != nil }

// Stop cancels the pending timer and rejects a callback already on its way.
func (s *Schedule) Stop() {
	s.generation++
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

// InboxChange compares the local manifest with the last accepted one.
func (s *Schedule) InboxChange(manifest string) (os.FileInfo, bool) {
	next, err := os.Lstat(manifest)
	if err != nil && !os.IsNotExist(err) {
		return nil, false
	}
	if next == nil || s.inbox == nil {
		return next, next != nil || s.inbox != nil
	}
	same := os.SameFile(s.inbox, next) && s.inbox.Size() == next.Size() && s.inbox.ModTime().Equal(next.ModTime())
	return next, !same
}

// AcceptInbox remembers a manifest once its check has been accepted.
func (s *Schedule) AcceptInbox(info os.FileInfo) { s.inbox = info }
