package pages

import (
	"context"
	"xggit/internal/filecontent"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

// Matching an explicit open is stricter than finding a recent tab.
// Read presentation-specific facts only for that type of reader.
type ReaderMatch struct {
	SameKey, Visiting      bool
	ReusableFile, Explicit func() bool
	FileCount              int
	FileMode               func() string
}

func (s State) SameReader(candidate State, content *filecontent.Content, v ReaderMatch) bool {
	if !v.SameKey || v.Visiting {
		return false
	}
	if s.kind == pagekind.File {
		return v.ReusableFile()
	}
	if s.kind != pagekind.Compare {
		return true
	}
	if s.mode != candidate.mode {
		return false
	}
	if content != nil {
		if s.currentPath != candidate.currentPath {
			return false
		}
		if candidate.mode == 1 {
			return s.target.Comparison.New == content.Revision
		}
		return candidate.target.Comparison.Fixed()
	}
	if candidate.target.Comparison.Old != "" {
		return v.Explicit()
	}
	return (s.file.Mode == "160000") == (v.FileCount == 1 && v.FileMode() == "160000")
}
func (s State) MatchesContent(candidate State, content *filecontent.Content, same func(*filecontent.Content, bool) bool) bool {
	return s.sourceRev == content.Revision && s.sourcePath == content.Path && same(content, s.file.OldPath == candidate.file.OldPath)
}

// Fixed objects can be shared before their first read completes.
// Every arrival rechecks the installed document after waiting, even
// for immutable revisions. A live file always needs an exact match.
func MayWaitForReader(sameTarget bool, content *filecontent.Content, pending, document func() bool) bool {
	return sameTarget && (content == nil || historyread.FixedRevision(content.Revision) || !pending() && document())
}
func VerifyReader(sameTarget bool, content *filecontent.Content, document func() bool) bool {
	return sameTarget && (content == nil || document())
}
func (d PendingDetail[P]) ReadingPending(restoring, list, job, snapshot bool) bool {
	return restoring || list || d.PlacePending() || job || d.next.Selected || snapshot
}

// InspectReader runs on the UI thread. A parked snapshot may start its
// own read. Check the actual slot again after that synchronous transition.
type ReaderDecision struct {
	Wait    bool
	Blocked string
}

func (w ReadWindow) InspectReader(parked bool, busy func() bool, start func(), pending, available func() bool) ReaderDecision {
	if parked && !busy() {
		if !w.Mounted && !w.Posted {
			return ReaderDecision{Blocked: "此命令需要应用窗口"}
		}
		start()
	}
	if busy() {
		return ReaderDecision{Wait: true}
	}
	if pending() || !available() {
		return ReaderDecision{Blocked: "页面目标已变化，请重新选择"}
	}
	return ReaderDecision{}
}

// Only the signal channel crosses into the waiting worker. The reader
// remains owned by the original job even if this consumer goes away.
func WaitForReader(ctx context.Context, done <-chan error) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-done:
		return err
	}
}

// Arrival is applied with activation. An omitted side must not change
// the displayed document. Only explicit line jumps on the original page
// are recorded as repositioning rather than activation.
type Arrival struct {
	Side string
	Line int
}
type Reveal struct {
	Phase       string
	ShowDetails bool
	Preview     int
}

func (v Arrival) Reveal(same, patch bool) Reveal {
	out := Reveal{Phase: "activated", ShowDetails: v.Side != ""}
	if same && v.Line > 0 {
		out.Phase = "positioned"
	}
	if out.ShowDetails && (v.Side == "source" || !patch) {
		out.Preview = 1
	}
	return out
}

// A newly mounted candidate has no prior cursor to preserve. Only a
// source request forces preview when initially installing its content.
func (v Arrival) PrepareNew(hasContent bool, install func(source bool), position func() bool) bool {
	if !hasContent {
		return true
	}
	install(v.Side == "source")
	return position()
}
