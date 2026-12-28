package app

// Native mount. Project controls, module actions and document choices for the mounted file
// body.

import (
	"fmt"
	"path/filepath"
	"strings"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
)

func (f *fileBodyFrame) item(label, id string, args bodyMenuInput, disabled, checked bool) filebodyview.MenuItem {
	// Global actions such as repo.open have no page arguments. Use the same
	// registered parameter contract as every other entry, rather than adding
	// undeclared owner fields to their finite requests.
	if id == "editor.configure" {
		args.Scope = "page"
	}
	definition, _ := findCommand(id)
	for _, parameter := range definition.Parameters {
		switch parameter.Name {
		case "repository":
			args.Repository = f.owner.repo.Identity()
		case "page":
			args.Page = f.page.ID()
		}
	}
	request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "menu"}
	key := id + ":" + cmdkernel.Key(request.Arguments)
	if !disabled {
		f.requests[key] = request
	}
	return filebodyview.MenuItem{Key: key, Label: label, Disabled: disabled, Checked: checked}
}
func (f *fileBodyFrame) control(label, tip, icon, id string, args bodyMenuInput, disabled, selected bool) filebodyview.Control {
	item := f.item(label, id, args, disabled, selected)
	return filebodyview.Control{Key: item.Key, Label: label, Tooltip: tip, Icon: icon, Disabled: disabled, Selected: selected}
}
func (a *App) projectFileBodySurface(c *ui.Context, s *session, p *page) (fileBodyFrame, error) {
	f, err := a.projectFileBodyText(c, s, p)
	if err != nil {
		return f, err
	}
	f.requests = map[string]UICommandRequest{}
	if p.Kind() == pagekind.Artifact {
		return a.projectArtifactSurface(c, f), nil
	}
	text := func(key string) string { return tr(c, key) }
	v := filebodyview.Surface{Path: p.CurrentPath(), PathHint: p.files.Hint(p.CurrentPath()), BasePath: filepath.Base(p.CurrentPath()), Loading: p.loadingSnapshot, FileMenuLabel: text("文件操作"), SeparatorLabel: text("文件工具栏分隔线"), Zoom: p.fileBody.Zoom(), ImageX: p.fileBody.X(), ImageY: p.fileBody.Y(), Markdown: p.Preview() == 2 && p.md != nil && strings.EqualFold(filepath.Ext(p.CurrentPath()), ".md"), TOC: p.Preview() == 2 && p.md != nil && strings.EqualFold(filepath.Ext(p.CurrentPath()), ".md"), HasImage: p.Preview() == 2 && p.hasImage()}
	if v.Path == "" {
		v.BasePath = ""
	}
	if file := p.File(); file.Path == p.CurrentPath() && file.Stats != nil {
		if file.Stats.Binary {
			v.FileStats = text("二进制")
		} else if file.Stats.Added != 0 || file.Stats.Deleted != 0 {
			v.FileStats = fmt.Sprintf("+%d −%d", file.Stats.Added, file.Stats.Deleted)
		}
	}
	v.ImageData = p.fileBody.Image()
	v.Panel = f.control(text("文件"), text("显示/收起文件栏"), "panel", "layout.panel", bodyMenuInput{Panel: "files", Visible: cmdexec.Bool(p.files.Hidden())}, false, p.files.Hidden())
	path := f.item(text("复制文件路径"), "clipboard.copy", bodyMenuInput{Kind: "path", Target: p.CurrentPath()}, p.CurrentPath() == "", false)
	if request, ok := f.requests[path.Key]; ok {
		delete(f.requests, path.Key)
		f.requests["copy-path"] = request
	}
	path.Key = "copy-path"
	v.Options = append(v.Options, path)
	for _, value := range copyPathValues(p, p.CurrentPath()) {
		v.PathMenu = append(v.PathMenu, f.item(text(value.Label), "clipboard.copy", bodyMenuInput{Kind: value.Kind, Target: value.Target, Revision: cmdkernel.Key(value.Text)}, false, false))
	}
	v.CopyHeaderLabel, v.CopySectionLabel = text("复制完整段落标题"), text("复制函数上下文")

	if p.fileBody.Module() == nil && !p.fileBody.Large() {
		for _, view := range availableReadingViews(p) {
			label := map[string]string{"diff": "Diff", "source": text("源码"), "preview": text("预览")}[view]
			index := map[string]int{"diff": 0, "source": 1, "preview": 2}[view]
			item := f.item(label, "file.view", bodyMenuInput{Mode: view}, false, index == p.Preview())
			v.Views = append(v.Views, filebodyview.Choice{Key: item.Key, Label: item.Label, Selected: item.Checked})
		}
	}
	actions := func(side int) []filebodyview.MenuItem {
		location := p.LocationFor(p.repo, p.File(), side)
		historyRev, historyPath := location.Target(true)
		blameRev, blamePath := location.Target(false)
		return []filebodyview.MenuItem{
			f.item(text("文件历史"), "file.history", bodyMenuInput{Path: historyPath, Revision: historyRev}, !pages.ValidFile(p.repo.EmptyTree, historyRev, historyPath), false),
			f.item("Blame", "file.blame", bodyMenuInput{Path: blamePath, Revision: blameRev}, !pages.ValidFile(p.repo.EmptyTree, blameRev, blamePath) || p.File().Mode == "160000" || p.File().Status == "submodule" || p.fileBody.Module() != nil, false),
		}
	}
	v.FileMenu = actions(p.FileNavigationSide(p.hasDiff()))
	if p.Scope() != "conflicts" {
		v.FileMenu = append(v.FileMenu, filebodyview.MenuItem{Label: text("新版本"), Children: actions(0)}, filebodyview.MenuItem{Label: text("旧版本"), Children: actions(1)})
	}
	if p.Comparison().IgnoreSpace {
		v.Ignore = f.control(text("忽略空白"), "", "", "comparison.configure", bodyMenuInput{IgnoreSpace: cmdexec.Bool(false)}, false, false)
	}
	if p.Preview() == 0 && p.hasDiff() {
		if p.Kind() == pagekind.Compare && p.comparison().Explicit() {
			v.FileMenu = append(v.FileMenu, f.item(text("查看修改此文件的提交"), "layout.panel", bodyMenuInput{Panel: "comparison-file-history", Visible: cmdexec.Bool(true)}, false, false))
		}
		label, tip, icon, columns := text("双栏 Diff"), text("当前双栏 · 点击切换为单栏"), "diff-double", "1"
		if a.effectiveReadingOptions(p).Layout == 1 {
			label, tip, icon, columns = text("单栏 Diff"), text("当前单栏 · 点击切换为双栏"), "diff-single", "2"
		}
		v.Columns = f.control(label, tip, icon, "editor.configure", bodyMenuInput{Columns: columns}, false, columns == "1")
		full := a.pageDiffContext(p) == "full"
		direction := "all"
		if full {
			direction = "collapse"
		}
		v.Options = append(v.Options, f.item(text("全文"), "diff.expand", bodyMenuInput{Direction: direction, ProjectionToken: a.diffReadingToken(p)}, false, full))
		if !full && len(p.fileBodyReadingValue().Diff.Revealed) > 0 {
			v.Options = append(v.Options, f.item(text("收起展开的上下文"), "diff.expand", bodyMenuInput{Direction: "collapse", ProjectionToken: a.diffReadingToken(p)}, false, false))
		}
		contexts := []filebodyview.MenuItem{}
		for _, context := range preferences.DiffContexts {
			contexts = append(contexts, f.item(diffContextLabel(c, context), "diff.context", bodyMenuInput{Context: context, ProjectionToken: a.diffReadingToken(p)}, false, a.pageDiffContext(p) == context))
		}
		v.Options = append(v.Options, filebodyview.MenuItem{Label: text("Diff 上下文"), Children: contexts})
		v.Previous = f.control(text("上一改动"), text("上一改动"), "up", "diff.navigate", bodyMenuInput{Direction: "previous"}, false, false)
		v.Next = f.control(text("下一改动"), text("下一改动"), "down", "diff.navigate", bodyMenuInput{Direction: "next"}, false, false)
	}
	pageOptions := a.effectiveReadingOptions(p)
	v.Options = append(v.Options,
		f.item(text("双栏 Diff"), "editor.configure", bodyMenuInput{Columns: "2"}, false, pageOptions.Layout == 0),
		f.item(text("单栏 Diff"), "editor.configure", bodyMenuInput{Columns: "1"}, false, pageOptions.Layout == 1),
		f.item(text("Diff 自动换行"), "editor.configure", bodyMenuInput{WrapEditor: "diff", Wrap: cmdexec.Bool(!pageOptions.Wrap)}, false, pageOptions.Wrap),
		f.item(text("源码自动换行"), "editor.configure", bodyMenuInput{WrapEditor: "source", Wrap: cmdexec.Bool(!pageOptions.SourceWrap)}, false, pageOptions.SourceWrap),
		f.item(text("忽略空白"), "comparison.configure", bodyMenuInput{IgnoreSpace: cmdexec.Bool(!p.Comparison().IgnoreSpace)}, false, p.Comparison().IgnoreSpace),
		f.item(text("显示不可见字符"), "editor.configure", bodyMenuInput{Whitespace: cmdexec.Bool(!pageOptions.ShowWhitespace)}, false, pageOptions.ShowWhitespace),
	)
	if p.Preview() != 0 && (p.Comparison().Old != "" || p.Scope() == "conflicts") {
		labels := []string{text("新版本"), text("旧版本")}
		if p.Scope() == "conflicts" {
			v.SidesLabel = text("版本")
			labels = []string{text("工作区"), text("共同基准"), text("我方"), text("对方")}
		}
		for i, side := range availableFileSides(p) {
			item := f.item(labels[i], "file.side", bodyMenuInput{Side: side}, false, p.Side() == i)
			v.Sides = append(v.Sides, filebodyview.Choice{Key: item.Key, Label: item.Label, Selected: item.Checked})
		}
	}
	if p.fileJob.Err != "" {
		v.Error, v.ErrorTip = jobErrorFor(c, &p.fileJob), p.fileJob.Err
	}
	if p.info.Notice() != "" {
		v.Message = text(p.info.Notice())
		if modes, ok := strings.CutPrefix(p.info.Notice(), "文件模式 · "); ok {
			v.Message = text("文件模式") + " · " + modes
		}
		if p.info.Notice() == "文件重命名" || p.info.Notice() == "文件重命名 · 内容未变" {
			v.Message = p.File().OldPath + " → " + p.File().Path + " · " + text(p.info.Notice())
		}
		if p.info.Notice() == "二进制文件 · 无文本差异预览" {
			v.FileStats = ""
		}
		if p.Kind() == pagekind.Working && !p.detailJob.Busy && p.detailJob.Err == "" && p.info.Notice() == "此范围没有文件改动" {
			v.EmptyTitle = fmt.Sprintf(text("%s范围内没有文件改动"), text(discussion.ScopeLabel(p.Scope())))
			v.Message = ""
			counts := p.visibleWorkingCounts()
			if len(counts) == 5 && counts["staged"] == 0 && counts["unstaged"] == 0 && counts["untracked"] == 0 && counts["conflicts"] == 0 && counts["all"] == 0 {
				v.EmptyTitle = text("工作区干净")
				v.Message = text("没有待提交的文件")
			} else if counts["all"] > 0 && p.Scope() != "all" {
				if p.Scope() == "conflicts" {
					v.EmptyTitle = text("没有冲突")
				}
				label := fmt.Sprintf(text("查看全部 %d 个文件"), counts["all"])
				v.EmptyAction = f.control(label, label, "", "comparison.configure", bodyMenuInput{Scope: "all"}, false, false)
			}
		}
	}
	v.HideContent = p.fileJob.Busy && !hasDisplayedFile(p) || p.fileJob.Err != "" && !p.hasDiff() && !p.hasSource() && p.fileBody.Module() == nil && !p.hasImage() || p.files.Len() == 0
	if p.info.Notice() == "新增空文件 · 0 字节" || p.info.Notice() == "删除空文件 · 0 字节" || p.info.Notice() == "二进制文件 · 无文本差异预览" {
		v.HideContent = true
		v.Views = nil
		v.Markdown = false
		v.TOC = false
	}
	if p.Kind() == pagekind.Working && p.files.Options().Filter() != "" && p.files.Tree().RootCount() == 0 && p.files.Len() > 0 && !p.loadingSnapshot && v.Error == "" && !p.detailJob.Busy && !p.fileJob.Busy {
		v.EmptyTitle = text("没有匹配的文件")
		v.EmptyAction = f.control(text("清除文件过滤"), text("清除文件过滤"), "", "files.filter", bodyMenuInput{Query: cmdexec.Text("")}, false, false)
		v.HideContent = true
		v.Message = ""
	}
	if p.fileBody.Module() != nil {
		a.projectFileBodyModule(c, &f, &v)
	}
	if p.fileBody.Large() {
		v.LargeNotice = fmt.Sprintf(text("所选版本 · %s"), previewSize(c, p.fileBody.Size()))
		label := text("加载此文件")
		if p.fileBody.DiffSize() > p.fileBody.Size() {
			v.SelectedSize = fmt.Sprintf(text("比较涉及的最大文件 · %s"), previewSize(c, p.fileBody.DiffSize()))
		}
		if max(p.fileBody.DiffSize(), p.fileBody.Size()) > gitread.MaxOutput {
			if p.fileBody.Size() > gitread.MaxOutput {
				v.LimitNotice = text("所选文件超过 32 MiB，无法在此查看器中加载")
			} else {
				label = text("加载所选源码")
				v.LimitNotice = text("比较超过 32 MiB，仍可单独查看所选版本")
			}
		}
		if p.fileBody.Size() <= gitread.MaxOutput {
			v.Load = f.control(label, label, "", "file.load", bodyMenuInput{}, p.loadingSnapshot || p.fileJob.Busy, false)
		}
	}
	if v.HasImage {
		v.PreviewLabel = text("预览")
		v.ResetLabel = text("重置")
		v.ImageFit = p.fileBody.Fit()
		v.Fit = f.control(text("适合窗口"), text("适合窗口"), "", "image.zoom", bodyMenuInput{Direction: "fit"}, false, p.fileBody.Fit())
		v.ZoomReset = f.control(fmt.Sprintf("%.0f%%", p.fileBody.Zoom()*100), text("重置预览比例"), "", "image.zoom", bodyMenuInput{Direction: "reset"}, false, false)
		v.ZoomIn = f.control(text("放大"), "", "", "image.zoom", bodyMenuInput{Direction: "in"}, false, false)
		v.ZoomOut = f.control(text("缩小"), "", "", "image.zoom", bodyMenuInput{Direction: "out"}, false, false)
	}
	if p.Preview() == 0 && !p.hasDiff() {
		v.EmptyText = text("此文件没有可显示的文本 patch")
	} else if p.Preview() == 2 && !v.Markdown && !v.HasImage {
		v.EmptyText = text("此类型没有渲染预览，请查看源码")
	}
	paint := a.paint(c)
	for name, image := range appIcons {
		v.Icons = append(v.Icons, filebodyview.Icon{Name: name, Image: image, Color: paint.Icon(name)})
	}
	f.model = f.model.WithSurface(v)
	return f, nil
}
func (a *App) projectFileBodyModule(c *ui.Context, f *fileBodyFrame, v *filebodyview.Surface) {
	p := f.page
	info := p.fileBody.Module()
	text := func(key string) string {
		if p.repo.Endpoint.Host != "" {
			if replacement := map[string]string{"本地未初始化": "远端未初始化", "本地 HEAD：": "远端 HEAD：", "本地有未提交改动": "远端有未提交改动", "记录的提交在本地不可用": "记录的提交在远端不可用", "打开本地子模块": "打开远端子模块"}[key]; replacement != "" {
				key = replacement
			}
		}
		return tr(c, key)
	}
	v.ModuleTitle, v.ModulePath = text("子模块"), info.Path
	v.RecordedLabel, v.Recorded, v.RecordedShort = strings.TrimSuffix(text("记录的提交："), "："), info.Recorded, a.short(info.Recorded)
	v.CopyRecorded = f.control(text("复制记录的提交"), text("复制完整 hash"), "copy", "clipboard.copy", bodyMenuInput{Kind: "submodule-recorded"}, false, false)
	if !info.Initialized {
		v.ModuleState = text("本地未初始化")
	} else {
		v.HeadLabel, v.Head, v.HeadShort = strings.TrimSuffix(text("本地 HEAD："), "："), info.LocalHead, a.short(info.LocalHead)
		if info.Recorded != info.LocalHead && v.HeadShort == v.RecordedShort {
			pair := []string{info.Recorded, info.LocalHead}
			v.RecordedShort, v.HeadShort = detail.ParentID(info.Recorded, pair, preferences.HashLength(a.prefs.HashLength)), detail.ParentID(info.LocalHead, pair, preferences.HashLength(a.prefs.HashLength))
		}
		v.CopyHead = f.control(text("复制本地 HEAD"), text("复制完整 hash"), "copy", "clipboard.copy", bodyMenuInput{Kind: "submodule-head"}, false, false)
		v.ModuleState = text("与记录版本一致")
		if info.LocalHead != info.Recorded {
			v.ModuleState = text("与记录版本不同")
		}
		if info.Dirty {
			v.ModuleState += " · " + text("本地有未提交改动")
		}
		if !info.HasRecorded {
			v.ModuleMissing = text("记录的提交在本地不可用")
		}
		v.OpenModule = f.control(text("打开本地子模块"), info.Path, "", "repo.open", bodyMenuInput{Path: info.LocalPath}, p.loadingSnapshot, false)
	}
	v.ModuleError = info.LocalError
}

func (a *App) projectArtifactSurface(c *ui.Context, f fileBodyFrame) fileBodyFrame {
	p := f.page
	label := tr(c, "统一 Diff")
	if p.fileBody.ArtifactKind() == "patch" {
		label = tr(c, "比较 Patch")
	} else if p.fileBody.ArtifactKind() == "mail-patch" {
		label = tr(c, "提交 Patch")
	}
	title := label + " · " + a.short(p.Comparison().Old) + " → " + a.short(p.Comparison().New)
	v := filebodyview.Surface{Path: title, BasePath: title, Loading: p.loadingSnapshot, HideContent: !p.hasSource()}
	if p.fileBody.ArtifactKind() == "mail-patch" && p.CommitID() != "" && p.CommitID() == p.Comparison().New {
		v.ArtifactSummary = strings.TrimSpace(p.CommitSubject())
		if name := strings.TrimSpace(p.Commit().Author); name != "" && v.ArtifactSummary != "" {
			v.ArtifactSummary = name + " · " + v.ArtifactSummary
		}
	}
	v.Previous = f.control(tr(c, "复制全部"), tr(c, "复制全部"), "copy", "clipboard.copy", bodyMenuInput{Kind: "artifact"}, p.fileJob.Busy || !p.hasSource(), false)
	v.Next = f.control(tr(c, "导出文件"), tr(c, "导出文件"), "export", "artifact.export", bodyMenuInput{Revision: cmdkernel.Key(p.fileBody.Text())}, a.exports.Slot().Busy || p.fileJob.Busy || !p.hasSource() && !p.fileBody.Loaded(), false)
	if p.fileJob.Err != "" {
		v.Error, v.ErrorTip = jobErrorFor(c, &p.fileJob), p.fileJob.Err
	}
	if p.info.Notice() != "" {
		v.Message = tr(c, p.info.Notice())
	}
	paint := a.paint(c)
	for name, image := range appIcons {
		v.Icons = append(v.Icons, filebodyview.Icon{Name: name, Image: image, Color: paint.Icon(name)})
	}
	f.model = f.model.WithSurface(v)
	return f
}

func previewSize(c *ui.Context, n int64) string {
	switch {
	case n < 0:
		return tr(c, "大小未知")
	case n < 1024:
		return fmt.Sprintf(tr(c, "%d 字节"), n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
}

type bodyMenuInput struct {
	cmdexec.Empty
	Columns         string  `json:"columns,omitempty"`
	WrapEditor      string  `json:"wrapEditor,omitempty"`
	Wrap            *bool   `json:"wrap,omitempty"`
	Side            string  `json:"side,omitempty"`
	IgnoreSpace     *bool   `json:"ignoreSpace,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Scope           string  `json:"scope,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Context         string  `json:"context,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Whitespace      *bool   `json:"whitespace,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Path            string  `json:"path,omitempty"`
	Revision        string  `json:"revision,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Query           *string `json:"query,omitempty"`
	Panel           string  `json:"panel,omitempty"`
	Visible         *bool   `json:"visible,omitempty"`
}
