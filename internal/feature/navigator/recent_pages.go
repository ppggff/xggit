package navigator

import (
	"fmt"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type RecentPageState struct {
	Target        string      `json:"target"`
	TargetVersion int         `json:"targetVersion"`
	PageTarget    *PageTarget `json:"targetDetails,omitempty"`
	IdentityOnly  bool        `json:"identityOnly,omitempty"`
	ID            string      `json:"id"`
	Kind          string      `json:"kind"`
	Revision      string      `json:"revision"`
	Path          string      `json:"path"`
	PageID        string      `json:"openPageId,omitempty"`
	Disabled      string      `json:"disabledReason,omitempty"`
}

type VisitOwner struct {
	Ready            bool
	Common, Worktree string
	Source           func() (string, bool)
}

func (v Record) belongsTo(common, worktree string) bool {
	return v.Kind == "page" && v.Common == common && v.Worktree == worktree
}
func (owner VisitOwner) Reason(v Record) string {
	if !owner.Ready || v.Common != owner.Common || v.Worktree != owner.Worktree {
		return "当前仓库已变化，请重新选择"
	}
	if v.SourceID != "" {
		id, ok := owner.Source()
		if !ok || id != v.SourceID {
			return "仓库来源已变化，请重新选择"
		}
	}
	return ""
}

// PageVisit validates the captured record and ownership before looking up
// an existing tab. A digest without details can still identify a live tab.
func (r Recents) PageVisit(owner VisitOwner, id string, open func(Record) bool, rebuild func(Record) string) (Record, error) {
	if !owner.Ready {
		return Record{}, fmt.Errorf("当前仓库已变化，请重新选择")
	}
	for i, v := range r.rows {
		if !v.belongsTo(owner.Common, owner.Worktree) || RecordID(v) != id {
			continue
		}
		v = r.At(i)
		if reason := owner.Reason(v); reason != "" {
			return v, fmt.Errorf("%s", reason)
		}
		if reason := InvalidTarget(v); reason != "" {
			return v, fmt.Errorf("%s", reason)
		}
		if !v.PageKind.Traits().ByPath {
			if !open(v) {
				if reason := rebuild(v); reason != "" {
					return v, fmt.Errorf("%s", reason)
				}
			}
			return v, nil
		}
		if !ValidFile(v) {
			return v, fmt.Errorf("最近页面的版本或路径无效")
		}
		return v, nil
	}
	return Record{}, fmt.Errorf("最近页面记录已不存在，请重新选择")
}

// MatchReader never asks the host to enumerate live pages for an invalid
// target. The actual foreground and pending-reader preference is shared.
func MatchReader[P any](v Record, choose func(ReadingKey) P) P {
	var absent P
	if InvalidTarget(v) != "" {
		return absent
	}
	return choose(v.ReadingKey())
}

// PageStatus also verifies legacy by-path records against the saved list.
// Newer records can be matched directly by their canonical reading key.
func PageStatus[P comparable](owner VisitOwner, v Record, index map[ReadingKey]P, legacy func(string) error, rebuild func(Record) string) (P, string) {
	var absent P
	if reason := owner.Reason(v); reason != "" {
		return absent, reason
	}
	if reason := InvalidTarget(v); reason != "" {
		return absent, reason
	}
	if v.TargetVersion == 0 {
		if err := legacy(RecordID(v)); err != nil {
			return absent, err.Error()
		}
	}
	if p := index[v.ReadingKey()]; p != absent {
		return p, ""
	}
	if v.PageKind.Traits().ByPath {
		return absent, ""
	}
	return absent, rebuild(v)
}

func (r Recents) PageStates(common, worktree string, status func(Record) (string, string)) []RecentPageState {
	out := []RecentPageState{}
	for i, v := range r.rows {
		if !v.belongsTo(common, worktree) {
			continue
		}
		state := RecentPageState{ID: RecordID(v), Kind: string(v.PageKind), Target: v.Target, TargetVersion: v.TargetVersion, Path: v.Path,
			PageTarget: CloneTarget(v.PageTarget), IdentityOnly: v.TargetVersion == TargetVersion && v.PageTarget == nil}
		if v.TargetVersion == 0 {
			state.Revision = v.Target
		} else if v.PageTarget != nil {
			state.Revision = v.PageTarget.Revision
		}
		state.PageID, state.Disabled = status(r.At(i))
		out = append(out, state)
	}
	return out
}

// ReaderIndex makes one pass over open pages of relevant kinds. A saved
// worktree mismatch excludes the page even if its current title matches.
func ReaderIndex[P comparable](repo *gitread.Repo, visits Recents, count int, pageAt func(int) P,
	describe func(P) (*gitread.Repo, pagekind.Kind), keyOf func(P) ReadingKey, saved func(P) string, foreground, pending func(P) bool) map[ReadingKey]P {
	out := map[ReadingKey]P{}
	kinds := map[pagekind.Kind]bool{}
	for _, v := range visits.rows {
		if v.belongsTo(repo.Identity(), repo.Path) {
			kinds[v.PageKind] = true
		}
	}
	for i := range count {
		p := pageAt(i)
		source, kind := describe(p)
		if source == nil || !kinds[kind] || source.Identity() != repo.Identity() || source.Path != repo.Path {
			continue
		}
		key := keyOf(p)
		if !key.Valid() {
			continue
		}
		if at := saved(p); at != "" && at != source.Location() {
			continue
		}
		if PreferReader(out[key], p, foreground, pending) {
			out[key] = p
		}
	}
	return out
}
