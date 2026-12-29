package navigator

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

// CommandTarget carries host identities separately from semantic arguments.
// Only the application can turn an owner or a page into an executable address.
type CommandTarget[O, P comparable] struct {
	Input       feature.Destination
	Owner       O
	Destination P
	Stored      bool
}

func (v Candidate[O, P]) ResolveCommand(known func(string) bool, current func(O) P, refs func(O) []gitread.Ref) (string, CommandTarget[O, P]) {
	var noOwner O
	var noPage P
	var target CommandTarget[O, P]
	args := &target.Input
	if v.Kind == "command" {
		aliases := map[string]string{"open": "repo.open", "settings": "settings.open", "restart": "app.restart", "updates": "app.updates", "diagnostics": "diagnostics.open", "operations": "operations.open", "undo": "history.undo", "redo": "history.redo", "working": "workspace.open", "history": "history.main", "refresh": "page.refresh", "back": "navigation.back", "forward": "navigation.forward"}
		if id := aliases[v.Command]; id != "" {
			return id, target
		}
		if known(v.Command) {
			return v.Command, target
		}
		if v.Command == "search-code" {
			args.Query = cmdexec.Text(v.Target)
			return "code.search", target
		}
		if v.Command == "search-history" {
			args.Query = cmdexec.Text(v.Target)
			args.Kind = "message"
			return "history.search", target
		}
		return "", target
	}
	switch v.Kind {
	case "repo":
		if v.Owner == noOwner {
			args.Path = v.Target
			return "repo.open", target
		}
		target.Owner = v.Owner
		return "repo.activate", target
	case "page":
		if v.RecentID != "" {
			args.Target = v.RecentID
			return "navigation.recent.open", target
		}
		target.Destination = v.Page
		return "page.activate", target
	case "worktree":
		args.Path = v.Target
		return "worktree.activate", target
	case "version-files":
		target.Stored = true
		args.Worktree, args.Revision = v.Worktree, v.Target
		return "navigation.files.open", target
	case "branch", "remote", "tag", "commit":
		args.Target = v.Target
		if v.Owner != noOwner {
			target.Destination = current(v.Owner)
		}
		if v.Kind == "tag" && v.Owner != noOwner && !refname.HasHistory(refs(v.Owner), v.Target) {
			target.Owner, args.Worktree = v.Owner, v.Worktree
			for _, r := range refs(v.Owner) {
				if r.Name == v.Target {
					args.Revision = r.ObjectOID
					break
				}
			}
			return "tag.open", target
		}
		if target.Destination != noPage {
			target.Owner = v.Owner
			args.Worktree = v.Worktree
			for _, r := range refs(v.Owner) {
				if r.Name == v.Target && r.IsCommit() {
					args.Revision = r.OID
					break
				}
			}
		}
		return "history.locate", target
	case "file", "blame":
		args.Path = v.Path
		args.Revision = v.Target
		if v.Kind == "blame" {
			return "file.blame", target
		}
		return "file.history", target
	}
	return "", target
}

// FormPolicy comes from the command registry. Only the owning sequence
// feature can recognize user-defined commands.
type FormPolicy struct {
	User, Known, Preview, Direct, NeedsForm bool
}

func (v Candidate[O, P]) Activation(id string, args feature.Destination, policy func(string) FormPolicy) (string, feature.Destination) {
	if v.Kind == "command" {
		d := policy(id)
		query := v.Command == "search-history" || v.Command == "search-code"
		if d.User || d.Known && (d.Preview || !d.Direct && !query && d.NeedsForm) {
			return "commands.open", feature.Destination{Target: id}
		}
	}
	return id, args
}

func (v Candidate[O, P]) ActionHint(t func(string) string, refs func(O) []gitread.Ref) string {
	var absent O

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
		return t("Enter 打开") + t(KindLabel(v.Kind))
	case "tag":
		if v.Owner != absent && !refname.HasHistory(refs(v.Owner), v.Target) {
			return t("Enter 查看标签详情")
		}
		return t("Enter 定位提交 · 保留历史条件")
	default:
		return t("Enter 定位提交 · 保留历史条件")
	}
}
