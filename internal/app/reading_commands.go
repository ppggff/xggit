package app

import (
	"fmt"
	"xggit/internal/gitread"
	"xggit/internal/repopath"
)

func readingPage(p *page) bool {
	return p != nil && readingPageKind(p.kind)
}
func readingPageKind(kind string) bool {
	switch kind {
	case "history", "file", "revision", "working", "compare", "stash":
		return true
	}
	return false
}
func readingPageDisabled(p *page, id string) string {
	if !readingPage(p) || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil {
		return "当前页面不支持此阅读操作"
	}
	if hasHistory(p) && p.commit.OID == "" {
		return "请先选择提交"
	}
	switch id {
	case "layout.detail":
		if !hasHistory(p) {
			return "当前页面没有可放大的历史详情"
		}
	case "detail.mode":
		if p.kind == "working" {
			return "工作区使用暂存范围切换"
		}
	case "file.side":
		if p.currentPath == "" || len(availableFileSides(p)) == 0 {
			return "请先加载可切换版本的文件"
		}
	case "file.view":
		if p.currentPath == "" || p.module != nil || p.largeFile {
			return "请先加载可查看的文件"
		}
	}
	if id != "layout.detail" && (p.detailJob.busy || p.historyJob.busy || id != "file.select" && p.fileJob.busy) {
		return "请等待读取完成"
	}
	return ""
}
func validateReadingPath(name string) error { return repopath.Validate(name) }

func loadedReadingFile(p *page, name string) (gitread.File, bool) {
	for _, f := range p.files {
		if f.Path == name && f.Mode != "040000" {
			return f, true
		}
	}
	return gitread.File{}, false
}
func (a *App) validateReadingCommand(id string, args uiCommandArgs) error {
	p := a.current().current()
	switch id {
	case "file.select":
		return validateReadingFile(p, args.Path)
	case "file.view":
		if args.Mode == "preview" && !renderedPreviewAvailable(p) {
			return fmt.Errorf("此文件没有可用的渲染预览")
		}
		if args.Mode == "source" && !p.hasSource() {
			return fmt.Errorf("此文件没有可用的文本源码")
		}
		if args.Mode == "diff" && !p.hasDiff() {
			return fmt.Errorf("此文件没有可用的文本 Diff")
		}
	}
	return nil
}
func validateReadingFile(p *page, name string) error {
	if err := validateReadingPath(name); err != nil {
		return err
	}
	if p.directory == nil {
		if _, ok := loadedReadingFile(p, name); !ok {
			return fmt.Errorf("当前文件列表没有此路径；可切换到文件树")
		}
	}
	return nil
}

func availableReadingViews(p *page) []string {
	out := []string{}
	if p.hasDiff() {
		out = append(out, "diff")
	}
	if p.hasSource() {
		out = append(out, "source")
	}
	if renderedPreviewAvailable(p) {
		out = append(out, "preview")
	}
	return out
}
