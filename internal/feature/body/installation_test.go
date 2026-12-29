package body

import (
	"errors"
	"testing"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"

	"github.com/egoist/mygo/ui/editor"
)

func TestBodyReadFreezesSelectionBeforeOptionalSnapshot(t *testing.T) {
	target := readtarget.ReadingTarget{Comparison: gitread.Comparison{Old: "v1", New: "v2"}, Scope: "all", Side: 1}
	file := gitread.File{Path: "old"}
	s := New()
	if _, err := s.PlanRead("unknown", "", target, 0, file, 1); err == nil {
		t.Fatal("unknown read")
	}
	v, err := s.PlanRead("file", "commit", target, 1, file, 42)
	if err != nil || v.File.Path != "old" || v.Side != 1 || v.Scope != "all" || v.Comparison.New != "v2" || v.Limit != 42 || v.Mode != 1 {
		t.Fatal(v, err)
	}
	if _, err := v.WithSnapshot(nil); err != nil {
		t.Fatal(err)
	}
	r, err := s.WithArtifact("comment-snapshot", "patch").PlanRead("artifact", "commit", target, 0, file, 0)
	if err != nil {
		t.Fatal(err)
	}
	missing := errors.New("removed")
	if _, err := r.WithSnapshot(func() (string, error) { return "", missing }); !errors.Is(err, missing) {
		t.Fatal("unavailable snapshot admitted", err)
	}
	next, err := r.WithSnapshot(func() (string, error) { return "patch", nil })
	if err != nil || next.SnapshotPatch != "patch" || r.SnapshotPatch != "" {
		t.Fatal("lost snapshot", err)
	}
	model := sourceForPlacement(t).Model()
	raw := []byte("test")
	installed := s.WithArtifactRead(Result{Artifact: raw, Model: model})
	raw[0] = 'x'
	if installed.Text() != "test" || installed.Model() != model {
		t.Fatal("artifact aliased raw result")
	}
}
func TestBodyInstallationInitialSideAndRequestedSourceLine(t *testing.T) {
	if v := PlanInstallation(&filecontent.Content{NoticeOnly: true}, "a", 1); !v.NoticeOnly || v.Outline || !v.Source {
		t.Fatal(v)
	}
	s := sourceForPlacement(t)
	if _, _, consume := New().SourceLine(2, nil); consume {
		t.Fatal("consumed line before source")
	}
	opts := func() filereading.DiffOptions { return filereading.DiffOptions{} }
	if _, moved, used := s.SourceLine(1, opts); !used || !moved {
		t.Fatal("failed to locate visible line")
	}
	if _, moved, used := s.SourceLine(101, opts); !used || moved {
		t.Fatal("invalid line moved the reader")
	}
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, OldLines: 1, NewStart: 1, NewLines: 1, Lines: []string{"-a", "+b"}}}}
	model, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil), false)
	if err != nil {
		t.Fatal(err)
	}
	diff := s.WithModel(model)
	v := PlanInstallation(&filecontent.Content{Model: model}, "a", 1)
	if v.Source || !v.StartOld || !diff.InitialSide(v).Reading().Diff.OldActive || diff.InitialSide(Installation{}).Reading().Diff.OldActive || diff.CanRevealComment("a", "b") || !diff.CanRevealComment("a", "a") {
		t.Fatal(v)
	}
}
