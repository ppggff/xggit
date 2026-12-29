package navigator

import (
	"fmt"
	"iter"
	"xggit/internal/gitread"
)

// LiveTargets is used synchronously for one validation. The navigator
// retains only opaque owner/page identities, never these lookup functions.
type LiveTargets[O, P comparable] struct {
	Sessions iter.Seq2[int, O]
	Current  func() O
	Read     func(O) OwnerView[P]
	Source   func(string) (string, bool)
	Identity func(P) PageIdentity
	Recent   func(O, string) error
	Text     func(string) string
}
type OwnerView[P comparable] struct {
	Repository  *gitread.Repo
	Unavailable bool
	Pages       iter.Seq2[int, P]
	Refs        []gitread.Ref
	Worktrees   []gitread.Worktree
}

func (v Candidate[O, P]) Validate(live LiveTargets[O, P]) error {
	var absent O
	var noPage P
	if v.Disabled != "" {
		return fmt.Errorf("%s", v.Disabled)
	}
	if v.Owner == absent {
		return nil
	}
	alive := false
	for _, s := range live.Sessions {
		if s == v.Owner {
			alive = true
		}
	}
	if !alive {
		return fmt.Errorf("目标仓库已关闭，请重新选择")
	}
	if v.Kind == "repo" {
		return nil
	}
	owner := live.Read(v.Owner)
	if owner.Unavailable && v.Kind != "page" {
		return fmt.Errorf("%s", live.Text("仓库暂不可用，请重试"))
	}
	if v.Kind == "page" {
		if v.Common != "" && (owner.Repository.Identity() != v.Common || owner.Repository.Path != v.Worktree) {
			return fmt.Errorf("工作区已变化，请重新选择")
		}
		if v.SourceID != "" {
			source, ok := live.Source(owner.Repository.Location())
			if !ok || source != v.SourceID {
				return fmt.Errorf("仓库来源已变化，请重新选择")
			}
		}
		if v.Page != noPage && v.Target != "" && !live.Identity(v.Page).Matches(v.Target, v.Path) {
			return fmt.Errorf("页面目标已变化，请重新选择")
		}
		if v.RecentID != "" {
			return live.Recent(v.Owner, v.RecentID)
		}
		for _, p := range owner.Pages {
			if p == v.Page {
				return nil
			}
		}
		return fmt.Errorf("目标页面已关闭，请重新选择")
	}
	if live.Current() != v.Owner {
		return fmt.Errorf("当前仓库已变化，请重新选择")
	}
	if v.Common != "" && (owner.Repository.Identity() != v.Common || owner.Repository.Path != v.Worktree) {
		return fmt.Errorf("工作区已变化，请重新选择")
	}
	if v.Kind == "branch" || v.Kind == "remote" || v.Kind == "tag" {
		for _, r := range owner.Refs {
			if r.Name == v.Target && r.Kind == v.Kind {
				return nil
			}
		}
		return fmt.Errorf("引用已不存在：%s", v.Target)
	}
	if v.Kind == "worktree" {
		for _, w := range owner.Worktrees {
			if w.Path == v.Target {
				return nil
			}
		}
		return fmt.Errorf("工作区已不存在：%s", v.Target)
	}
	return nil
}

// PageOwner chooses the candidate's original session before the session
// that opened the panel, falling back to the current one only if neither exists.
func (v Candidate[O, P]) PageOwner(context O, current func() O) O {
	var absent O
	if v.Owner != absent {
		return v.Owner
	}
	if context != absent {
		return context
	}
	return current()
}
func (v Candidate[O, P]) ActivationCandidate(command string) *Candidate[O, P] {
	if v.Kind == "command" || command == "history.locate" || command == "tag.open" {
		return nil
	}
	return &v
}
