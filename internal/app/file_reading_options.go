package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

func validateFileReadingOptions(id string, args cmdexec.Args, p *page) error {
	if id != "file.history.configure" && id != "file.load" {
		return nil
	}
	if p.restoreUnfinished() || p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy {
		return fmt.Errorf("请等待读取完成")
	}
	if id == "file.load" {
		if !p.largeFile || p.currentPath == "" || p.fileSize > 32<<20 {
			return fmt.Errorf("当前文件不支持继续加载")
		}
		return nil
	}
	if p.kind != pagekind.File {
		return fmt.Errorf("请先打开文件历史")
	}
	if args.OnlyFile == nil && args.Follow == nil {
		return fmt.Errorf("请指定文件历史选项")
	}
	if args.OnlyFile != nil && p.commit.OID == "" {
		return fmt.Errorf("请先选择提交")
	}
	return nil
}
func (a *App) applyFileReadingOptions(v *readLifecycleIntent) error {
	p, args := v.origin, v.args
	if err := validateFileReadingOptions(v.id, args, p); err != nil {
		return err
	}
	if v.id == "file.load" {
		a.loadFileLimit(p, p.file, 32<<20)
		return nil
	}
	before := feature.PresentationSummary{Kind: "file-history", OnlyFile: p.onlyFile, Follow: p.follow}
	after := before
	if args.OnlyFile != nil {
		after.OnlyFile = *args.OnlyFile
	}
	if args.Follow != nil {
		after.Follow = *args.Follow
	}
	if before == after {
		return nil
	}
	if !a.publishReadModel(a.commands.active, "reading.options.applied", cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, func() {
		p.pageState, p.follow = p.withOnlyFile(after.OnlyFile), after.Follow
		p.reopenFile(p.currentPath)
		p.dropReading()
	}) {
		return fmt.Errorf("阅读操作已失效")
	}
	if before.Follow != after.Follow {
		q := cloneUIQuery(p.query)
		q.Follow = after.Follow
		a.historyMode(v.owner, p, false, a.prefs.HistoryBatch == 0, q)
	} else {
		a.readCommandDetail(a.commands.active, p)
	}
	return nil
}
