package clipboard

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

// Target describes a finite, already loaded value, never copied text.
type Target struct {
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Revision string `json:"revision"`
}

type Option struct{ Kind, Target, Label, Text string }

func MetadataKind(kind string) bool {
	switch kind {
	case "file-name", "file-path", "file-absolute", "file-old-path", "ref-name", "ref-full", "worktree-path", "hunk-header", "hunk-section":
		return true
	}
	return false
}

func Paths(target, old string, folder bool, repo *gitread.Repo) []Option {
	values := []Option{{"file-name", target, "复制名称", path.Base(target)}, {"file-path", target, "复制仓库相对路径", target}}
	if !folder {
		values[0].Label = "复制文件名"
	}
	if repo != nil && repo.Endpoint.Host == "" && !repo.Bare && filepath.IsLocal(target) {
		values = append(values, Option{"file-absolute", target, "复制工作区绝对路径", filepath.Join(repo.Path, filepath.FromSlash(target))})
	}
	if old != "" && old != target {
		values = append(values, Option{"file-old-path", target, "复制旧版本相对路径", old})
	}
	return values
}
func Headers(document string, headers []string) []Option {
	var values []Option
	for _, header := range headers {
		target := cmdkernel.Key([]string{document, header})
		values = append(values, Option{"hunk-header", target, "复制完整段落标题", header})
		if _, section, ok := strings.Cut(strings.TrimPrefix(header, "@@"), "@@ "); ok && section != "" {
			values = append(values, Option{"hunk-section", target, "复制函数上下文", section})
		}
	}
	return values
}
func Metadata(kind, target string, values []Option, repo *gitread.Repo, refs []gitread.Ref, worktrees []gitread.Worktree) (string, error) {
	switch kind {
	case "ref-name", "ref-full":
		for _, ref := range refs {
			if ref.Name == target {
				if kind == "ref-full" {
					return ref.Name, nil
				}
				return refname.Label(ref.Name), nil
			}
		}
	case "worktree-path":
		if repo != nil && target == repo.Path {
			return repo.Path, nil
		}
		for _, wt := range worktrees {
			if wt.Path == target {
				return wt.Path, nil
			}
		}
	}
	for _, v := range values {
		if v.Kind == kind && v.Target == target {
			return v.Text, nil
		}
	}
	return "", fmt.Errorf("复制目标已变化或不可用")
}
func Targets(values []Option) []Target {
	return targetLists(values, nil)
}
func targetLists(first, second []Option) []Target {
	const limit = 128
	out := make([]Target, 0, min(limit, len(first)+len(second)))
	for _, group := range [][]Option{first, second} {
		for _, v := range group[:min(len(group), limit-len(out))] {
			out = append(out, Target{v.Kind, v.Target, TextKey(v.Text)})
		}
	}
	return out
}
func FormField(field string, values map[string]string) bool {
	kind := values["kind"]
	if kind == "notification" {
		return field != "repository" && field != "page" && field != "scope"
	}
	if field == "repository" || field == "page" {
		if values["scope"] == "message-panel" {
			return false
		}
		return kind != "command-result" && kind != "operation"
	}
	if field == "target" {
		return MetadataKind(kind) || kind == "diagram" || kind == "markdown-code" || kind == "condition" || kind == "operation" || kind == "command-result" || kind == "hash" || kind == "short-hash" || kind == "message" || strings.HasPrefix(kind, "author-") || strings.HasPrefix(kind, "committer-")
	}
	return true
}

func NeedsPage(_, scope, kind string) bool {
	switch kind {
	case "command-result", "operation", "notification", "cli-connection", "cli-ai", "cli-usage":
		return false
	}
	return scope == "page" || scope == ""
}

// TextKey is the content revision shared with the Markdown index builder
// and with the command that eventually writes the selected text.
func TextKey(text string) string { return cmdkernel.Key(text) }
