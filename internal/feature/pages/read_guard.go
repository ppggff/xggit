package pages

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Job binds a live read to one original command. A discovered repository
// adds request lanes to an application command. A known repository must
// still match the original source, worktree and lifetime.
type ReadJob struct {
	Name, Operation string
	Generation      uint64
	Application     bool
}
type JobPage struct {
	Kind                      pagekind.Kind
	Revision, Path, QueryPath string
	Comparison                gitread.Comparison
	Mode, Side, Parent        int
}

func InvalidGuard() cmdkernel.Guard {
	return cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "unavailable"}}
}

func (j ReadJob) Origin(hasOwner, recent bool, focusCurrent func() bool) (useOrigin, valid bool) {
	if recent && j.Name == "recent-page" && !focusCurrent() {
		return false, false
	}
	return !hasOwner && !j.Application || j.Name == "recent-page", true
}

func (j ReadJob) Guard(root cmdkernel.Guard, live *cmdkernel.Guard, page *JobPage) (cmdkernel.Guard, bool) {
	g := cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "lifecycle-job", Generation: j.Generation}}}
	if live == nil {
		return g, true
	}
	if live.SourceEpoch == 0 {
		return InvalidGuard(), false
	}
	if !j.Application {
		if live.Owner.SourceID != root.Owner.SourceID || live.Owner.RepoIdentity != root.Owner.RepoIdentity || live.Owner.Worktree != root.Owner.Worktree || live.SourceEpoch != root.SourceEpoch {
			return InvalidGuard(), false
		}
		g.Owner, g.SourceEpoch = live.Owner, live.SourceEpoch
		if page != nil {
			g.PageIncarnation = live.PageIncarnation
		} else {
			g.Owner.PageID = ""
		}
	} else {
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "source:" + fmt.Sprint(live.Owner.SourceID, live.Owner.RepoIdentity, live.Owner.Worktree), Generation: live.SourceEpoch})
		if page != nil {
			g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: "page:" + live.Owner.PageID, Generation: live.PageIncarnation})
		}
	}
	if page != nil {
		// A staged history window owns its query. Its first detail can arrive
		// before the next batch, without changing the validity of that batch.
		target := "page-target:" + string(page.Kind) + ":" + page.Revision
		if j.Name == "history" && j.Operation == "load-history" && page.Kind.Traits().List == pagekind.Commits {
			target = "history-target:" + string(page.Kind) + ":" + page.QueryPath
		}
		g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: target})
		if j.Name != "history" {
			g.Requests = append(g.Requests, cmdkernel.RequestFence{Lane: fmt.Sprint("content:", page.Path, page.Comparison, page.Mode, page.Side, page.Parent)})
		}
	}
	return g, true
}

// A repository job has no page incarnation, even if its observation
// came from the currently selected page in that worktree.
func RepositoryGuard(g cmdkernel.Guard, identity, worktree, source string) cmdkernel.Guard {
	g.Owner = cmdkernel.Owner{RepoIdentity: identity, Worktree: worktree, SourceID: source}
	g.PageIncarnation = 0
	return g
}
