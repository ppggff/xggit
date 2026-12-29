package body

import (
	"fmt"

	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// TextFrame contains the detached model data of the current reader.
// Native fonts, textures and command mounts remain on the window.
type TextFrame struct {
	Values  filebodyview.Values
	Targets [2]string
}

func (s State) InstalledDocument(version uint64) (filebodyview.Document, error) {
	if (s.model.HasSource() || s.model.HasPatch()) && version == 0 {
		return filebodyview.Document{}, fmt.Errorf("文件正文缺少已安装的文档合同")
	}
	var doc filebodyview.Document
	if s.model != nil {
		doc = s.model.Document()
	}
	data := doc.Values()
	if s.model.HasSource() && data.SourcePath == "" || s.model.HasPatch() && !data.HasPatch {
		return filebodyview.Document{}, fmt.Errorf("文件正文缺少已校验的源码或 Git patch")
	}
	return doc, nil
}

type TextInput struct {
	Kind                     pagekind.Kind
	Scene, Token, Document   string
	Version                  uint64
	Delivery                 filebodyview.Delivery
	Loading, FileBusy, Ready bool
	Preview, Layout          int
}

// TextSurface gives native mounting and saved placement the same target.
func TextSurface(kind pagekind.Kind, preview int) string {
	if preview == 2 {
		return "preview"
	}
	if preview == 0 && kind != pagekind.Artifact {
		return "diff"
	}
	return "source"
}

func (s State) TextFrame(in TextInput) TextFrame {
	source := s.model.HasSource()
	ready := in.Ready || in.Kind == pagekind.Artifact && source && !in.FileBusy
	frame := TextFrame{Values: filebodyview.Values{Scene: in.Scene, Token: in.Token, DocumentID: in.Document, ReadingVersion: in.Version, TextAvailable: source, Disabled: in.Loading || !ready}}
	if in.Delivery.Version == in.Version {
		frame.Values.Delivery = in.Delivery
	}
	frame.Values.Kind = TextSurface(in.Kind, in.Preview)
	switch frame.Values.Kind {
	case "diff":
		frame.Targets[0] = "new"
		if in.Layout == 0 {
			frame.Targets = [2]string{"old", "new"}
		}
	case "source":
		frame.Targets[0] = "source"
	}
	if frame.Values.Disabled || !source && !s.model.HasPatch() {
		frame.Targets = [2]string{}
	}
	return frame
}

func (f *TextFrame) ReaderKeys(target, find, gotoKey, identity, focusID, focusKind string, serial uint64) {
	values := &f.Values
	switch target {
	case "source":
		values.SourceFindKey, values.SourceGoToKey = find, gotoKey
	case "old":
		values.OldFindKey, values.OldGoToKey = find, gotoKey
	case "new":
		values.NewFindKey, values.NewGoToKey = find, gotoKey
	default:
		return
	}
	if focusKind != "" && focusID == identity {
		values.ReaderFocusTarget, values.ReaderFocusKind, values.ReaderFocusSerial = target, focusKind, serial
	}
}
func (f *TextFrame) ShowReviews(loading bool, sameSnapshot func() bool) bool {
	return f.Values.Kind == "diff" && !loading && (!f.Values.Disabled || sameSnapshot())
}

func SourceLabels(options *filebodyview.Options, sources []UIDiffSource, commits [2]gitread.Commit, emptyTree string, text, short func(string) string) {
	for i, source := range sources {
		role := text([2]string{"旧侧", "新侧"}[i])
		version, path := short(source.Revision), source.Path
		if source.Revision == emptyTree {
			version = text("空树")
		}
		if path == "" {
			path = text("此侧无文件")
		}
		tip := source.Revision + "\n" + path
		if title := commits[i].Subject(); title != "" {
			tip = title + "\n" + tip
		}
		options.DiffSources[i] = filebodyview.DiffSource{Label: role + " " + version, Tooltip: tip}
	}

}

func TextLabels(options *filebodyview.Options, context string, text func(string) string) {
	var n int
	if context != "full" {
		fmt.Sscanf(context, "%d", &n)
	}
	if n == 0 {
		n = -1
	}
	options.ContextLines = n
	options.DiffLabels = filebodyview.DiffLabels{
		CommentSelection: text("评论选中行"),
		Up:               text("展开上方 20 行"),
		Down:             text("展开下方 20 行"),
		AllAbove:         text("展开上方全部隐藏行"),
		AllBelow:         text("展开下方全部隐藏行"),
		All:              text("展开此段"),
		Omitted:          text("省略 %d 行"),
	}
	options.ReaderLabels = filebodyview.ReaderLabels{
		InvalidPattern:  text("正则无效"),
		MissingBracket:  text("正则无效 · 缺少 ]"),
		NoMatches:       text("没有匹配"),
		Position:        text("当前 %d 行 · %d 列   共 %d 行"),
		InvalidPosition: text("请输入有效位置（1–%d 行）"),
		FindText:        text("查找文本"),
		GoToText:        text("跳转到行"),
		CloseFind:       text("关闭文件内查找"),
		CloseGoTo:       text("关闭文件跳行"),
		CaseSensitive:   text("区分大小写"),
		WholeWord:       text("全词匹配"),
		Regexp:          text("正则表达式"),
		InSelection:     text("仅选中范围"),
		Previous:        text("上一个匹配"),
		Next:            text("下一个匹配"),
	}

}
