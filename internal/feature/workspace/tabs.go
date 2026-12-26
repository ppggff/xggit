package workspace

import (
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacenav"
)

type Summary struct {
	ActiveRepository string `json:"activeRepository"`
	ActiveSourceID   string `json:"activeSourceId,omitempty"`
	ActivePage       string `json:"activePage"`
	RepositoryOpen   bool   `json:"repositoryOpen"`
	PageOpen         bool   `json:"pageOpen"`
}

var WorkspaceFact = cmdkernel.NewFact[Summary](360, "workspace")

type Action string

const (
	ActivateRepository Action = "repo.activate"
	CloseRepository    Action = "repo.close"
	ActivatePage       Action = "page.activate"
	ClosePage          Action = "page.close"
)

func IsCommand(id string) bool {
	switch Action(id) {
	case ActivateRepository, CloseRepository, ActivatePage, ClosePage:
		return true
	}
	return false
}

type Change struct {
	Action                 Action
	Repository, Page, Mode string
}

func (v Change) RepositoryTarget() bool {
	return v.Action == ActivateRepository || v.Action == CloseRepository
}
func (v Change) Activates() bool { return v.Action == ActivateRepository || v.Action == ActivatePage }

// Leaves reports whether the current editor needs to hand its input over
// before an activation or closure can be prepared.
func (v Change) Leaves(sameRepository, samePage, closesCurrent bool) bool {
	switch v.Action {
	case ActivateRepository:
		return !sameRepository
	case ActivatePage:
		return !sameRepository || !samePage
	case CloseRepository:
		return sameRepository
	case ClosePage:
		return sameRepository && closesCurrent
	}
	return false
}
func (v Change) NeedsWindow(unavailable, parked bool) bool {
	return v.Activates() && !unavailable && parked
}
func (v Change) Effect(before, after cmdkernel.Target) cmdkernel.Effect {
	var kind string
	switch v.Action {
	case ActivateRepository:
		kind = "repository.activated"
	case CloseRepository:
		kind = "repository.closed"
	case ActivatePage:
		kind = "page.activated"
	case ClosePage:
		kind = "page.closed"
	}
	return cmdkernel.Effect{Kind: kind, Before: before, After: after}
}

func closes(index, i int, mode string) bool {
	return i > 0 && (mode == "" && i == index || mode == "others" && i != index || mode == "left" && i < index || mode == "right" && i > index)
}
func CloseReason(index, count int, mode string) string {
	if index >= 0 && index < count {
		for i := 1; i < count; i++ {
			if closes(index, i, mode) {
				return ""
			}
		}
	}
	if mode == "" {
		return "主历史页面不能关闭"
	}
	return "没有可关闭的页面"
}
func Closing[T comparable](tabs workspacenav.Tabs[T], target T, mode string) []T {
	index := tabs.IndexOf(target)
	if index < 0 {
		return nil
	}
	var closed []T
	for i, item := range tabs.All() {
		if closes(index, i, mode) {
			closed = append(closed, item)
		}
	}
	return closed
}

// Next computes a candidate. Tabs is a value with copy-on-write edits, so
// only the caller's successful receipt can change what is on screen.
func Next[R, P comparable](v Change, repositories workspacenav.Tabs[R], pages workspacenav.Tabs[P], owner R, page P, closed []P) (workspacenav.Tabs[R], workspacenav.Tabs[P]) {
	switch v.Action {
	case ActivateRepository:
		repositories.Select(owner)
	case ActivatePage:
		repositories.Select(owner)
		pages.Select(page)
	case CloseRepository:
		repositories = Remove(repositories, []R{owner})
	case ClosePage:
		original := pages.Current()
		for _, target := range slices.Backward(closed) {
			pages = Closed(pages, target)
		}
		// Select leaves the fallback in place when the requested page itself closed.
		if slices.Contains(closed, original) {
			pages.Select(page)
		}
	}
	return repositories, pages
}
func Remove[R comparable](tabs workspacenav.Tabs[R], targets []R) workspacenav.Tabs[R] {
	for _, target := range slices.Backward(targets) {
		tabs.CloseAt(tabs.IndexOf(target), workspacenav.SelectNext)
	}
	return tabs
}
func Closed[P comparable](tabs workspacenav.Tabs[P], page P) workspacenav.Tabs[P] {
	tabs.CloseAt(tabs.IndexOf(page), workspacenav.SelectPrevious)
	return tabs
}
func Reopened[P comparable](tabs workspacenav.Tabs[P], page P, index int) workspacenav.Tabs[P] {
	tabs.Reopen(min(index, tabs.Len()), page)
	return tabs
}
