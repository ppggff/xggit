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

	Reference         string   `json:"reference,omitempty"`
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

// Applied content identity/counts only. Never retain code, matches or errors in
// the result cache, nor treat a ready model as a persistence/Undo payload.
type Body struct {
	SourceRevision string `json:"sourceRevision,omitempty"`
	SourcePath     string `json:"sourcePath,omitempty"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	Revision       string `json:"revision,omitempty"`
	Path           string `json:"path,omitempty"`
	Count          int    `json:"count,omitempty"`
	Bytes          int    `json:"bytes,omitempty"`
}

type Workspace struct {
	ActiveRepository string `json:"activeRepository"`
	ActiveSourceID   string `json:"activeSourceId,omitempty"`
	ActivePage       string `json:"activePage"`
	RepositoryOpen   bool   `json:"repositoryOpen"`
	PageOpen         bool   `json:"pageOpen"`
}

type Job struct {
	Name        string `json:"name"`
	Owner       string `json:"owner,omitempty"`
	Generation  uint64 `json:"generation"`
	ExecutionID string `json:"executionId,omitempty"`
	Requested   bool   `json:"cancelRequested"`
}

// Bounded object identity, never an annotation/body or an Undo payload.
type Object struct {
	OID        string `json:"oid"`
	Type       string `json:"type"`
	Target     string `json:"target"`
	TargetType string `json:"targetType"`
	Annotated  bool   `json:"annotated"`
}

// Directory facts describe applied expansion/metadata, not an in-flight read.
// Counts keep bulk results bounded; Path on the target identifies a single dir.
type Directory struct {
	Expanded    bool   `json:"expanded"`
	Loaded      bool   `json:"loaded"`
	LoadedCount int    `json:"loadedCount"`
	FullLoaded  bool   `json:"fullLoaded"`
	Error       string `json:"error,omitempty"`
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
	ExecutionID    string     `json:"executionId"`
	Sequence       uint64     `json:"sequence"`
	CommittedToken StateToken `json:"committedToken"`
	Effects        []Effect   `json:"effects"`
}

func (r Receipt) Clone() Receipt {
	r.Effects = slices.Clone(r.Effects)
	for i := range r.Effects {
		r.Effects[i] = r.Effects[i].clone()
	}
	return r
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
