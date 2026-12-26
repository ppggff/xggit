package history

import (
	"context"
	"errors"
	"regexp"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

// Tracker retains only the current search and pending movement. Native
// focus, in-flight work and timer lifetime are managed by the page host.
type Tracker struct {
	index                       *gitread.HistoryIndex
	key, failure, pending, step string
	stopped                     bool
	due                         time.Time
	result                      *Matches
	message                     *regexp.Regexp
	progress                    *gitread.HistoryProgress
}

func Track(key string, index *gitread.HistoryIndex, subject *regexp.Regexp, now time.Time) Tracker {
	return Tracker{key: key, index: index, message: subject, due: now.Add(140 * time.Millisecond)}
}
func Canceled(key string) Tracker                    { return Tracker{key: key, stopped: true} }
func (v Tracker) Key() string                        { return v.key }
func (v Tracker) Failure() string                    { return v.failure }
func (v Tracker) Pending() string                    { return v.pending }
func (v Tracker) Step() string                       { return v.step }
func (v Tracker) Stopped() bool                      { return v.stopped }
func (v Tracker) Result() *Matches                   { return v.result }
func (v Tracker) Progress() *gitread.HistoryProgress { return v.progress }
func (v Tracker) Problem(task string) string {
	if v.failure != "" {
		return v.failure
	}
	return task
}
func (v Tracker) CanceledFor(key string) bool { return v.stopped && v.key == key && key != "" }
func (v Tracker) Matches(index *gitread.HistoryIndex, key string) bool {
	return v.index == index && v.key == key && key != ""
}
func (v Tracker) Owns(index *gitread.HistoryIndex, key, current string, enabled bool) bool {
	return enabled && v.Matches(index, key) && current == key
}
func (v Tracker) KeepCancellation(enabled bool, key string) bool {
	return enabled && v.CanceledFor(key)
}
func (v Tracker) Complete(index *gitread.HistoryIndex, key string) *Matches {
	if v.stopped || !v.Matches(index, key) {
		return nil
	}
	return v.result
}
func (v Tracker) WithIndex(i *gitread.HistoryIndex) Tracker       { v.index = i; return v }
func (v Tracker) WithProgress(p *gitread.HistoryProgress) Tracker { v.progress = p; return v }
func (v Tracker) WithDeadline(due time.Time) Tracker              { v.due = due; return v }
func (v Tracker) WithStep(step string) Tracker                    { v.step = step; return v }
func (v Tracker) WithTarget(id string) Tracker                    { v.pending = id; return v }
func (v Tracker) Failed(reason string) Tracker                    { v.failure = reason; return v }
func (v Tracker) Delivered(result *Matches) Tracker               { v.result = result; v.step = ""; return v }
func (v Tracker) WithoutMove() (Tracker, bool) {
	stop := v.pending != ""
	v.pending, v.step = "", ""
	return v, stop
}
func (v Tracker) NeedsPreview(s State, enrichment Enrichment, index *gitread.HistoryIndex, row int) bool {
	if v.message == nil || row < 0 || row >= s.Visible() {
		return false
	}
	co := *s.graph.Rows[row].Commit
	if v.result != nil && v.result.HasPreview(co.OID) {
		return false
	}
	return co.SummaryOnly && !v.message.MatchString(co.Subject()) && enrichment.Full(index, co).SummaryOnly
}
func (v Tracker) Candidates(s State, enrichment Enrichment, index *gitread.HistoryIndex) map[string]struct{} {
	if v.message == nil {
		return nil
	}
	var targets map[string]struct{}
	first := min(s.Visible(), max(0, s.Position().Row))
	for i := first; i < min(s.Visible(), first+32); i++ {
		if v.NeedsPreview(s, enrichment, index, i) {
			if targets == nil {
				targets = map[string]struct{}{}
			}
			targets[s.VisibleID(i)] = struct{}{}
		}
	}
	return targets
}
func (v Tracker) CanPreview(id, current string) bool {
	return v.pending == id && current == id && v.result != nil
}
func ReadPreview(ctx context.Context, repo *gitread.Repo, id string) (gitread.Commit, error) {
	rows, err := repo.CommitObjects(ctx, []string{id})
	if err != nil {
		return gitread.Commit{}, err
	}
	if len(rows) != 1 || rows[0].OID != id {
		return gitread.Commit{}, errors.New("定位目标信息已变化")
	}
	return rows[0], nil
}

// An empty draft retires the scan. A canceled search remains canceled
// across a refreshed index until its actual condition changes.
func (v Tracker) Reconcile(f workspacesnapshot.AppListFind, key string) (run, reset bool) {
	if !f.Enabled || f.Query == "" && f.Pinned == "" || key == "" {
		return false, v.key != ""
	}
	return !v.CanceledFor(key), false
}

type ScanAction uint8

const (
	Idle ScanAction = iota
	Await
	DropMove
	OpenTarget
	Wake
	ReadMatches
)

func (v Tracker) Advance(now time.Time, busy bool, taskError string) (ScanAction, time.Duration) {
	switch {
	case busy:
		return Await, 0
	case v.Problem(taskError) != "":
		return DropMove, 0
	case v.pending != "":
		return OpenTarget, 0
	case v.result != nil:
		return Idle, 0
	}
	if wait := v.due.Sub(now); wait > 0 {
		return Wake, wait
	}
	return ReadMatches, 0
}
func (v Tracker) Indexed() bool { return v.index != nil }

const (
	StaleProjection = "历史已变化，请重新定位"
	MissingHit      = "定位目标已离开历史范围"
)

func (v Tracker) WithPreview(row gitread.Commit) Tracker {
	v.result = v.result.WithPreview(row)
	return v
}
