package cmdkernel

import (
	"fmt"
	"slices"
)

// These values belong to the application-command kernel. Migrated commands
// expose detached targets/receipts through v1 results; none are persisted in
// the workspace schema.
type Owner struct {
	SourceID     string `json:"sourceId,omitempty"`
	RepoIdentity string `json:"repository,omitempty"`
	Worktree     string `json:"worktree,omitempty"`
	PageID       string `json:"pageId,omitempty"`
}

type Target struct {
	// What each feature reports about the target.
	Facts Facts `json:"-"`

	Reference string `json:"reference,omitempty"`
	// Only the history selection sets these three. They stay because every
	// receipt already writes the count.
	SelectionCount    int      `json:"selectionCount"`
	SelectionKey      string   `json:"selectionKey,omitempty"`
	CursorOID         string   `json:"cursor,omitempty"`
	Line              int      `json:"line,omitempty"`
	Revision          string   `json:"revision,omitempty"`
	DestinationPageID string   `json:"destinationPageId,omitempty"`
	Owner             Owner    `json:"owner"`
	ObjectIDs         []string `json:"commits,omitempty"`
	Path              string   `json:"path,omitempty"`
	Side              string   `json:"side,omitempty"`
}

func (t Target) Clone() Target {
	t.Facts, t.ObjectIDs = t.Facts.clone(), slices.Clone(t.ObjectIDs)
	return t
}

func (t Target) Equal(other Target) bool {
	return t.Facts.equal(other.Facts) && t.Owner == other.Owner && t.Reference == other.Reference && t.Path == other.Path && t.Side == other.Side && t.Line == other.Line && t.Revision == other.Revision && t.DestinationPageID == other.DestinationPageID && t.SelectionCount == other.SelectionCount && t.SelectionKey == other.SelectionKey && t.CursorOID == other.CursorOID && slices.Equal(t.ObjectIDs, other.ObjectIDs)
}

type RequestFence struct {
	Lane       string
	Generation uint64
}

// A guard is captured after a request claims its lanes. Configuration versions
// and global UI revisions deliberately do not participate in this guard.
type Guard struct {
	Owner           Owner
	SourceEpoch     uint64
	PageIncarnation uint64
	Requests        []RequestFence
}

func (g Guard) Clone() Guard {
	g.Requests = slices.Clone(g.Requests)
	return g
}

func (g Guard) validate() error {
	if (g.Owner.SourceID != "" || g.Owner.RepoIdentity != "" || g.Owner.Worktree != "") && g.SourceEpoch == 0 {
		return fmt.Errorf("missing source identity epoch")
	}
	if g.Owner.PageID != "" && g.PageIncarnation == 0 {
		return fmt.Errorf("missing page incarnation")
	}
	seen := make(map[string]bool, len(g.Requests))
	for _, request := range g.Requests {
		if request.Lane == "" || seen[request.Lane] {
			return fmt.Errorf("empty or duplicate request lane")
		}
		seen[request.Lane] = true
	}
	return nil
}

// The caller supplies a live snapshot on the state-owner thread. Missing lanes
// fail closed; extra, unrelated lanes do not invalidate this publication.
func (g Guard) Matches(live Guard) bool {
	if g.Owner != live.Owner || g.SourceEpoch != live.SourceEpoch || g.PageIncarnation != live.PageIncarnation || live.validate() != nil {
		return false
	}
	for _, expected := range g.Requests {
		if !slices.Contains(live.Requests, expected) {
			return false
		}
	}
	return true
}

type Effect struct {
	Kind   string `json:"kind"`
	Before Target `json:"before"`
	After  Target `json:"after"`
}

func (e Effect) clone() Effect {
	e.Before, e.After = e.Before.Clone(), e.After.Clone()
	return e
}

type Receipt struct {
	Source         string     `json:"-"` // issuing coordinator, empty for primary publications
	ExecutionID    string     `json:"executionId"`
	Sequence       uint64     `json:"sequence"`
	CommittedToken StateToken `json:"committedToken"`
	Effects        []Effect   `json:"effects"`
}

func (r Receipt) Clone() Receipt {
	r.Effects = CloneEffects(r.Effects)
	return r
}

// CloneEffects detaches both targets and their typed facts for publication.
func CloneEffects(src []Effect) []Effect {
	out := slices.Clone(src)
	for i := range out {
		out[i] = out[i].clone()
	}
	return out
}

type TaskState struct {
	ID                uint64
	Kind, Status      string
	Required          bool
	ReusedExecutionID string
}

type Result struct {
	ExecutionID, CommandID, Status string
	Target                         Target
	Error                          *Error
	Receipts                       []Receipt
	Tasks                          []TaskState
	OmittedTasks                   int
}

func CloneError(err *Error) *Error {
	if err == nil {
		return nil
	}
	value := *err
	return &value
}
