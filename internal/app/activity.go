package app

import (
	"path/filepath"
	"strings"
	"time"

	"xggit/internal/activityui"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

// Only Open is session state. Particles and clocks are paint-only runtime data;
// neither an animation frame nor a state query starts work or changes MRU.
type activityRuntime struct {
	panelRevision uint64
	open          bool
	view          *activityui.Runtime
}
type UIActivityJob struct {
	Action     string            `json:"action,omitempty"`
	Identity   string            `json:"identity"`
	Icon       string            `json:"icon"`
	Name       string            `json:"name"`
	Owner      string            `json:"owner,omitempty"`
	Title      string            `json:"title"`
	Generation uint64            `json:"generation"`
	Context    string            `json:"context,omitempty"`
	Cancel     *UICommandRequest `json:"cancel,omitempty"`
}
type UIActivityRecent struct {
	Icon      string       `json:"icon"`
	PageKind  string       `json:"pageKind,omitempty"`
	Summary   string       `json:"summary,omitempty"`
	ID        string       `json:"id"`
	Kind      string       `json:"kind"`
	Title     string       `json:"title"`
	Detail    string       `json:"detail,omitempty"`
	Command   string       `json:"commandId"`
	Arguments cmdexec.Args `json:"arguments"`
	Disabled  string       `json:"disabledReason,omitempty"`
}
type UIActivityState struct {
	NameVisible      bool               `json:"nameVisible"`
	Width            float32            `json:"width"`
	Open             bool               `json:"open"`
	AnimationEnabled bool               `json:"animationEnabled"`
	Mode             string             `json:"mode"`
	UpdateAvailable  bool               `json:"updateAvailable"`
	Jobs             []UIActivityJob    `json:"jobs"`
	Progress         *UIActivityJob     `json:"progress,omitempty"`
	Recent           []UIActivityRecent `json:"recent"`
}

func (a *App) activityJobs() []UIActivityJob {
	return a.activityJobsFor(a.commandJobRefs())
}

func (a *App) activityJobsFor(refs []commandJobRef) []UIActivityJob {
	out := []UIActivityJob{}
	for _, ref := range refs {
		if !ref.job.Busy {
			continue
		}
		name, title := ref.name, ""
		switch ref.name {
		case "open-repository":
			title = "读取仓库"
		case "choose-repository":
			title = "打开仓库…"
		case "export":
			title = "正在导出…"
		case "git-configuration":
			title = "探测本地 Git"
		case "ssh-probe":
			title = "测试 SSH 连接"
		case "catalog-management":
			title = "仓库管理"
		case "switch-worktree":
			title = "切换工作区"
		case "locate":
			title = "定位引用或提交"
		case "recent-page":
			title = "重新打开最近页面"
		case "version-files":
			title = "读取版本文件"
		case "submodules":
			title = "读取子模块"
		case "page-location":
			title = "定位提交"
		case "page-source":
			title = "读取页面来源"
		case "references":
			title = "读取引用"
		case "history":
			title = "读取历史"
		case "detail":
			title = "读取提交详情"
		case "commit-info":
			title = "读取完整提交信息"
		case "file":
			title = "读取文件"
		case "tree":
			title = "读取目录"
		case "search-context":
			name, title = "search-result", "读取搜索结果"
		default:
			// Diagnostics and background statistics have dedicated views.
			continue
		}
		var owner, context string
		if ref.owner != nil {
			owner, context = ref.owner.repo.Identity(), repoName(ref.owner)
		}
		if ref.page != nil {
			p := ref.page
			owner = p.id
			titlePart := p.title
			if p.kind == "working" {
				titlePart = a.tr(worktreeCommentScopeLabel(p.scope))
			}
			if name == "file" && ref.owner != nil {
				path := p.currentPath
				if request := a.fileRequestState(ref.owner, p); request != nil && request.Status == "accepted" {
					path = request.Path
				}
				if path != "" && !strings.Contains(titlePart, path) {
					titlePart += " · " + path
				}
			}
			context = strings.TrimPrefix(context+" · "+titlePart, " · ")
		}
		out = append(out, UIActivityJob{Identity: a.activityJobIdentity(ref), Icon: activityJobIcon(name), Name: name, Owner: owner, Title: a.tr(title), Generation: ref.job.Seq, Context: context, Cancel: a.taskCancelRequest(ref)})
	}
	for _, s := range a.sessions.All() {
		if s.repo == nil || s.unavailable != nil {
			continue
		}
		for _, p := range s.pages.All() {
			b := &p.enrich
			if label, action, mode := b.status(s, time.Now(), a.prefs.Language); label != "" && b.index == p.historyIndex && !p.historyFilter().reading {
				req := a.backgroundRequest(s, p, mode)
				out = append(out, UIActivityJob{Identity: cmdkernel.Key([]any{p.id, b.version, mode}), Icon: "refresh", Name: "history-enrich", Owner: p.id, Title: label, Context: repoName(s) + " · " + p.title + " " + b.failure, Generation: b.version, Cancel: &req, Action: action})
			}
		}
	}
	return out
}
func (a *App) activityHasUpdate() bool {
	u := &a.updates
	if u.transaction.Phase == "installed" || u.swapArmed() {
		return !u.transaction.MatchesRunning(buildinfo.Version, buildinfo.Build)
	}
	if offer, ok := u.checkControl.Available(); ok && offer.Build != "" {
		return true
	}
	version := a.updateAvailableVersion()
	return version != "" && version != buildinfo.Version
}

type activityRecent struct {
	UIActivityRecent
	candidate navCandidate
}

func (a *App) activityRecents() []activityRecent {
	out := []activityRecent{}
	s := a.current()
	if s == nil || s.repo == nil || s.unavailable != nil {
		return out
	}
	index := recentPageIndex(s, a.prefs.NavigatorRecent)
	visits := append([]navVisit(nil), a.prefs.NavigatorRecent...)
	// Older ordinary commit/ref visits were saved only by the sidebar. Read
	// those as a legacy tail without silently rewriting or replaying anything.
	for _, b := range a.prefs.Recent[s.repo.Identity()] {
		if b.Kind != "commit" && b.Kind != "branch" && b.Kind != "remote" && b.Kind != "tag" {
			continue
		}
		duplicate := false
		for _, v := range visits {
			if v.Common == s.repo.Identity() && v.Worktree == s.repo.Path && v.Kind == b.Kind && v.Target == b.Target {
				duplicate = true
				break
			}
		}
		if !duplicate {
			visits = append(visits, navVisit{Common: s.repo.Identity(), Worktree: s.repo.Path, Kind: b.Kind, Target: b.Target, Label: b.Label})
		}
	}
	for _, visit := range visits {
		if visit.Common != s.repo.Identity() || visit.Worktree != s.repo.Path {
			continue
		}
		v := navCandidate{Kind: visit.Kind, Target: visit.Target, Path: visit.Path, Title: visit.Label, Common: visit.Common, Worktree: visit.Worktree, SourceID: visit.SourceID, Owner: s, Recent: true}
		if reason := a.recentPageOwnerReason(s, visit); reason != "" {
			v.Disabled = reason
		}
		if visit.Kind == "page" {
			v.RecentID = recentPageID(visit)
			v.Page, v.Disabled = a.recentPageStatus(s, visit, index)
			v.Detail = a.tr(navPageType(visit.PageKind)) + " · " + recentTargetDetail(visit)
			if visit.PageKind == "file" || visit.PageKind == "blame" {
				v.Title = a.tr(navPageType(visit.PageKind)) + " · " + filepath.Base(visit.Path)
			}
		} else {
			if visit.Kind != "branch" && visit.Kind != "remote" && visit.Kind != "tag" && visit.Kind != "commit" && visit.Kind != "worktree" {
				continue
			}
			v.Detail = a.tr(navKinds[visit.Kind]) + " · " + visit.Target
		}
		if v.Title == "" {
			v.Title = visit.Target
		}
		if err := a.validateNav(v); err != nil {
			v.Disabled = err.Error()
		}
		id, args := navigatorCommand(v)
		if id == "" {
			continue
		}
		entry := UIActivityRecent{ID: navID("activity-recent", visit.Kind, recentPageID(visit)), Kind: visit.Kind, Title: v.Title, Detail: v.Detail, Command: id, Arguments: args, Disabled: a.tr(v.Disabled)}
		entry.PageKind = visit.PageKind
		entry.Icon = activityRecentIcon(visit.Kind, visit.PageKind)
		entry.Summary = a.activityRecentSummary(visit)
		out = append(out, activityRecent{entry, v})
		if len(out) == 8 {
			break
		}
	}
	return out
}
func (a *App) activityUIState() UIActivityState {
	return a.activityUIStateFor(a.commandJobRefs())
}

func (a *App) activityUIStateFor(refs []commandJobRef) UIActivityState {
	v := UIActivityState{Open: a.activity.open, AnimationEnabled: !a.prefs.ActivityMotionDisabled, Mode: "idle", UpdateAvailable: a.activityHasUpdate(), Jobs: a.activityJobsFor(refs), Recent: []UIActivityRecent{}}
	metrics := a.activity.view.Metrics()
	v.NameVisible, v.Width = metrics.NameVisible, metrics.Width
	if len(v.Jobs) > 0 || a.updates.job.Busy {
		v.Mode = "tasks"
	}
	for _, recent := range a.activityRecents() {
		v.Recent = append(v.Recent, recent.UIActivityRecent)
	}
	return v
}

func activityJobIcon(name string) string {
	switch name {
	case "history", "references":
		return "branch"
	case "detail", "locate", "commit-info":
		return "commit"
	case "tree", "version-files", "open-repository", "choose-repository", "catalog-management":
		return "folder"
	case "file":
		return "file"
	case "search-result":
		return "search"
	case "ssh-probe":
		return "remote"
	case "export":
		return "export"
	case "updates":
		return "update"
	case "switch-worktree", "submodules":
		return "worktree"
	case "git-configuration":
		return "settings"
	default:
		return "recent"
	}
}
func activityRecentIcon(kind, pageKind string) string {
	if kind != "page" {
		return navIcon(kind)
	}
	switch pageKind {
	case "blame":
		return "blame"
	case "file", "history", "revision":
		return "branch"
	case "compare", "artifact":
		return "compare"
	case "search":
		return "search"
	case "tag":
		return "tag"
	case "stash":
		return "stash"
	case "working":
		return "working"
	default:
		return "file"
	}
}
func (a *App) activityRecentSummary(v navVisit) string {
	if v.Kind != "page" {
		if v.Kind == "commit" {
			return a.tr("提交") + " · " + a.short(v.Target)
		}
		return a.tr(navKinds[v.Kind]) + " · " + v.Target
	}
	parts := a.tr(navPageType(v.PageKind))
	if v.PageKind == "blame" || v.PageKind == "file" {
		parts = ""
	}
	rev := v.Target
	if v.PageTarget != nil {
		rev = v.PageTarget.Revision
		if c := v.PageTarget.Comparison; c != nil {
			return parts + " · " + a.short(c.Old) + " → " + a.short(c.New)
		}
	}
	if fixedFileRevision(rev) {
		parts += " · " + a.short(rev)
	}
	if dir := filepath.Dir(v.Path); v.Path != "" && dir != "." {
		parts += " · " + dir
	}
	return strings.TrimPrefix(parts, " · ")
}
