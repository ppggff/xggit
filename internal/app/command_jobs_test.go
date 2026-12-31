package app

import (
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestCommandJobPointLookupMatchesFullSnapshot(t *testing.T) {
	a := commandJobWindow(2, 3)
	refs := a.commandJobRefs()
	jobs := []string{"open-repository", "choose-repository", "export", "git-configuration", "ssh-probe", "catalog-management", "diagnostics", "diagnostics-live"}
	for range 2 {
		jobs = append(jobs, "switch-worktree", "locate", "recent-page", "version-files", "submodules")
		for range 3 {
			jobs = append(jobs, "page-source", "page-location", "references", "history", "detail", "commit-info", "file", "tree", "search-context", "file-statistics", "avatars")
		}
	}
	if len(jobs) != len(refs) {
		t.Fatal("inventory length", len(refs))
	}
	for i, ref := range refs {
		if got, ok := a.commandJobFor(ref.job); !ok || got != ref || ref.job == nil || ref.name != jobs[i] {
			t.Fatal("wrong slot", i, ref.name, got.name)
		}
	}
	if _, ok := a.commandJobFor(&cmdexec.Slot{}); ok {
		t.Fatal("unknown slot")
	}
	if a.jobCancelRequest(nil) != nil || a.jobCancelRequest(&cmdexec.Slot{Busy: true}) != nil {
		t.Fatal("missing or foreign task acquired an action")
	}
	old := refs[len(refs)-1]
	old.job.Start("repo", "fixture")
	detailed, lazy := a.taskCancelRequest(old), a.jobCancelRequest(old.job)
	if detailed == nil || lazy == nil || detailed.ID != lazy.ID || string(detailed.Arguments) != string(lazy.Arguments) {
		t.Fatal("point and status controls disagree")
	}

	a.sessions = workspacenav.Of(a.current())
	if _, ok := a.commandJobFor(old.job); ok || old != refs[len(refs)-1] || a.jobCancelRequest(old.job) != nil {
		t.Fatal("retired page or mutated snapshot")
	}
}
