// Package filecontent reads one file of a comparison into a document that is
// ready to show, for the pages that open files and for the ones that only look
// at one. It knows no page: whoever asked checks its own target before the
// result replaces what is on screen.
package filecontent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"xggit/internal/detailread"
	"xggit/internal/diagnostic"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/patchread"
	"xggit/internal/previewexec"
	"xggit/internal/previewrender"
	"xggit/internal/readtarget"

	"github.com/egoist/mygo/ui/editor"
)

// Content is what one reading of a file gives. A notice stands in for a file
// that has no readable text.
type Content struct {
	Repo                               *gitread.Repo
	Binding                            *gitread.Binding
	Revision, Path, ImageData, Message string
	Raw                                []byte
	Model                              *filereading.Model
	Headers                            *DiffHeaders
	Stats                              *gitread.LineStats
	Outline                            *Outline
	Mode                               int
	NoticeOnly, Large                  bool
	Module                             *gitread.SubmoduleInfo
	FileSize, DiffSize                 int64
}

// Reader reads files with the program's shared cache and drawing process.
type Reader struct {
	Cache    *Cache
	Renderer *previewrender.Renderer
	// BlockKey names a Markdown block's text to commands.
	BlockKey func(string) string
}

// Selected is the outcome of choosing a file and reading it.
type Selected struct {
	Selection             detailread.SelectionResult
	Content               *Content
	Failure, ContentError error
}

func (reader Reader) Select(ctx context.Context, repo *gitread.Repo, selection detailread.Selection, file detailread.FileRequest) Selected {
	var result Selected
	result.Selection, result.Failure = detailread.Select(ctx, repo, selection)
	if result.Failure == nil && result.Selection.File.Path != "" {
		file.File = result.Selection.File
		result.Content, result.ContentError = reader.Read(ctx, repo, file)
	}
	return result
}

func (reader Reader) SelectMerge(ctx context.Context, repo *gitread.Repo, cache *gitread.MergeChanges, selection detailread.Selection, file detailread.FileRequest, owner context.Context) (Selected, *gitread.PendingMerge) {
	var files []gitread.File
	var pending *gitread.PendingMerge
	var err error
	if owner != nil {
		files, pending, err = cache.First(ctx, owner, repo, file.Comparison)
	} else {
		var ok bool
		files, ok = cache.Cached(ctx, repo, file.Comparison)
		if !ok {
			return reader.Select(ctx, repo, selection, file), nil
		}
	}
	if err != nil || len(files) == 0 {
		return Selected{Failure: err}, nil
	}
	result := reader.Select(ctx, repo, detailread.Selection{File: files[0]}, file)
	if pending.NeedsPaths() && result.ContentError != nil {
		// A failed preview must still leave the other files accessible.
		files, pending, err = pending.Expand(ctx, repo, file.Comparison)
		if err != nil {
			return Selected{Failure: err}, nil
		}
	}
	result.Selection.Files = files
	return result, pending
}

// Validate the same pair for the renderer and cache admission. A type
// change deletes and adds whole files, so both context sizes must agree
// byte for byte, including modes, binary notices and EOF markers.
func (p payload) parsedPatches() (editor.FilePatch, editor.FilePatch, error) {
	full, err := patchread.Parse(p.Patch, p.File.Path, p.File.Status)
	if err != nil {
		return editor.FilePatch{}, editor.FilePatch{}, fmt.Errorf("解析 diff：%w", err)
	}
	if bytes.Equal(p.Patch, p.HeaderPatch) {
		return full, full, nil
	}
	if p.File.Status != "T" {
		headers, err := patchread.Parse(p.HeaderPatch, p.File.Path, p.File.Status)
		if err != nil {
			return editor.FilePatch{}, editor.FilePatch{}, fmt.Errorf("解析 diff 标题：%w", err)
		}
		if samePatchChanges(full, headers) {
			return full, headers, nil
		}
	}
	return editor.FilePatch{}, editor.FilePatch{}, fmt.Errorf("文件在读取 Diff 时发生变化，请刷新重试")
}

func (reader Reader) Read(ctx context.Context, r *gitread.Repo, request detailread.FileRequest) (*Content, error) {
	ctx = r.Context(ctx)
	data, err := reader.Cache.load(ctx, r, request)
	mode, scope := request.Mode, request.Scope
	if err != nil {
		return nil, err
	}
	f := data.File
	rev, path := data.Revision, data.Path
	if data.MissingConflict {
		return &Content{Repo: r, Binding: gitread.BindingFromContext(ctx), Revision: rev, Path: path, Message: "此冲突不存在所选版本（新增或删除的一侧）", NoticeOnly: true}, nil
	}
	if data.Module != nil {
		return &Content{Repo: r, Binding: gitread.BindingFromContext(ctx), Revision: rev, Path: path, Module: data.Module, NoticeOnly: true}, nil
	}
	if data.Large {
		return &Content{Repo: r, Binding: gitread.BindingFromContext(ctx), Revision: rev, Path: path, Large: true, FileSize: data.SelectedSize, DiffSize: data.DiffSize, NoticeOnly: true}, nil
	}
	patch, headerPatch := data.Patch, data.HeaderPatch
	raw, blobErr := data.Raw, data.BlobError
	hasDiff := false
	var documentPatch editor.FilePatch
	var documentHeaders []editor.PatchHunk
	documentHasPatch, documentFullPatch := false, false
	var diffHeaders *DiffHeaders
	var stats *gitread.LineStats
	diffNotice := ""
	var metadata editor.FilePatch
	if len(patch) > 0 {
		var headers editor.FilePatch
		metadata, headers, err = data.parsedPatches()
		if err != nil {
			return nil, err
		}
		stats = statsForPatch(metadata)
		textDiff := !metadata.Binary && len(metadata.Hunks) > 0
		if textDiff && !readableText(patch) {
			diffNotice = "Diff 包含非 UTF-8 或 NUL 字节，已显示所选版本"
		} else if textDiff {
			hasDiff = true
			documentPatch, documentHasPatch = metadata, true
			if len(metadata.Hunks) == 1 && metadata.Hunks[0].OldStart <= 1 && metadata.Hunks[0].NewStart <= 1 {
				documentFullPatch = true
				documentHeaders = headers.Hunks
				diffHeaders = NewDiffHeaders(headers)
			}
		}
	}
	if mode == 0 && (scope == "untracked" || f.Status == "?") && blobErr == nil {
		stats = statsForUntracked(raw)
	}
	hasSource := false
	var imageData string
	msg := diffNotice
	if data.PatchLimited {
		msg = "Diff 超过读取上限，已显示所选版本源码"
	}
	if blobErr != nil {
		msg = blobErr.Error()
		if errors.Is(blobErr, gitread.ErrObjectUnavailable) {
			msg = "本地对象不可用；补全本地对象后刷新重试，不会自动联网"
			if r.Endpoint.Host != "" {
				msg = "远端对象不可用；补全远端对象后刷新重试，不会自动拉取"
			}
		}
	} else {
		if readableText(raw) {
			hasSource = true
		}
		var imageErr error
		imageData, imageErr = reader.previewImage(ctx, path, raw)
		if imageErr != nil && strings.EqualFold(filepath.Ext(path), ".svg") {
			msg = "SVG 无法预览，已显示源码"
		}
		if !hasSource && imageData == "" {
			msg = "二进制或不支持的文件类型"
			if metadata.Binary || stats != nil && stats.Binary {
				msg = "二进制文件 · 无文本差异预览"
			}
		}
	}
	if !hasDiff && msg == "" && mode == 0 && scope != "conflicts" && imageData == "" {
		switch {
		case len(raw) == 0 && (f.Status == "A" || f.Status == "?") && request.Side == 0:
			msg = "新增空文件 · 0 字节"
		case len(raw) == 0 && f.Status == "D":
			msg = "删除空文件 · 0 字节"
		case metadata.Binary:
			msg = "没有可显示的文本差异"
		case metadata.OldMode != "" && metadata.NewMode != "" && metadata.OldMode != metadata.NewMode:
			msg = "文件模式 · " + metadata.OldMode + " → " + metadata.NewMode
		case strings.HasPrefix(f.Status, "R") && f.Path != f.OldPath && f.OldPath != "":
			msg = "文件重命名"
			if f.Status == "R100" {
				msg = "文件重命名 · 内容未变"
			}
		case len(patch) > 0 || request.Comparison.IgnoreSpace && f.Status == "M":
			msg = "没有可显示的文本差异"
		}
	}
	// Resource reads stay bound to this selected version and source path.
	var outline *Outline
	if strings.EqualFold(filepath.Ext(path), ".md") {
		outline = NewOutline(string(raw), reader.BlockKey)
	}
	sourceText := ""
	if hasSource {
		sourceText = editor.NewBuffer(string(raw)).String()
	}
	document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: sourceText, SourcePath: path, OldLanguagePath: f.OldPath, NewLanguagePath: f.Path, HasPatch: documentHasPatch, FullPatch: documentFullPatch}, documentPatch, documentHeaders)
	if readtarget.Mutable(rev) || readtarget.MutableComparison(request.Comparison, scope) {
		document = document.WithMutableReading(hasSource && readtarget.Mutable(rev), patch, headerPatch)
	}
	model, err := filereading.New(document, hasSource)
	if err != nil {
		return nil, err
	}
	binding := gitread.BindingFromContext(ctx)
	return &Content{Repo: r, Binding: binding, Revision: rev, Path: path, Raw: raw, Model: model, Headers: diffHeaders, Stats: stats, Outline: outline, ImageData: imageData, Message: msg, Mode: mode}, nil
}

func (reader Reader) previewImage(ctx context.Context, name string, data []byte) (encoded string, result error) {
	if previewexec.ImageExtension(name) {
		var done func(string, int)
		ctx, done = diagnostic.Default.Begin(ctx, "", "app", "preview-image")
		defer func() { r, c := gitread.ClassifyDiagnosticError(result); done(r, c) }()
	}
	return previewexec.RenderImageData(ctx, reader.Renderer, name, data, 2)
}
