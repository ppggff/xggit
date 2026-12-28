package workspace

import (
	"errors"
	"slices"
	"xggit/internal/cmdexec"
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

// ByID deliberately checks uniqueness before testing the capability or
// source. A closed or duplicated ID may not fall back to the active page.
func ByID[R, P comparable](args cmdexec.Address, repos workspacenav.Tabs[R], pages func(R) workspacenav.Tabs[P], id func(P) string, accepts func(P) bool, matches func(R, P, string) bool) (R, P, error) {
	var noRepo, owner R
	var zero, target P
	if args.Page == "" {
		return noRepo, zero, errors.New("请明确指定页面 ID")
	}
	for _, r := range repos.All() {
		for _, p := range pages(r).All() {
			if p == zero || id(p) != args.Page {
				continue
			}
			if target != zero {
				return noRepo, zero, errors.New("页面目标不唯一")
			}
			owner, target = r, p
		}
	}
	if target == zero || !accepts(target) {
		return noRepo, zero, errors.New("目标页面已关闭或不支持此阅读操作")
	}
	if args.Repository != "" && !matches(owner, target, args.Repository) {
		return noRepo, zero, errors.New("页面与指定仓库来源不匹配")
	}
	return owner, target, nil
}

// A repository key can match multiple worktrees. A repository command
// requires a source ID, whereas a page-scoped caller can use its page ID.
func Repository[R comparable](repos workspacenav.Tabs[R], key string, byPage bool, matches func(R, string) bool) (R, error) {
	if key == "" {
		return repos.Current(), nil
	}
	var empty, found R
	for _, r := range repos.All() {
		if !matches(r, key) {
			continue
		}
		if found != empty {
			if byPage {
				return empty, errors.New("仓库目标不唯一，请指定页面")
			}
			return empty, errors.New("仓库目标不唯一，请指定来源")
		}
		found = r
	}
	return found, nil
}

func Locate[R, P comparable](v Change, closing bool, repos workspacenav.Tabs[R], matches func(R, string) bool, current func(R) P, lookup func(cmdexec.Address, func(P) bool) (R, P, error)) (R, P, error) {
	var zero R
	var empty P
	if closing {
		return zero, empty, errors.New("应用正在关闭")
	}
	var owner R
	var page P
	var err error
	if v.RepositoryTarget() {
		owner, err = Repository(repos, v.Repository, false, matches)
		if owner != zero {
			page = current(owner)
		}
	} else {
		owner, page, err = lookup(cmdexec.Address{Page: v.Page, Repository: v.Repository}, func(p P) bool { return p != empty })
	}
	if err != nil {
		return zero, empty, err
	}
	if owner == zero || page == empty {
		return zero, empty, errors.New("目标仓库或页面已关闭，请重新选择")
	}
	return owner, page, nil
}
func ClosingRange[P comparable](v Change, pages workspacenav.Tabs[P], page P, offline, parked, window bool) ([]P, error) {
	if !pages.Contains(page) {
		return nil, errors.New("目标页面已关闭，请重新选择")
	}
	var close []P
	if v.Action == ClosePage {
		if reason := CloseReason(pages.IndexOf(page), pages.Len(), v.Mode); reason != "" {
			return nil, errors.New(reason)
		}
		close = Closing(pages, page, v.Mode)
	}
	if v.NeedsWindow(offline, parked) && !window {
		return nil, errors.New("此命令需要应用窗口")
	}
	return close, nil
}

func Recheck[R, P comparable](v Change, live bool, repos workspacenav.Tabs[R], owner R, tabs func(R) workspacenav.Tabs[P], page P, closed []P) error {
	if !live || !repos.Contains(owner) {
		return errors.New("目标仓库或页面已关闭，请重新选择")
	}
	pages := tabs(owner)
	if !pages.Contains(page) || v.Action == ActivateRepository && pages.Current() != page {
		return errors.New("目标仓库或页面已关闭，请重新选择")
	}
	if v.Action == ClosePage && !slices.Equal(closed, Closing(pages, page, v.Mode)) {
		return errors.New("原关闭范围已变化")
	}
	return nil
}

// Undo records must be collected in reverse so replay restores the
// original positions. A large or unsavable page can still close.
func ForUndo[P comparable, S, C any](tabs workspacenav.Tabs[P], closed []P, snapshot func(P) S, record func(P, *S, int) C) []C {
	var out []C
	for _, target := range slices.Backward(closed) {
		i := tabs.IndexOf(target)
		if i <= 0 {
			continue
		}
		if v := ClosedSnapshot(snapshot(target)); v != nil {
			out = append(out, record(target, v, i))
		}
	}
	return out
}

// Inverse plans only with the supplied tab values. Neither owner nor
// live pages are retained in feature state.
func Inverse[P comparable](tabs workspacenav.Tabs[P], redo bool, page P, index int) workspacenav.Tabs[P] {
	if redo {
		return Closed(tabs, page)
	}
	return Reopened(tabs, page, index)
}

// Describe compares the requested tab against the candidate and reports
// its actual foreground repository, which may be a different one.
func Describe[R, P comparable](repositories workspacenav.Tabs[R], owner R, candidate workspacenav.Tabs[P], s R, p P, pages func(R) workspacenav.Tabs[P], identity func(R) (string, string), pageID func(P) string) *Summary {
	order := func(r R) workspacenav.Tabs[P] {
		if owner == r {
			return candidate
		}
		return pages(r)
	}
	w := &Summary{RepositoryOpen: repositories.Contains(s)}
	w.PageOpen = w.RepositoryOpen && order(s).Contains(p)
	var zero R
	var none P
	if current := repositories.Current(); current != zero {
		w.ActiveRepository, w.ActiveSourceID = identity(current)
		if active := order(current).Current(); active != none {
			w.ActivePage = pageID(active)
		}
	}
	return w
}

// TabOpening is checked immediately before the host prepares a receipt.
// No roster changes here. Input handoff runs only after all identity checks.
type TabOpening struct{ Create, Activate, Revisit, MatchesMain bool }

func PrepareTab[R, P comparable](v TabOpening, repos workspacenav.Tabs[R], owner R, origin, dest P, pages func(R) workspacenav.Tabs[P], id func(P) string, handoff, hasOptions func(P) bool) (inherit bool, err error) {
	var noRepo R
	var absent P
	if owner == noRepo || dest == absent || !repos.Contains(owner) {
		return false, errors.New("建页来源已变化")
	}
	tabs := pages(owner)
	if origin != absent && !tabs.Contains(origin) {
		return false, errors.New("建页来源已变化")
	}
	if v.Revisit {
		if !v.MatchesMain || tabs.Len() == 0 || tabs.IndexOf(dest) > 0 || v.Create || !v.Activate {
			return false, errors.New("回访的工作树主页已变化")
		}
	} else if v.Create {
		for _, p := range tabs.All() {
			if p == dest || id(p) == id(dest) {
				return false, errors.New("新页面身份已被占用")
			}
		}
	} else if !tabs.Contains(dest) {
		return false, errors.New("要复用的页面已关闭")
	}
	if v.Activate && dest != tabs.Current() && !handoff(tabs.Current()) {
		return false, errors.New("评论输入尚未交接")
	}
	return v.Create && !hasOptions(dest), nil
}
