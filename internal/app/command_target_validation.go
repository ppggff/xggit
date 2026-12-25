package app

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

func (a *App) validateRepositoryOpen(id string, args cmdexec.Args) error {
	if args.ProjectionToken != "" {
		if err := a.browse.Validate(a.browseHost(), browsedOpening(id, args)); err != nil {
			return err
		}
	}
	switch id {
	case "repo.ssh.open":
		if args.Path == "" {
			return fmt.Errorf("远程仓库须为绝对路径")
		}
		_, _, err := sshAddress(args).Resolve()
		return err
	case "repo.open":
		if ref, ok := a.catalogLookup(args.Path); ok && a.catalog.Store().Snapshot().Entries[ref.EntryID].Archived {
			return fmt.Errorf("请先恢复已归档条目")
		}
		if args.Path == "" && a.win == nil && a.uiPost == nil {
			return fmt.Errorf("此命令需要应用窗口")
		}
		return nil
	default:
		return fmt.Errorf("missing repository open target contract: %s", id)
	}
}
func (a *App) validateHistorySearchTarget(args cmdexec.Args) error {
	_, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return err
	}
	// A term operation belongs to the applied history even when the
	// separate input field is currently set to Go To or code search.
	if args.Mode != "" {
		if !hasHistory(p) {
			return fmt.Errorf("当前页面不支持历史筛选")
		}
		return nil
	}
	kind, text := searchterm.Kind(args.Kind), p.draft.Text()
	if kind == "" {
		kind = p.draft.Kind()
	}
	if args.Query != nil {
		text = *args.Query
	}
	if p.kind == pagekind.Search && kind != "版本代码" {
		return fmt.Errorf("当前页面不支持历史筛选")
	}
	if kind == "提交 ID / 引用" && strings.TrimSpace(text) == "" {
		return fmt.Errorf("请输入提交 ID、分支或 tag")
	}
	if kind == "版本代码" && text == "" && p.kind != pagekind.Search {
		return fmt.Errorf("请输入要查找的代码文本")
	}
	return nil
}
