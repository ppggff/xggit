package app

import (
	"strings"
	"testing"

	"xggit/internal/gitread"
)

func badgeFixture() *session {
	return &session{repo: &gitread.Repo{Branch: "topic/long-local-name"}, refs: []gitread.Ref{
		{Name: "refs/heads/topic/long-local-name", Kind: "branch", OID: "a", Upstream: "refs/remotes/origin/different-remote-name"},
		{Name: "refs/remotes/origin/different-remote-name", Kind: "remote", OID: "a"},
		{Name: "refs/remotes/other/topic/long-local-name", Kind: "remote", OID: "a"},
		{Name: "refs/heads/plain", Kind: "branch", OID: "a"},
		{Name: "refs/tags/release/long-tag-name", Kind: "tag", OID: "a"},
	}}
}
func TestCommitBadgesFoldOnlyConfiguredUpstreamAtSameOID(t *testing.T) {
	s := badgeFixture()
	bs := commitRowBadges(s, "a")
	if len(bs) != 4 || bs[0].Label != "topic/long-local-name" || bs[0].Upstream != s.refs[1].Name {
		t.Fatal(bs)
	}
	for _, b := range bs {
		if b.Target == s.refs[1].Name {
			t.Fatal("upstream duplicated", bs)
		}
	}
	if bs[0].Text() != "⇄ topic/long-local-name" || !strings.Contains(bs[0].Description(english.Text([]string{"en"})), "Upstream branch · refs/remotes/origin/different-remote-name") {
		t.Fatal(bs[0])
	}
	s.refs[1].OID = "b"
	if b := commitRowBadges(s, "a")[0]; b.Upstream != "" {
		t.Fatal("diverged upstream folded", b)
	}
	s.refs[1].OID = "a"
	s.refs[0].Upstream = ""
	if len(commitRowBadges(s, "a")) != 5 {
		t.Fatal("folded without tracking config")
	}
	s.refs[0].Upstream = "refs/heads/plain"
	if commitRowBadges(s, "a")[0].Upstream != "" {
		t.Fatal("folded a local upstream")
	}
	s.refs[0].Upstream = "refs/remotes/missing"
	if commitRowBadges(s, "a")[0].Upstream != "" {
		t.Fatal("folded missing upstream")
	}
}
func TestSharedUpstreamDoesNotHideLocalBranches(t *testing.T) {
	s := badgeFixture()
	s.refs = append(s.refs, gitread.Ref{Name: "refs/heads/another", Kind: "branch", OID: "a", Upstream: s.refs[0].Upstream})
	bs := commitRowBadges(s, "a")
	if len(bs) != 5 {
		t.Fatal(bs)
	}
	paired := 0
	for _, b := range bs {
		if b.Upstream != "" {
			paired++
		}
	}
	if paired != 2 {
		t.Fatal("lost a local branch", bs)
	}
}

func TestCurrentHeadBadgeOmitsBranchOnlyWhenAlsoOnSameCommit(t *testing.T) {
	const branch = "topic/long-local-name"
	for _, tt := range []struct {
		name, branchTip, wantLabel string
		listed, detached           bool
	}{
		{name: "matching worktree", branchTip: "a", wantLabel: "HEAD", listed: true},
		{name: "matching repository fallback", branchTip: "a", wantLabel: "HEAD"},
		{name: "branch at another commit", branchTip: "b", wantLabel: "HEAD → " + branch, listed: true},
		{name: "branch absent", wantLabel: "HEAD → " + branch},
		{name: "detached", branchTip: "a", wantLabel: "HEAD", listed: true, detached: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &session{repo: &gitread.Repo{Path: "/worktree", Head: "a"}}
			if !tt.detached {
				s.repo.Branch = branch
			}
			if tt.branchTip != "" {
				s.refs = []gitread.Ref{{Name: "refs/heads/" + branch, Kind: "branch", OID: tt.branchTip}}
			}
			if tt.listed {
				s.worktrees = []gitread.Worktree{{Path: s.repo.Path, Head: s.repo.Head}}
			}
			badges := commitRowBadges(s, s.repo.Head)
			wantCount := 1
			if tt.branchTip == s.repo.Head {
				wantCount++
			}
			if len(badges) != wantCount || badges[0].Text() != tt.wantLabel || badges[0].Key() != "worktree:/worktree" {
				t.Fatal(badges)
			}
			if !strings.Contains(badges[0].Description(english.Text(nil)), "\n"+s.repo.Path) {
				t.Error("the worktree is not named", badges[0].Description(english.Text(nil)))
			}
			if gotBranch := strings.Contains(badges[0].Description(english.Text(nil)), "HEAD → "+branch); gotBranch == tt.detached {
				t.Fatal(badges[0].Description(english.Text(nil)))
			}
		})
	}
}
