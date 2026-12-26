package app

import (
	"fmt"

	"xggit/internal/cmdexec"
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
