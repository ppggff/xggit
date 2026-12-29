package body

import (
	"fmt"
	"path/filepath"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
)

// SurfaceInput describes one installed document. Optional values are
// resolved by the owning features, without giving them access to the frame.
type SurfaceInput struct {
	Kind                                                                   pagekind.Kind
	Path, Hint, Scope, Notice, Failure, ErrorLabel, DetailError            string
	File                                                                   gitread.File
	Comparison                                                             gitread.Comparison
	Preview, Side, Files, Layout, NavigationSide                           int
	Loading, Busy, DetailBusy, PanelHidden, Markdown, Displayed, NoMatches bool
	Explicit, Wrap, SourceWrap, ShowWhitespace                             bool
	Sides                                                                  []string
	Context, DiffToken, ScopeLabel                                         string
	Revealed                                                               [][2]int
	PathMenu                                                               []filebodyview.MenuItem
	Locate                                                                 func(int) FileActions
	Counts                                                                 func() map[string]int
	Remote                                                                 bool
	HashLength                                                             int
	ParentID                                                               func(string, []string, int) string
}

type FileActions struct {
	HistoryRevision, HistoryPath, BlameRevision, BlamePath string
	HistoryAvailable, BlameAvailable                       bool
}

func (s State) Views(path string, markdown bool) []string {
	out := []string{}
	if s.model.HasPatch() {
		out = append(out, "diff")
	}
	if s.model.HasSource() {
		out = append(out, "source")
	}
	if s.CanPreview(path, markdown) {
		out = append(out, "preview")
	}
	return out
}

func (s State) Surface(f MenuBuilder, in *SurfaceInput) filebodyview.Surface {
	text := f.Text
	markdown := in.Preview == 2 && in.Markdown && strings.EqualFold(filepath.Ext(in.Path), ".md")
	v := filebodyview.Surface{
		Path: in.Path, PathHint: in.Hint, BasePath: filepath.Base(in.Path), Loading: in.Loading,
		FileMenuLabel: text("文件操作"), SeparatorLabel: text("文件工具栏分隔线"),
		Zoom: s.Zoom(), ImageX: s.X(), ImageY: s.Y(), Markdown: markdown, TOC: markdown,
		HasImage: in.Preview == 2 && s.Image() != "",
	}
	if v.Path == "" {
		v.BasePath = ""
	}
	if file := in.File; file.Path == in.Path && file.Stats != nil {
		if file.Stats.Binary {
			v.FileStats = text("二进制")
		} else if file.Stats.Added != 0 || file.Stats.Deleted != 0 {
			v.FileStats = fmt.Sprintf("+%d −%d", file.Stats.Added, file.Stats.Deleted)
		}
	}
	v.ImageData = s.Image()
	v.Panel = f.control(text("文件"), text("显示/收起文件栏"), "panel", "layout.panel", MenuInput{Panel: "files", Visible: cmdexec.Bool(in.PanelHidden)}, false, in.PanelHidden)

	v.Options = append(v.Options, f.copyCurrent(in.Path))
	v.PathMenu = in.PathMenu
	v.CopyHeaderLabel, v.CopySectionLabel = text("复制完整段落标题"), text("复制函数上下文")

	if !s.TextBlocked() {
		for _, view := range s.Views(in.Path, in.Markdown) {
			label := map[string]string{"diff": "Diff", "source": text("源码"), "preview": text("预览")}[view]
			index := map[string]int{"diff": 0, "source": 1, "preview": 2}[view]
			item := f.item(label, "file.view", MenuInput{Mode: view}, false, index == in.Preview)
			v.Views = append(v.Views, filebodyview.Choice{Key: item.Key, Label: item.Label, Selected: item.Checked})
		}
	}

	s.fileMenu(f, in, &v)
	s.diffMenu(f, in, &v)
	s.editorMenu(f, in, &v)
	s.notices(f, in, &v)
	if s.HasModule() {
		s.moduleInfo(f, in, &v)
	}
	s.largeFile(f, in, &v)
	s.previewControls(f, in, &v)
	return v
}

func (s State) fileMenu(f MenuBuilder, in *SurfaceInput, v *filebodyview.Surface) {
	text := f.Text
	actions := func(side int) []filebodyview.MenuItem {
		loc := in.Locate(side)
		return []filebodyview.MenuItem{
			f.item(text("文件历史"), "file.history", MenuInput{Path: loc.HistoryPath, Revision: loc.HistoryRevision}, !loc.HistoryAvailable, false),
			f.item("Blame", "file.blame", MenuInput{Path: loc.BlamePath, Revision: loc.BlameRevision}, !loc.BlameAvailable || in.File.Mode == "160000" || in.File.Status == "submodule" || s.HasModule(), false),
		}
	}
	v.FileMenu = actions(in.NavigationSide)
	if in.Scope != "conflicts" {
		v.FileMenu = append(v.FileMenu, filebodyview.MenuItem{Label: text("新版本"), Children: actions(0)}, filebodyview.MenuItem{Label: text("旧版本"), Children: actions(1)})
	}
	if in.Comparison.IgnoreSpace {
		v.Ignore = f.control(text("忽略空白"), "", "", "comparison.configure", MenuInput{IgnoreSpace: cmdexec.Bool(false)}, false, false)
	}
}

func (s State) diffMenu(f MenuBuilder, in *SurfaceInput, v *filebodyview.Surface) {
	text := f.Text
	if in.Preview == 0 && s.model.HasPatch() {
		if in.Kind == pagekind.Compare && in.Explicit {
			v.FileMenu = append(v.FileMenu, f.item(text("查看修改此文件的提交"), "layout.panel", MenuInput{Panel: "comparison-file-history", Visible: cmdexec.Bool(true)}, false, false))
		}
		label, tip, icon, columns := text("双栏 Diff"), text("当前双栏 · 点击切换为单栏"), "diff-double", "1"
		if in.Layout == 1 {
			label, tip, icon, columns = text("单栏 Diff"), text("当前单栏 · 点击切换为双栏"), "diff-single", "2"
		}
		v.Columns = f.control(label, tip, icon, "editor.configure", MenuInput{Columns: columns}, false, columns == "1")
		full := in.Context == "full"
		direction := "all"
		if full {
			direction = "collapse"
		}
		v.Options = append(v.Options, f.item(text("全文"), "diff.expand", MenuInput{Direction: direction, ProjectionToken: in.DiffToken}, false, full))
		if !full && len(in.Revealed) > 0 {
			v.Options = append(v.Options, f.item(text("收起展开的上下文"), "diff.expand", MenuInput{Direction: "collapse", ProjectionToken: in.DiffToken}, false, false))
		}
		contexts := []filebodyview.MenuItem{}
		for _, context := range preferences.DiffContexts {
			contexts = append(contexts, f.item(ContextLabel(context, text), "diff.context", MenuInput{Context: context, ProjectionToken: in.DiffToken}, false, in.Context == context))
		}
		v.Options = append(v.Options, filebodyview.MenuItem{Label: text("Diff 上下文"), Children: contexts})
		v.Previous = f.control(text("上一改动"), text("上一改动"), "up", "diff.navigate", MenuInput{Direction: "previous"}, false, false)
		v.Next = f.control(text("下一改动"), text("下一改动"), "down", "diff.navigate", MenuInput{Direction: "next"}, false, false)
	}
}

func (s State) editorMenu(f MenuBuilder, in *SurfaceInput, v *filebodyview.Surface) {
	text := f.Text
	v.Options = append(v.Options,
		f.item(text("双栏 Diff"), "editor.configure", MenuInput{Columns: "2"}, false, in.Layout == 0),
		f.item(text("单栏 Diff"), "editor.configure", MenuInput{Columns: "1"}, false, in.Layout == 1),
		f.item(text("Diff 自动换行"), "editor.configure", MenuInput{WrapEditor: "diff", Wrap: cmdexec.Bool(!in.Wrap)}, false, in.Wrap),
		f.item(text("源码自动换行"), "editor.configure", MenuInput{WrapEditor: "source", Wrap: cmdexec.Bool(!in.SourceWrap)}, false, in.SourceWrap),
		f.item(text("忽略空白"), "comparison.configure", MenuInput{IgnoreSpace: cmdexec.Bool(!in.Comparison.IgnoreSpace)}, false, in.Comparison.IgnoreSpace),
		f.item(text("显示不可见字符"), "editor.configure", MenuInput{Whitespace: cmdexec.Bool(!in.ShowWhitespace)}, false, in.ShowWhitespace),
	)
	if in.Preview != 0 && (in.Comparison.Old != "" || in.Scope == "conflicts") {
		labels := []string{text("新版本"), text("旧版本")}
		if in.Scope == "conflicts" {
			v.SidesLabel = text("版本")
			labels = []string{text("工作区"), text("共同基准"), text("我方"), text("对方")}
		}
		for i, side := range in.Sides {
			item := f.item(labels[i], "file.side", MenuInput{Side: side}, false, in.Side == i)
			v.Sides = append(v.Sides, filebodyview.Choice{Key: item.Key, Label: item.Label, Selected: item.Checked})
		}
	}
}

func (s State) notices(f MenuBuilder, in *SurfaceInput, v *filebodyview.Surface) {
	text := f.Text
	if in.Failure != "" {
		v.Error, v.ErrorTip = in.ErrorLabel, in.Failure
	}
	if in.Notice != "" {
		v.Message = text(in.Notice)
		if modes, ok := strings.CutPrefix(in.Notice, "文件模式 · "); ok {
			v.Message = text("文件模式") + " · " + modes
		}
		if in.Notice == "文件重命名" || in.Notice == "文件重命名 · 内容未变" {
			v.Message = in.File.OldPath + " → " + in.File.Path + " · " + text(in.Notice)
		}
		if in.Notice == "二进制文件 · 无文本差异预览" {
			v.FileStats = ""
		}
		if in.Kind == pagekind.Working && !in.DetailBusy && in.DetailError == "" && in.Notice == "此范围没有文件改动" {
			v.EmptyTitle = fmt.Sprintf(text("%s范围内没有文件改动"), text(in.ScopeLabel))
			v.Message = ""
			counts := in.Counts()
			if len(counts) == 5 && counts["staged"] == 0 && counts["unstaged"] == 0 && counts["untracked"] == 0 && counts["conflicts"] == 0 && counts["all"] == 0 {
				v.EmptyTitle = text("工作区干净")
				v.Message = text("没有待提交的文件")
			} else if counts["all"] > 0 && in.Scope != "all" {
				if in.Scope == "conflicts" {
					v.EmptyTitle = text("没有冲突")
				}
				label := fmt.Sprintf(text("查看全部 %d 个文件"), counts["all"])
				v.EmptyAction = f.control(label, label, "", "comparison.configure", MenuInput{Scope: "all"}, false, false)
			}
		}
	}
	v.HideContent = in.Busy && !in.Displayed || in.Failure != "" && !s.model.HasPatch() && !s.model.HasSource() && !s.HasModule() && !(s.Image() != "") || in.Files == 0
	if in.Notice == "新增空文件 · 0 字节" || in.Notice == "删除空文件 · 0 字节" || in.Notice == "二进制文件 · 无文本差异预览" {
		v.HideContent = true
		v.Views = nil
		v.Markdown = false
		v.TOC = false
	}
	if in.Kind == pagekind.Working && in.NoMatches && in.Files > 0 && !in.Loading && v.Error == "" && !in.DetailBusy && !in.Busy {
		v.EmptyTitle = text("没有匹配的文件")
		v.EmptyAction = f.control(text("清除文件过滤"), text("清除文件过滤"), "", "files.filter", MenuInput{Query: cmdexec.Text("")}, false, false)
		v.HideContent = true
		v.Message = ""
	}
}

// SurfaceSources is borrowed only while the current toolbar is prepared.
// Do not read a native diff for a source view or scan the tree for an
// unfiltered working copy.
type SurfaceSources struct {
	Filter, Context string
	Roots           func() int
	Pose            func() filebodyview.Reading
	Compared        func() bool
	Page            func() Page
}

func (in *SurfaceInput) Observe(s State, sources SurfaceSources) {
	in.NoMatches = in.Kind == pagekind.Working && sources.Filter != "" && sources.Roots() == 0
	if in.Preview != 0 || !s.Model().HasPatch() {
		return
	}
	pose := sources.Pose()
	in.Explicit = in.Kind == pagekind.Compare && sources.Compared()
	in.DiffToken = sources.Page().DiffTokenAt(pose)
	in.Context = s.EffectiveContext(sources.Context)
	in.Revealed = pose.Diff.Revealed
}
