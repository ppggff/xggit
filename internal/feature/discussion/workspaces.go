package discussion

import (
	"fmt"
	"iter"

	"xggit/internal/collaboration"
)

// Workspaces resolves open tabs synchronously. Identity, space and command key
// are different aliases. Only an explicit page can select a background sibling.
type Workspaces[S, P comparable] struct {
	Sessions             func() iter.Seq2[int, S]
	Pages                func(S) iter.Seq2[int, P]
	Key, Space, Identity func(S) string
	ID                   func(P) string
}

func (w Workspaces[S, P]) Owner(repository, pageID string, current func(S) P) (S, P, error) {
	var noSession S
	var noPage P
	if repository == "" {
		return noSession, noPage, fmt.Errorf("缺少仓库身份")
	}
	for _, s := range w.Sessions() {
		if repository != w.Key(s) && repository != w.Space(s) && repository != w.Identity(s) {
			continue
		}
		if pageID == "" {
			if p := current(s); p != noPage {
				return s, p, nil
			}
			continue
		}
		for _, p := range w.Pages(s) {
			if w.ID(p) == pageID {
				return s, p, nil
			}
		}
	}
	return noSession, noPage, fmt.Errorf("请提供已打开的仓库身份")
}

// Editors also sees other repositories sharing the same discussion space.
// Query native input only for the current page and only until the first veto.
func (w Workspaces[S, P]) Editors(space string, owner S, target P, active func(S, P) bool, editing func(P) string, capture func(S, P) *Input) iter.Seq[Editor] {
	return func(yield func(Editor) bool) {
		for _, s := range w.Sessions() {
			if w.Space(s) != space {
				continue
			}
			for _, p := range w.Pages(s) {
				e := Editor{Page: w.ID(p), Editing: editing(p), SameSource: s == owner, Target: p == target, Active: active(s, p)}
				if e.Active {
					e.Input = capture(s, p)
				}
				if !yield(e) {
					return
				}
			}
		}
	}
}

func ResolveMark(space string, r collaboration.Request, resolve func(collaboration.Request) (collaboration.TodoItem, error)) (*collaboration.TodoItem, error) {
	if r.MarkNumber == 0 || space == "" {
		return nil, nil
	}
	r.Repository = space
	item, err := resolve(r)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// Resumed retires a prior editor only while the original draft is still open.
func (w Workspaces[S, P]) Resumed(owner S, update Update, editing func(P) string, finish func(P)) {
	if update.PreviousPage == "" {
		return
	}
	for _, p := range w.Pages(owner) {
		if w.ID(p) == update.PreviousPage && editing(p) == update.PreviousEditor {
			finish(p)
		}
	}
}

// Discarded may reach several sessions with the same catalog space.
func (w Workspaces[S, P]) Discarded(update ManagementUpdate, editing func(P) string, finish func(P)) {
	if update.DiscardID == "" {
		return
	}
	for _, s := range w.Sessions() {
		if w.Space(s) != update.DiscardSpace {
			continue
		}
		for _, p := range w.Pages(s) {
			if key := editing(p); key != "" && w.ID(p)+"/"+key == update.DiscardID {
				finish(p)
			}
		}
	}
}

func (w Workspaces[S, P]) Origins(title func(P) string) map[string]string {
	origins := make(map[string]string)
	for _, s := range w.Sessions() {
		space := w.Space(s)
		for _, p := range w.Pages(s) {
			origins[space+"\x00"+w.ID(p)] = title(p)
		}
	}

	return origins
}
