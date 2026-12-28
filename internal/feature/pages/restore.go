package pages

import (
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// Snapshot reads are independent. A command restore must be attached
// to the original reading or undo execution, even for a parked page.
func MayRestoreSnapshot(closing, present bool, parked func() bool) bool {
	return !closing && present && parked()
}

type RestoreContract struct{ Execution, Reading, Undo bool }
type RestoreDecision struct {
	Proceed, Report, Fail bool
	Reason                string
}

const MissingRestore = "missing_restore_contract"
const MissingSnapshot = "缺少恢复页面快照"

func (c RestoreContract) Admit(allowed, pending func() bool) RestoreDecision {
	if !c.Execution || !c.Reading && !c.Undo {
		return RestoreDecision{Report: true, Fail: c.Execution, Reason: "恢复读取缺少原执行合同"}
	}
	if !allowed() {
		return RestoreDecision{}
	}
	if !pending() {
		return RestoreDecision{Fail: true, Reason: MissingSnapshot}
	}
	return RestoreDecision{Proceed: true}
}

type RestoreBinding uint8

const (
	NewRestoreBinding RestoreBinding = iota
	UseUndoBinding
	UseReadingBinding
)

func RestoreSource(undoBound, readingBound bool) RestoreBinding {
	if undoBound {
		return UseUndoBinding
	}
	if readingBound {
		return UseReadingBinding
	}
	return NewRestoreBinding
}

type RestoreReader uint8

const (
	MissingReader RestoreReader = iota
	ReadSavedBlame
	ReadSavedPage
)

func ReaderForRestore(blame, unverified bool) RestoreReader {
	if blame {
		return ReadSavedBlame
	}
	if unverified {
		return ReadSavedPage
	}
	return MissingReader
}

// A legacy single-commit page becomes a revision history only after
// its original inputs have been installed. A mutable HEAD is rediscovered.
type RestoreTarget struct {
	Location, Commit, Source, Path string
	Kind                           pagekind.Kind
	Reading                        readtarget.ReadingTarget
}
type RevisionHistory struct {
	Kind   pagekind.Kind
	Query  gitread.Query
	Notice string
}

func (v RestoreTarget) Request(common string) (historyread.RestoreRequest, *RevisionHistory) {
	var legacy *RevisionHistory
	if v.Kind == pagekind.Commit && v.Commit != "" {
		v.Kind = pagekind.Revision
		legacy = &RevisionHistory{Kind: v.Kind, Query: gitread.Query{Tips: []string{v.Commit}, Limit: 200}, Notice: "此页显示目标提交及其祖先；原历史筛选条件已保留。"}
	}
	req := historyread.RestoreRequest{Location: v.Location, Common: common, Kind: string(v.Kind), Commit: v.Commit, Revision: v.Source, Path: v.Path}
	if _, live := v.Reading.HeadScopedTarget(); live {
		req.Commit = ""
	}
	return req, legacy
}
func RestoreMatches(request historyread.RestoreRequest, result historyread.RestoreResult) bool {
	return result.Repo != nil && result.Request == request && result.Repo.Identity() == request.Common && (request.Commit == "" || result.Commit.OID == request.Commit)
}

// Identity is checked again after the repository has been installed and
// immediately before every content continuation. SinglePath is not a
// displayed-file identity. The current path can already reflect a rename.
type RestoreIdentity struct {
	Kind                          pagekind.Kind
	Comparison                    gitread.Comparison
	Path, Source, Scope, Artifact string
	Mode, Side                    int
}

func (s State) RestoredKind(saved RestoreIdentity, artifact string) (pagekind.Kind, bool) {
	live := RestoreIdentity{Kind: s.kind, Comparison: s.target.Comparison, Path: s.currentPath, Source: s.sourceRev, Scope: s.target.Scope, Artifact: artifact, Mode: s.mode, Side: s.target.Side}
	if live != saved {
		var zero pagekind.Kind
		return zero, false
	}
	return saved.Kind, true
}
