package app

import "xggit/internal/stdwidgets"

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/versionfiles"
)

const versionFileLimit = versionfiles.PathLimit
const versionFilePathBytes = versionfiles.PathBytes

// One application-owned picker snapshot, never a per-repository growing cache.
// Only its draft/identity/selection is persisted; paths and jobs are runtime data.
type versionFileState struct {
	versionfiles.State
	focusQuery, focusRevision                 bool
	readingVersion, revealSerial, focusSerial uint64
	revealIndex                               int
	restoreList                               bool
	position                                  stdwidgets.ListPosition
	owner                                     *session
	epoch                                     uint64
	inputSession                              uint64
	readEpoch                                 uint64
}
type savedVersionFiles struct {
	Present, Open                                                            bool
	Position                                                                 stdwidgets.ListPosition
	Common, Worktree, Source, RevisionDraft, Query, Kind, Selected, Revision string
}

func (a *App) versionFileSource(s *session) string {
	if s == nil || s.repo == nil {
		return ""
	}
	if ref, ok := a.catalogLookup(s.repo.Location()); ok {
		return ref.SourceID
	}
	return ""
}
func (a *App) versionFileContext(s *session) bool {
	v := &a.versionFiles
	return s != nil && s.repo != nil && s == a.current() && s.unavailable == nil && v.Common == s.repo.Identity() && v.Worktree == s.repo.Path && v.Source == a.versionFileSource(s)
}
func versionFileDefaultRevision(s *session) string {
	if s == nil || s.repo == nil {
		return ""
	}
	if p := s.current(); p != nil {
		if fixedFileRevision(p.commit.OID) {
			return p.commit.OID
		}
		if rev := codeSearchRevision(s, p); fixedFileRevision(rev) {
			return rev
		}
	}
	return s.repo.Head
}
func (a *App) versionFileCandidate(name string) (versionfiles.Candidate, error) {
	v := &a.versionFiles
	if !a.versionFileContext(v.owner) {
		return versionfiles.Candidate{}, fmt.Errorf("请重新加载当前版本文件")
	}
	return versionfiles.CandidateFor(v.State, name, false)
}
func (a *App) snapshotVersionFiles() savedVersionFiles {
	a.captureFilePickerReading()
	v := &a.versionFiles
	return savedVersionFiles{Present: true, Open: v.Open, Position: v.position, Common: v.Common, Worktree: v.Worktree, Source: v.Source, RevisionDraft: v.RevisionDraft, Query: v.Query, Kind: v.Kind, Selected: v.Selected, Revision: v.Revision}
}
func (a *App) restoreVersionFiles(saved savedVersionFiles) {
	if !saved.Present {
		return
	}
	if owner := a.versionFiles.owner; owner != nil {
		owner.versionFilesJob.stop()
	}
	a.versionFiles = versionFileState{State: versionfiles.State{Open: saved.Open, Common: saved.Common, Worktree: saved.Worktree, Source: saved.Source, RevisionDraft: saved.RevisionDraft, Query: saved.Query, Kind: saved.Kind, Selected: saved.Selected, Revision: saved.Revision, Row: -1}, restoreList: true, position: saved.Position, readingVersion: a.versionFiles.readingVersion + 1, inputSession: a.versionFiles.inputSession + 1, epoch: a.versionFiles.epoch + 1, readEpoch: a.versionFiles.readEpoch + 1}
	if a.versionFiles.Kind != "blame" {
		a.versionFiles.Kind = "history"
	}
	if a.versionFileContext(a.current()) {
		a.versionFiles.owner = a.current()
	} else {
		a.versionFiles.Open = false
	}
	a.retireVersionFileActivations(nil)
}

// Conversion and context checks belong to the executor boundary. The domain
// receives data only and cannot retain a session or request execution.
func prepareVersionFilesSnapshot(ctx context.Context, files []gitread.File, common, work, source, revision string) ([]versionfiles.Candidate, string, error) {
	entries := make([]versionfiles.Entry, 0, min(len(files), versionFileLimit+1))
	for i, f := range files {
		if i%512 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, "", err
			}
		}
		if f.Mode == "160000" || f.Mode == "040000" {
			continue
		}
		entries = append(entries, versionfiles.Entry{Path: f.Path, Mode: f.Mode})
		if len(entries) > versionFileLimit {
			break
		}
	}
	snapshot, err := versionfiles.Build(entries, versionfiles.Identity{Common: common, Worktree: work, Source: source}, revision)
	if err != nil {
		return nil, "", err
	}
	if err = ctx.Err(); err != nil {
		return nil, "", err
	}
	return snapshot.Candidates, snapshot.Key, nil
}
