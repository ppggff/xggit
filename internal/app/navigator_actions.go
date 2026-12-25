package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

type navVisit struct {
	Common, Worktree, Kind, Target, Path, Label string
	PageKind                                    pagekind.Kind
	SourceID                                    string
	TargetVersion                               int            `json:",omitempty"`
	PageTarget                                  *navPageTarget `json:",omitempty"`
}

func navPageLocator(p *page) string { return pageIdentityFor(p).key }
func navPagePath(p *page) string    { return pageIdentityFor(p).path }

func (a *App) rememberNavigator(v navCandidate) {
	if v.Kind == "command" {
		return
	}
	if e := a.commands.active; e != nil && navigationOf(e) != nil {
		return
	}
	b, ok := a.navigatorVisit(v)
	if ok {
		a.installNavigatorVisit(b)
	}
}
func (a *App) navigatorVisit(v navCandidate) (navVisit, bool) {
	if v.Kind == "command" {
		return navVisit{}, false
	}
	b := navVisit{Common: v.Common, Worktree: v.Worktree, Kind: v.Kind, Target: v.Target, Path: v.Path, Label: v.Title}
	if v.Page != nil {
		id := pageIdentityFor(v.Page)
		if id.key == "" {
			return navVisit{}, false
		}
		b.PageKind = v.Page.kind
		b.Target, b.Path, b.TargetVersion = id.key, id.path, id.version
		if id.target != nil {
			_, data := pageTargetKey(id.target)
			if len(data) <= pageTargetBudget {
				b.PageTarget = clonePageTarget(id.target)
			}
		}
		b.Worktree = v.Page.repo.Path
	}
	b.Label = boundedRecentLabel(b.Label)
	location := v.Common
	if v.Page != nil {
		location = v.Page.repo.Location()
	} else if v.Owner != nil {
		location = v.Owner.repo.Location()
	}
	if ref, ok := a.catalogLookup(location); ok {
		b.SourceID = ref.SourceID
	}
	return b, true
}
func (a *App) installNavigatorVisit(b navVisit) {
	out := []navVisit{b}
	for _, old := range a.prefs.NavigatorRecent {
		if (old.Common != b.Common || (old.SourceID != "" && old.SourceID != b.SourceID) || old.Worktree != b.Worktree || old.Kind != b.Kind || old.Target != b.Target || old.Path != b.Path || old.PageKind != b.PageKind || old.TargetVersion != b.TargetVersion) && len(out) < 100 {
			out = append(out, old)
		}
	}
	a.prefs.NavigatorRecent = out
	a.save()
}
func (a *App) navigatorArrived(s *session, kind, target string) {
	v := a.navPending
	if v == nil || v.Owner != s || v.Kind != kind || v.Target != target {
		return
	}
	if kind == "worktree" {
		if target != s.repo.Path {
			return
		}
	} else if v.Worktree != s.repo.Path {
		return
	}
	a.navPending = nil
	completed := *v
	if kind == "worktree" {
		completed.Worktree = target
	}
	a.rememberNavigator(completed)
}
func (a *App) validateNav(v navCandidate) error {
	if v.Disabled != "" {
		return fmt.Errorf("%s", v.Disabled)
	}
	if v.Owner == nil {
		return nil
	}
	alive := false
	for _, s := range a.sessions.All() {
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
	if v.Owner.unavailable != nil && v.Kind != "page" {
		return fmt.Errorf("%s", a.tr("仓库暂不可用，请重试"))
	}
	if v.Kind == "page" {
		if v.Common != "" && (v.Owner.repo.Identity() != v.Common || v.Owner.repo.Path != v.Worktree) {
			return fmt.Errorf("工作区已变化，请重新选择")
		}
		if v.SourceID != "" {
			ref, ok := a.catalogLookup(v.Owner.repo.Location())
			if !ok || ref.SourceID != v.SourceID {
				return fmt.Errorf("仓库来源已变化，请重新选择")
			}
		}
		if v.Page != nil && v.Target != "" && (navPageLocator(v.Page) != v.Target || navPagePath(v.Page) != v.Path) {
			return fmt.Errorf("页面目标已变化，请重新选择")
		}
		if v.RecentID != "" {
			_, err := a.recentPageVisit(v.Owner, v.RecentID)
			return err
		}
		for _, p := range v.Owner.pages.All() {
			if p == v.Page {
				return nil
			}
		}
		return fmt.Errorf("目标页面已关闭，请重新选择")
	}
	if a.current() != v.Owner {
		return fmt.Errorf("当前仓库已变化，请重新选择")
	}
	if v.Common != "" && (v.Owner.repo.Identity() != v.Common || v.Owner.repo.Path != v.Worktree) {
		return fmt.Errorf("工作区已变化，请重新选择")
	}
	if v.Kind == "branch" || v.Kind == "remote" || v.Kind == "tag" {
		for _, r := range v.Owner.refs {
			if r.Name == v.Target && r.Kind == v.Kind {
				return nil
			}
		}
		return fmt.Errorf("引用已不存在：%s", v.Target)
	}
	if v.Kind == "worktree" {
		for _, w := range v.Owner.worktrees {
			if w.Path == v.Target {
				return nil
			}
		}
		return fmt.Errorf("工作区已不存在：%s", v.Target)
	}
	return nil
}
func (a *App) executeNavigator(v navCandidate) {
	if err := a.validateNav(v); err != nil {
		a.navigator.err = err.Error()
		a.navigator.dirty = true
		return
	}
	id, args := navigatorActivation(v)
	if id == "" {
		a.navigator.err = a.tr("未知命令")
		a.navigator.dirty = true
		return
	}
	if d, ok := findCommand(id); ok && commandNeedsPage(d, args) && args.Page == "" {
		owner := v.Owner
		if owner == nil {
			owner = a.navigator.context
		}
		if owner == nil {
			owner = a.current()
		}
		if owner != nil && owner.current() != nil {
			args.Page = owner.current().id
		}
	}
	var candidate *navCandidate
	if v.Kind != "command" && id != "history.locate" && id != "tag.open" {
		copy := v
		candidate = &copy
	}
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "palette", candidate: candidate})
	if result.Error != nil {
		a.navigator.err = result.Error.Message
		a.navigator.dirty = true
	}
}
func navAction(v navCandidate, locale ...string) string {
	t := localeText(locale)

	if v.Disabled != "" {
		return v.Disabled
	}
	switch v.Kind {
	case "repo":
		return t("Enter 切换仓库")
	case "worktree":
		return t("Enter 查看工作区")
	case "page":
		if v.RecentID != "" {
			return t("Enter 重新打开页面")
		}
		return t("Enter 激活已有页面")
	case "command", "version-files":
		return "Enter " + v.Title
	case "file", "blame":
		return t("Enter 打开") + t(navKinds[v.Kind])
	case "tag":
		if v.Owner != nil && !refname.HasHistory(v.Owner.refs, v.Target) {
			return t("Enter 查看标签详情")
		}
		return t("Enter 定位提交 · 保留历史条件")
	default:
		return t("Enter 定位提交 · 保留历史条件")
	}
}

func (a *App) navigatorLocated(s *session, target string) {
	v := a.navPending
	if v != nil && (v.Kind == "branch" || v.Kind == "remote" || v.Kind == "tag" || v.Kind == "commit") {
		a.navigatorArrived(s, v.Kind, target)
	} else if v == nil && a.commands.active != nil && a.commands.active.OperationKind == "locate" {
		kind, title := "commit", target
		for _, ref := range s.refs {
			if ref.Name == target {
				kind, title = ref.Kind, refname.Label(ref.Name)
				break
			}
		}
		if kind == "commit" {
			if p := s.current(); p != nil && p.commit.OID != "" {
				target = p.commit.OID
				title = p.commit.Subject()
			}
		}
		a.rememberNavigator(navCandidate{Kind: kind, Target: target, Title: title, Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path})
	}
}

func (a *App) rememberLoadedReadingPage(p *page) {
	for _, s := range a.sessions.All() {
		if s.current() != p || p.restorePending() {
			continue
		}
		if p.primaryJob.Busy || p.detailJob.Busy || p.primaryJob.Err != "" || p.detailJob.Err != "" {
			return
		}
		if p.kind == pagekind.Tag && !p.tagContent.Loaded() {
			return
		}
		if (p.kind == pagekind.File || p.kind == pagekind.Revision) && len(p.commits) == 0 && !p.primaryJob.Completed {
			return
		}
		if p.kind == pagekind.Blame && !p.blame.Shown() {
			return
		}
		if p.kind == pagekind.History {
			if historyread.FixedRevision(p.commit.OID) {
				a.rememberNavigator(navCandidate{Kind: "commit", Target: p.commit.OID, Title: p.commit.Subject(), Owner: s, Common: p.repo.Identity(), Worktree: p.repo.Path})
			}
			return
		}
		a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: p, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: p.title})
		return
	}
}

func (a *App) rememberExplicitComparison(p *page) {
	if a.commands.active == nil || a.commands.active.OperationKind != "compare-commits" || !historyread.FixedRevision(p.Comparison.Old) || !historyread.FixedRevision(p.Comparison.New) {
		return
	}
	for _, s := range a.sessions.All() {
		if s.current() == p && !s.undo.busy {
			q := a.comparisonVisitPage(p)
			a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: q, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: q.title})
			return
		}
	}
}

func navigatorCommand(v navCandidate) (string, cmdexec.Args) {
	args := cmdexec.Args{}
	if v.Kind == "command" {
		aliases := map[string]string{"open": "repo.open", "settings": "settings.open", "restart": "app.restart", "updates": "app.updates", "diagnostics": "diagnostics.open", "operations": "operations.open", "undo": "history.undo", "redo": "history.redo", "working": "workspace.open", "history": "history.main", "refresh": "page.refresh", "back": "navigation.back", "forward": "navigation.forward"}
		if id := aliases[v.Command]; id != "" {
			return id, args
		}
		if _, ok := findCommand(v.Command); ok {
			return v.Command, args
		}
		if v.Command == "search-code" {
			args.Query = cmdexec.Text(v.Target)
			return "code.search", args
		}
		if v.Command == "search-history" {
			args.Query = cmdexec.Text(v.Target)
			args.Kind = "message"
			return "history.search", args
		}
		return "", args
	}
	switch v.Kind {
	case "repo":
		if v.Owner == nil {
			args.Path = v.Target
			return "repo.open", args
		}
		args.Repository = v.Owner.repo.Identity()
		return "repo.activate", args
	case "page":
		if v.RecentID != "" {
			args.Target = v.RecentID
			return "navigation.recent.open", args
		}
		if v.Page != nil {
			args.Page = v.Page.id
		}
		return "page.activate", args
	case "worktree":
		args.Path = v.Target
		return "worktree.activate", args
	case "version-files":
		args.Repository, args.Worktree, args.Revision = v.Common, v.Worktree, v.Target
		return "navigation.files.open", args
	case "branch", "remote", "tag", "commit":
		args.Target = v.Target
		if v.Owner != nil && v.Owner.current() != nil {
			args.Page = v.Owner.current().id
		}
		if v.Kind == "tag" && v.Owner != nil && !refname.HasHistory(v.Owner.refs, v.Target) {
			args.Repository, args.Worktree = v.Owner.repo.Identity(), v.Worktree
			for _, r := range v.Owner.refs {
				if r.Name == v.Target {
					args.Revision = r.ObjectOID
					break
				}
			}
			return "tag.open", args
		}
		if v.Owner != nil && v.Owner.current() != nil {
			args.Repository = v.Owner.repo.Identity()
			args.Page = v.Owner.current().id
			args.Worktree = v.Worktree
			for _, r := range v.Owner.refs {
				if r.Name == v.Target && r.IsCommit() {
					args.Revision = r.OID
					break
				}
			}
		}
		return "history.locate", args
	case "file", "blame":
		args.Path = v.Path
		args.Revision = v.Target
		if v.Kind == "blame" {
			return "file.blame", args
		}
		return "file.history", args
	}
	return "", args
}
