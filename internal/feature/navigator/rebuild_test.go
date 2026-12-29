package navigator

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
)

type identityPage struct{ revision, path, scope string }

func (p identityPage) SourceRevision() string { return p.revision }
func (p identityPage) CurrentPath() string    { return p.path }
func (p identityPage) Scope() string          { return p.scope }

func TestPageIdentityAndRebuildDoNotNeedALivePage(t *testing.T) {
	oid := strings.Repeat("a", 40)
	page := identityPage{oid, "path", "index"}
	id := Identify(page, BlameLocator[identityPage], WorkingTarget[identityPage])
	if !id.Matches(oid, "path") || id.Version != 0 || id.Target != nil {
		t.Fatal(id)
	}
	if v := Identify(page, nil, WorkingTarget[identityPage]); v.Target.Scope != "index" || v.Version != TargetVersion {
		t.Fatal(v)
	}
	if Identify[identityPage](page, nil, nil) != (PageIdentity{}) || Identify(page, nil, func(identityPage) *PageTarget { return nil }) != (PageIdentity{}) {
		t.Fatal("missing ability should stay empty")
	}
	if StashTarget("", func() string { return "" }) != nil || StashTarget(oid, nil).Revision != oid || StashTarget("", func() string { return oid }).Revision != oid {
		t.Fatal("restore precedence")
	}
	if ArtifactTarget("", gitread.Comparison{}, oid, nil) != nil || ArtifactTarget("mail-patch", gitread.Comparison{}, "", func() string { return oid }).Revision != oid {
		t.Fatal("artifact")
	}
	if TagTarget("", "", oid) != nil || TagTarget("release", "HEAD", oid).Revision != oid || SearchTarget("", "q", false, nil) != nil {
		t.Fatal("missing revision")
	}
	for _, tc := range []struct {
		target *PageTarget
		revive func(*PageTarget) (*PageTarget, string)
	}{
		{QueryTarget(pagekind.Revision, gitread.Query{Tips: []string{oid}}), ReviveRevision},
		{TagTarget("v", "", oid), ReviveTag},
		{SearchTarget(oid, "q", true, []searchread.Target{{Path: "path", Line: 1}}), ReviveSearch},
		{&PageTarget{Kind: pagekind.Compare, Path: "path", Comparison: &gitread.Comparison{New: oid}}, ReviveComparison},
	} {
		key, _ := TargetKey(tc.target)
		v := Record{Target: key, TargetVersion: TargetVersion, PageKind: tc.target.Kind, PageTarget: tc.target, Path: tc.target.Path}
		if InvalidTarget(v) != "" || v.RebuildReason(tc.revive) != "" {
			t.Fatal(tc.target, InvalidTarget(v), v.RebuildReason(tc.revive))
		}
		if v.RebuildReason(nil) == "" {
			t.Fatal("unregistered recovery")
		}
		x, original := v.CaptureRebuild()
		if y, e := x.ResolvedTarget(); e != nil || y.Target != v.Target {
			t.Fatal(y, e)
		}
		if x.PageTarget.ResolvePath("../escape") == nil || x.PageTarget.ResolvePath("renamed") != nil {
			t.Fatal("path correction")
		}
		y, e := x.ResolvedTarget()
		if e != nil || y.Path != "renamed" || y.Target == v.Target || v.Path != v.PageTarget.Path || RecordID(v) != original {
			t.Fatal(y, e)
		}
		x.TargetVersion++
		if _, e = x.ResolvedTarget(); e == nil {
			t.Fatal("invalid resolved version")
		}
		v.Target = "other"
		if v.RebuildReason(tc.revive) == "" {
			t.Fatal("changed target")
		}
		v.PageTarget = nil
		if v.RebuildReason(tc.revive) == "" {
			t.Fatal("digest cannot recreate page")
		}
	}
	for _, tc := range []struct {
		target PageTarget
		revive func(*PageTarget) (*PageTarget, string)
	}{
		{PageTarget{}, ReviveRevision}, {PageTarget{Revision: oid}, ReviveTag},
		{PageTarget{}, ReviveComparison}, {PageTarget{Comparison: &gitread.Comparison{New: "WORKTREE"}}, ReviveComparison},
		{PageTarget{Comparison: &gitread.Comparison{New: "main"}}, ReviveComparison}, {PageTarget{Path: "file", Side: -1, Comparison: &gitread.Comparison{New: oid}}, ReviveComparison},
		{PageTarget{Revision: "INDEX"}, ReviveSearch}, {PageTarget{Revision: "branch"}, ReviveSearch}, {PageTarget{Revision: oid, Subset: []searchread.Target{{Path: "file"}}}, ReviveSearch},
	} {
		if reason := (Record{PageTarget: &tc.target}).RebuildReason(tc.revive); reason == "" {
			t.Fatal("invalid target accepted", tc.target)
		}
	}
	setup := Record{Label: "title"}.PageSetup(pagekind.Revision, 1, 0)
	if !setup.Detail || !setup.Revision || setup.Title != "title" || !(Record{}).PageSetup(pagekind.Search, 0, 1).SearchContext {
		t.Fatal(setup)
	}
}

func TestReopenVerifiesRepositoryBeforeRebuildingRecentOrWorktree(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	if r, err := (Record{}).OpenRepository(t.Context(), missing); r != nil || err == nil {
		t.Fatal("missing recent repository")
	}
	if r, err := (WorktreeCheck{Location: missing}).Open(t.Context()); r != nil || err == nil {
		t.Fatal("missing worktree")
	}
	// The path still exists, but its current repository is not the one
	// named in the original recent entry.
	if data, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	record := Record{Common: "another identity"}
	if r, err := record.OpenRepository(t.Context(), dir); r != nil || err == nil || err.Error() != "仓库身份已变化，原页面保持" {
		t.Fatal("wrong repository accepted", err)
	}
	record.Common = repo.Identity()
	if r, err := record.OpenRepository(t.Context(), dir); err != nil || r.Identity() != record.Common {
		t.Fatal("correct repository rejected", err)
	}
}
