package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"xggit/internal/detailread"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/patchread"
	"xggit/internal/previewrender"
	"xggit/internal/readingcontrol"

	"github.com/egoist/mygo/ui/editor"
)

// fileContent is a concrete prepared reading result, never a caller-provided
// install callback. Execution and snapshot ports validate the original target
// before this model can replace a page's installed document.
type fileContent struct {
	repo                               *gitread.Repo
	binding                            *gitread.Binding
	revision, path, imageData, message string
	raw                                []byte
	model                              *filereading.Model
	diffHeaders                        *diffHeaderMetadata
	stats                              *fileChangeStats
	toc                                *markdownTOC
	mode                               int
	noticeOnly, large                  bool
	module                             *gitread.SubmoduleInfo
	fileSize, diffSize                 int64
}

func (v *fileContent) install(a *App, p *page) {
	p.bodyDelivery = filebodyview.Delivery{}
	p.bodyImageData = v.imageData
	p.body = v.model
	p.bodyDocumentVersion++
	p.pageState = p.withSource(v.revision, v.path)
	if v.noticeOnly {
		p.pageState = p.withPreview(1)
		p.message = v.message
		p.module = v.module
		p.largeFile = v.large
		p.fileSize, p.diffSize = v.fileSize, v.diffSize
		return
	}
	p.raw, p.body, p.diffHeaders = v.raw, v.model, v.diffHeaders
	a.configurePageDiff(p)
	// Freshly reconstructed readers start on the requested file side.
	// A saved reading pose, when present, is applied below.
	if p.SinglePath != "" && p.Side == 1 && p.hasDiff() {
		pose := p.body.Reading()
		pose.Diff.OldActive = true
		p.body.Install(pose)
	}
	setLoadedFileStats(p, v.stats)
	p.toc = v.toc
	a.installMarkdownRead(p, v.repo, v.revision, v.path, v.binding, v.toc)
	p.message = v.message
	if v.mode == 1 || !p.hasDiff() {
		p.pageState = p.withPreview(1)
	}
	if p.pendingLine > 0 && p.hasSource() {
		after, err := p.body.PlanReader("source", readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(p.pendingLine), HasLine: true}, p.body.Reading(), a.fileBodyDiffOptions(p))
		if err == nil {
			p.body.Install(after)
			p.bodyReadingVersion++
			p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
		}
		p.pendingLine = 0
	}
	restoreReadingPreview(p)
	if anchor := p.pendingComment; anchor != nil && anchor.Path == p.currentPath && p.hasDiff() {
		a.revealCommentLine(p, anchor.Side, anchor.Line)
		p.pendingComment = nil
	}
}

func (a *App) revealCommentLine(p *page, side string, number int) {
	mapping := filebodyview.CommentLines(p.body.Document(), side == "old")
	for i, line := range mapping {
		if line == number {
			after, err := p.body.PlanReader(side, readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(i + 1), HasLine: true}, p.body.Reading(), a.fileBodyDiffOptions(p))
			if err == nil {
				p.body.Install(after)
				p.bodyReadingVersion++
				p.bodyDelivery = filebodyview.Delivery{Kind: "reveal", Version: p.bodyReadingVersion}
			}
			break
		}
	}
}

func readFile(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, mode, side int, scope string, fullContext bool, f gitread.File, preview ...*App) (*fileContent, error) {
	return readFileLimit(ctx, r, comp, mode, side, scope, fullContext, f, gitread.MaxBlob, preview...)
}
func readFileLimit(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, mode, side int, scope string, fullContext bool, f gitread.File, limit int, preview ...*App) (*fileContent, error) {
	return readFilePolicy(ctx, r, comp, mode, side, scope, fullContext, f, limit, false, preview...)
}
func readFilePolicy(ctx context.Context, r *gitread.Repo, comp gitread.Comparison, mode, side int, scope string, fullContext bool, f gitread.File, limit int, strict bool, preview ...*App) (*fileContent, error) {
	reader := fileContentReader{cache: &filePayloadCache{}}
	if len(preview) > 0 && preview[0] != nil {
		reader = preview[0].fileReader()
	}
	return reader.read(ctx, r, detailread.FileRequest{Comparison: comp, Mode: mode, Side: side, Scope: scope, File: f, Limit: limit, Strict: strict})
}

type fileContentReader struct {
	cache    *filePayloadCache
	renderer *previewrender.Renderer
}

func (a *App) fileReader() fileContentReader {
	return fileContentReader{cache: &a.fileCache, renderer: a.renderer}
}

// The worker receives a read-only repository and detached selection values.
// No page, navigation state or publication capability crosses this boundary.
type selectedFileResult struct {
	selection             detailread.SelectionResult
	content               *fileContent
	failure, contentError error
}

func (reader fileContentReader) readSelection(ctx context.Context, repo *gitread.Repo, selection detailread.Selection, file detailread.FileRequest) selectedFileResult {
	var result selectedFileResult
	result.selection, result.failure = detailread.Select(ctx, repo, selection)
	if result.failure == nil && result.selection.File.Path != "" {
		file.File = result.selection.File
		result.content, result.contentError = reader.read(ctx, repo, file)
	}
	return result
}

func (reader fileContentReader) readMergeSelection(ctx context.Context, repo *gitread.Repo, cache *gitread.MergeChanges, selection detailread.Selection, file detailread.FileRequest, owner context.Context) (selectedFileResult, *gitread.PendingMerge) {
	var files []gitread.File
	var pending *gitread.PendingMerge
	var err error
	if owner != nil {
		files, pending, err = cache.First(ctx, owner, repo, file.Comparison)
	} else {
		var ok bool
		files, ok = cache.Cached(ctx, repo, file.Comparison)
		if !ok {
			return reader.readSelection(ctx, repo, selection, file), nil
		}
	}
	if err != nil || len(files) == 0 {
		return selectedFileResult{failure: err}, nil
	}
	result := reader.readSelection(ctx, repo, detailread.Selection{File: files[0]}, file)
	if pending.NeedsPaths() && result.contentError != nil {
		// A failed preview must still leave the other files accessible.
		files, pending, err = pending.Expand(ctx, repo, file.Comparison)
		if err != nil {
			return selectedFileResult{failure: err}, nil
		}
	}
	result.selection.Files = files
	return result, pending
}

// Validate the same pair for the renderer and cache admission. A type
// change deletes and adds whole files, so both context sizes must agree
// byte for byte, including modes, binary notices and EOF markers.
func (p filePayload) parsedPatches() (editor.FilePatch, editor.FilePatch, error) {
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

func (reader fileContentReader) read(ctx context.Context, r *gitread.Repo, request detailread.FileRequest) (*fileContent, error) {
	ctx = r.Context(ctx)
	payload, err := reader.cache.load(ctx, r, request)
	mode, scope := request.Mode, request.Scope
	if err != nil {
		return nil, err
	}
	f := payload.File
	rev, path := payload.Revision, payload.Path
	if payload.MissingConflict {
		return &fileContent{repo: r, binding: gitread.BindingFromContext(ctx), revision: rev, path: path, message: "此冲突不存在所选版本（新增或删除的一侧）", noticeOnly: true}, nil
	}
	if payload.Module != nil {
		return &fileContent{repo: r, binding: gitread.BindingFromContext(ctx), revision: rev, path: path, module: payload.Module, noticeOnly: true}, nil
	}
	if payload.Large {
		return &fileContent{repo: r, binding: gitread.BindingFromContext(ctx), revision: rev, path: path, large: true, fileSize: payload.SelectedSize, diffSize: payload.DiffSize, noticeOnly: true}, nil
	}
	patch, headerPatch := payload.Patch, payload.HeaderPatch
	raw, blobErr := payload.Raw, payload.BlobError
	hasDiff := false
	var documentPatch editor.FilePatch
	var documentHeaders []editor.PatchHunk
	documentHasPatch, documentFullPatch := false, false
	var diffHeaders *diffHeaderMetadata
	var stats *fileChangeStats
	diffNotice := ""
	var metadata editor.FilePatch
	if len(patch) > 0 {
		var headers editor.FilePatch
		metadata, headers, err = payload.parsedPatches()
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
				diffHeaders = newDiffHeaderMetadata(headers)
			}
		}
	}
	if mode == 0 && (scope == "untracked" || f.Status == "?") && blobErr == nil {
		stats = statsForUntracked(raw)
	}
	hasSource := false
	var imageData string
	msg := diffNotice
	if payload.PatchLimited {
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
		imageData, imageErr = reader.previewImage(ctx, path, raw, 2)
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
	var toc *markdownTOC
	if strings.EqualFold(filepath.Ext(path), ".md") {
		toc = newMarkdownTOC(string(raw))
	}
	sourceText := ""
	if hasSource {
		sourceText = editor.NewBuffer(string(raw)).String()
	}
	document := filebodyview.NewDocument(filebodyview.DocumentValues{Source: sourceText, SourcePath: path, OldLanguagePath: f.OldPath, NewLanguagePath: f.Path, HasPatch: documentHasPatch, FullPatch: documentFullPatch}, documentPatch, documentHeaders)
	if mutableReadingRevision(rev) || mutableReadingComparison(request.Comparison, scope) {
		document = document.WithMutableReading(hasSource && mutableReadingRevision(rev), patch, headerPatch)
	}
	model, err := filereading.New(document, hasSource)
	if err != nil {
		return nil, err
	}
	binding := gitread.BindingFromContext(ctx)
	return &fileContent{repo: r, binding: binding, revision: rev, path: path, raw: raw, model: model, diffHeaders: diffHeaders, stats: stats, toc: toc, imageData: imageData, message: msg, mode: mode}, nil
}
