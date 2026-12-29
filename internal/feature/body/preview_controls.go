package body

import (
	"fmt"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
)

func (s State) moduleInfo(f MenuBuilder, in *SurfaceInput, v *filebodyview.Surface) {
	info := s.Module()
	text := func(key string) string {
		if in.Remote {
			if replacement := map[string]string{"本地未初始化": "远端未初始化", "本地 HEAD：": "远端 HEAD：", "本地有未提交改动": "远端有未提交改动", "记录的提交在本地不可用": "记录的提交在远端不可用", "打开本地子模块": "打开远端子模块"}[key]; replacement != "" {
				key = replacement
			}
		}
		return f.Text(key)
	}
	v.ModuleTitle, v.ModulePath = text("子模块"), info.Path
	v.RecordedLabel, v.Recorded, v.RecordedShort = strings.TrimSuffix(text("记录的提交："), "："), info.Recorded, f.Short(info.Recorded)
	v.CopyRecorded = f.control(text("复制记录的提交"), text("复制完整 hash"), "copy", "clipboard.copy", MenuInput{Kind: "submodule-recorded"}, false, false)
	if !info.Initialized {
		v.ModuleState = text("本地未初始化")
	} else {
		v.HeadLabel, v.Head, v.HeadShort = strings.TrimSuffix(text("本地 HEAD："), "："), info.LocalHead, f.Short(info.LocalHead)
		if info.Recorded != info.LocalHead && v.HeadShort == v.RecordedShort {
			pair := []string{info.Recorded, info.LocalHead}
			v.RecordedShort, v.HeadShort = in.ParentID(info.Recorded, pair, in.HashLength), in.ParentID(info.LocalHead, pair, in.HashLength)
		}
		v.CopyHead = f.control(text("复制本地 HEAD"), text("复制完整 hash"), "copy", "clipboard.copy", MenuInput{Kind: "submodule-head"}, false, false)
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
		v.OpenModule = f.control(text("打开本地子模块"), info.Path, "", "repo.open", MenuInput{Path: info.LocalPath}, in.Loading, false)
	}
	v.ModuleError = info.LocalError
}

func (s State) largeFile(f MenuBuilder, in *SurfaceInput, v *filebodyview.Surface) {
	text := f.Text
	if s.Large() {
		v.LargeNotice = fmt.Sprintf(text("所选版本 · %s"), PreviewSize(s.Size(), text))
		label := text("加载此文件")
		if s.DiffSize() > s.Size() {
			v.SelectedSize = fmt.Sprintf(text("比较涉及的最大文件 · %s"), PreviewSize(s.DiffSize(), text))
		}
		if max(s.DiffSize(), s.Size()) > gitread.MaxOutput {
			if s.Size() > gitread.MaxOutput {
				v.LimitNotice = text("所选文件超过 32 MiB，无法在此查看器中加载")
			} else {
				label = text("加载所选源码")
				v.LimitNotice = text("比较超过 32 MiB，仍可单独查看所选版本")
			}
		}
		if s.Size() <= gitread.MaxOutput {
			v.Load = f.control(label, label, "", "file.load", MenuInput{}, in.Loading || in.Busy, false)
		}
	}
}

func (s State) previewControls(f MenuBuilder, in *SurfaceInput, v *filebodyview.Surface) {
	text := f.Text
	if v.HasImage {
		v.PreviewLabel = text("预览")
		v.ResetLabel = text("重置")
		v.ImageFit = s.Fit()
		v.Fit = f.control(text("适合窗口"), text("适合窗口"), "", "image.zoom", MenuInput{Direction: "fit"}, false, s.Fit())
		v.ZoomReset = f.control(fmt.Sprintf("%.0f%%", s.Zoom()*100), text("重置预览比例"), "", "image.zoom", MenuInput{Direction: "reset"}, false, false)
		v.ZoomIn = f.control(text("放大"), "", "", "image.zoom", MenuInput{Direction: "in"}, false, false)
		v.ZoomOut = f.control(text("缩小"), "", "", "image.zoom", MenuInput{Direction: "out"}, false, false)
	}
	if in.Preview == 0 && !s.model.HasPatch() {
		v.EmptyText = text("此文件没有可显示的文本 patch")
	} else if in.Preview == 2 && !v.Markdown && !v.HasImage {
		v.EmptyText = text("此类型没有渲染预览，请查看源码")
	}
}
func PreviewSize(n int64, text func(string) string) string {
	switch {
	case n < 0:
		return text("大小未知")
	case n < 1024:
		return fmt.Sprintf(text("%d 字节"), n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
}

type ArtifactInput struct {
	Comparison                  gitread.Comparison
	Commit                      gitread.Commit
	Loading, Busy, ExportBusy   bool
	Failure, ErrorLabel, Notice string
}

func (s State) ArtifactSurface(f MenuBuilder, in ArtifactInput) filebodyview.Surface {
	text := f.Text
	label := text("统一 Diff")
	if s.ArtifactKind() == "patch" {
		label = text("比较 Patch")
	} else if s.ArtifactKind() == "mail-patch" {
		label = text("提交 Patch")
	}
	title := label + " · " + f.Short(in.Comparison.Old) + " → " + f.Short(in.Comparison.New)
	v := filebodyview.Surface{Path: title, BasePath: title, Loading: in.Loading, HideContent: !s.model.HasSource()}
	if s.ArtifactKind() == "mail-patch" && in.Commit.OID != "" && in.Commit.OID == in.Comparison.New {
		v.ArtifactSummary = strings.TrimSpace(in.Commit.Subject())
		if name := strings.TrimSpace(in.Commit.Author); name != "" && v.ArtifactSummary != "" {
			v.ArtifactSummary = name + " · " + v.ArtifactSummary
		}
	}
	v.Previous = f.control(text("复制全部"), text("复制全部"), "copy", "clipboard.copy", MenuInput{Kind: "artifact"}, in.Busy || !s.model.HasSource(), false)
	v.Next = f.control(text("导出文件"), text("导出文件"), "export", "artifact.export", MenuInput{Revision: cmdkernel.Key(s.Text())}, in.ExportBusy || in.Busy || !s.model.HasSource() && !s.Loaded(), false)
	if in.Failure != "" {
		v.Error, v.ErrorTip = in.ErrorLabel, in.Failure
	}
	if in.Notice != "" {
		v.Message = text(in.Notice)
	}

	return v
}
