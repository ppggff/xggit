package app

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/refname"
)

// UICopyTarget describes a finite, already loaded value, never copied text.
type UICopyTarget struct {
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Revision string `json:"revision"`
}

type copyValue struct{ kind, target, label, text string }

func copyMetadataKind(kind string) bool {
	switch kind {
	case "file-name", "file-path", "file-absolute", "file-old-path", "ref-name", "ref-full", "worktree-path", "hunk-header", "hunk-section":
		return true
	}
	return false
}

func copyPathKnown(p *page, target string) bool {
	if p == nil || p.loadingSnapshot || target == "" {
		return false
	}
	_, file := p.files.Listed(target)
	dir := p.files.Tree().IsFolder(target)
	return file || dir || target == p.currentPath
}

func copyPathValues(p *page, target string) []copyValue {
	if !copyPathKnown(p, target) {
		return nil
	}
	values := []copyValue{{"file-name", target, "复制名称", path.Base(target)}, {"file-path", target, "复制仓库相对路径", target}}
	if dir := p.files.Tree().IsFolder(target); !dir {
		values[0].label = "复制文件名"
	}
	if p.repo != nil && p.repo.Endpoint.Host == "" && !p.repo.Bare && filepath.IsLocal(target) {
		values = append(values, copyValue{"file-absolute", target, "复制工作区绝对路径", filepath.Join(p.repo.Path, filepath.FromSlash(target))})
	}
	if file, ok := p.files.Listed(target); ok && file.OldPath != "" && file.OldPath != target {
		values = append(values, copyValue{"file-old-path", target, "复制旧版本相对路径", file.OldPath})
	}
	return values
}

func (a *App) copyHeaderValues(p *page) []copyValue {
	if p == nil || !p.hasDiff() || p.fileJob.Busy || p.loadingSnapshot {
		return nil
	}
	view, err := p.fileBody.Model().DiffView(p.fileBodyReadingValue(), a.fileBodyDiffOptions(p))
	if err != nil {
		return nil
	}
	var values []copyValue
	headers := view.Headers
	if len(view.Visible) > 0 {
		headers = nil
		for _, h := range view.Visible {
			headers = append(headers, p.fileBody.Headers().Header(h))
		}
	}
	for _, header := range headers {
		target := cmdkernel.Key([]string{a.fileBodyDocumentIdentity(p), header})
		values = append(values, copyValue{"hunk-header", target, "复制完整段落标题", header})
		if _, section, ok := strings.Cut(strings.TrimPrefix(header, "@@"), "@@ "); ok && section != "" {
			values = append(values, copyValue{"hunk-section", target, "复制函数上下文", section})
		}
	}
	return values
}

func (a *App) copyMetadata(s *session, p *page, kind, target string) (string, error) {
	var values []copyValue
	switch kind {
	case "file-name", "file-path", "file-absolute", "file-old-path":
		values = copyPathValues(p, target)
	case "hunk-header", "hunk-section":
		values = a.copyHeaderValues(p)
	case "ref-name", "ref-full":
		for _, ref := range s.refs {
			if ref.Name == target {
				if kind == "ref-full" {
					return ref.Name, nil
				}
				return refname.Label(ref.Name), nil
			}
		}
	case "worktree-path":
		if p.repo != nil && target == p.repo.Path {
			return p.repo.Path, nil
		}
		for _, wt := range s.worktrees {
			if wt.Path == target {
				return wt.Path, nil
			}
		}
	}
	for _, value := range values {
		if value.kind == kind && value.target == target {
			return value.text, nil
		}
	}
	return "", fmt.Errorf("复制目标已变化或不可用")
}

// Bounded discovery for the current file and visible diff headers. Arbitrary
// loaded tree rows are addressed by their path; no extra Git reads occur here.
func (a *App) copyTargets(p *page) []UICopyTarget {
	values := append(copyPathValues(p, p.currentPath), a.copyHeaderValues(p)...)
	out := make([]UICopyTarget, 0, min(128, len(values)))
	for _, value := range values {
		if len(out) == 128 {
			break
		}
		out = append(out, UICopyTarget{value.kind, value.target, clipboardKey(value.text)})
	}
	return out
}
