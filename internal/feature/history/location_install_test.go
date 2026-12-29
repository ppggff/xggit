package history

import (
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
)

func TestHistoryLocationPreviewDoesNotChangeInstalledRows(t *testing.T) {
	s := linear().Adding(tip)
	v := Located{Commit: gitread.Commit{OID: mid}, KeepWindow: true, Query: gitread.Query{Skip: 7}, CanFold: map[string]bool{mid: true}}
	preview, err := s.PreviewLocation(v)
	if err != nil || preview.Selected().Len() != 1 || !preview.Selected().Has(mid) || preview.Cursor() != mid || s.Selected().Len() != 1 || !s.Selected().Has(tip) {
		t.Fatal(err, preview.Selected().Len())
	}
	next := s.LocationRows(preview).LocationWindow(v)
	if next.Start() != 7 || next.More() || !next.CanFold()[mid] || next.Len() != 3 || s.Start() != 0 {
		t.Fatal(next.Start(), next.More())
	}
	if got := v.Selection("repo", "page"); got.Mode != "replace" || got.Commits[0] != mid || got.Cursor != mid || got.Page != "page" || got.Repository != "repo" {
		t.Fatal(got)
	}
	short := func(string) string { return "short" }
	if v.OutsideTitle("refs/heads/main", short) != "筛选外 · main" || v.OutsideTitle("main", short) != "筛选外 · short" {
		t.Fatal("outside title")
	}
	v.KeepWindow = false
	if _, err = s.PreviewLocation(v); err == nil {
		t.Fatal("empty preview accepted")
	}
	v.Commits = []gitread.Commit{{OID: mid}}
	v.Layout = graph.Build(v.Commits, nil)
	if preview, err = s.PreviewLocation(v); err != nil || preview.Len() != 1 || s.Len() != 3 {
		t.Fatal(err, preview.Len())
	}
}

func TestHistoryLocationChecksRevisionsAndMetadata(t *testing.T) {
	v := LocationCheck{Active: true, Dormant: true, SameSnapshot: true}
	if v.Validate(nil) != nil || !v.ShowDetail() || !v.RestoreDetail() || v.Handoff(false) || !v.Handoff(true) {
		t.Fatal(v)
	}
	v.Refresh = true
	if v.Validate(func() bool { return false }) == nil || v.Validate(func() bool { return true }) != nil {
		t.Fatal("reference validation")
	}
	v.Panel = true
	if v.Validate(nil) == nil {
		t.Fatal("overlay ignored")
	}
	v.Panel = false
	out := Located{Commit: gitread.Commit{OID: tip}}
	repo := &gitread.Repo{Path: "local", Head: tip}
	if m, e := v.UpdatedMetadata(out, repo, nil, nil, nil); m != nil || e != nil {
		t.Fatal(m, e)
	}
	copyRepo := *repo
	out.Metadata = &historyread.Repository{Repo: &copyRepo}
	if m, e := v.UpdatedMetadata(out, repo, nil, nil, nil); m != nil || e != nil {
		t.Fatal(m, e)
	}
	out.Metadata.Refs = []gitread.Ref{{}}
	if m, e := v.UpdatedMetadata(out, repo, nil, nil, nil); m != out.Metadata || e != nil {
		t.Fatal(m, e)
	}
	v.Outside = true
	if m, e := v.UpdatedMetadata(out, repo, nil, nil, nil); m != nil || e == nil || v.Handoff(true) || v.RestoreDetail() || v.ShowDetail() {
		t.Fatal(m, e)
	}
	copyRepo.Path = "another"
	v.Outside = false
	if m, e := v.UpdatedMetadata(out, repo, nil, nil, nil); m != nil || e == nil {
		t.Fatal("other repo", m, e)
	}
	before, after := out.Targets(cmdkernel.Target{ObjectIDs: []string{mid}}, "new")
	before, after = WithMetadata(before, after, feature.LifecycleSummary{}, feature.LifecycleSummary{}, "history.latest", out.Metadata)
	if before.ObjectIDs[0] != mid || after.ObjectIDs[0] != tip || after.DestinationPageID != "new" || feature.LifecycleFact.In(before).Operation != "history.latest" || feature.LifecycleFact.In(after).References != 1 {
		t.Fatal(before, after)
	}
}
