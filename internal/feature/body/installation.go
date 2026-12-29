package body

import (
	"fmt"
	"xggit/internal/detailread"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/readingcontrol"
	"xggit/internal/readtarget"
)

// PlanRead determines the immutable worker request before leaving the UI
// thread. Only a comment snapshot needs access to the page's discussion.
func (s State) PlanRead(kind, commit string, target readtarget.ReadingTarget, mode int, file gitread.File, limit int) (Read, error) {
	if kind != "file" && kind != "artifact" {
		return Read{}, fmt.Errorf("未知正文读取类型")
	}
	v := Read{Kind: kind, ArtifactKind: s.ArtifactKind(), Commit: commit, FileRequest: detailread.FileRequest{
		Comparison: target.Comparison, Mode: mode, Side: target.Side, Limit: limit, Scope: target.Scope, File: file,
	}}
	return v, nil
}

// WithSnapshot is called after the host freezes the original page guard.
func (v Read) WithSnapshot(snapshot func() (string, error)) (Read, error) {
	if v.ArtifactKind == "comment-snapshot" {
		patch, err := snapshot()
		if err != nil {
			return Read{}, err
		}
		v.SnapshotPatch = patch
	}
	return v, nil
}

func (s State) WithArtifactRead(result Result) State {
	return s.WithRaw(result.Artifact).WithModel(result.Model)
}

// Installation records which follow-up operations belong to the body.
// It does not own the page, detail slot, preview resources or editor.
type Installation struct {
	Outline, NoticeOnly, StartOld, Source bool
}

func PlanInstallation(content *filecontent.Content, singlePath string, side int) Installation {
	if content.NoticeOnly {
		return Installation{NoticeOnly: true, Source: true}
	}
	return Installation{
		Outline:  content.Outline != nil,
		StartOld: singlePath != "" && side == 1 && content.Model.HasPatch(),
		Source:   content.Mode == 1 || !content.Model.HasPatch(),
	}
}

func (s State) InitialSide(v Installation) State {
	if !v.StartOld {
		return s
	}
	pose := s.Reading()
	pose.Diff.OldActive = true
	s.pose = &pose
	return s
}

// SourceLine consumes an explicit comment position even if the line is
// outside the new document. A missing source leaves it pending.
func (s State) SourceLine(number int, opts func() filereading.DiffOptions) (filebodyview.Reading, bool, bool) {
	if number <= 0 || !s.model.HasSource() {
		return filebodyview.Reading{}, false, false
	}
	after, err := s.model.PlanReader("source", readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(number), HasLine: true}, s.Reading(), opts())
	return after, err == nil, true
}

func (s State) CanRevealComment(path, current string) bool {
	return path == current && s.model.HasPatch()
}
