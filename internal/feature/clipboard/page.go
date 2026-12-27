package clipboard

import (
	"fmt"
	"github.com/egoist/mygo/ui/markdown/parser"
	"iter"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

func (r Request) fromPage(p Page) (Value, string, error) {
	var v Value
	var err error
	kind, target := r.Kind, r.Target
	switch kind {
	case "todo-number", "thread-number", "comment-number":
		number, ok := p.Number(strings.TrimSuffix(kind, "-number"), target)
		if !ok {
			return Value{}, "", fmt.Errorf("协作存储不可用")
		}
		if number == 0 {
			return Value{}, "", fmt.Errorf("公开编号不可用")
		}
		v.Text = fmt.Sprintf("#%d", number)
	case "hash", "short-hash", "message", "author-name", "author-email", "committer-name", "committer-email":
		co, blame := p.Commit(target, kind == "hash")
		if blame && target != "" && kind == "message" {
			return Value{}, "", fmt.Errorf("Blame 行尚未读取完整提交信息")
		}
		if co.OID == "" {
			return Value{}, "", fmt.Errorf("提交尚未读取或已不在该页面")
		}
		target, v.Revision = co.OID, co.OID
		if co.SummaryOnly && kind != "hash" && kind != "short-hash" && kind != "author-name" {
			v.Pending, v.Expected = co, r.Revision
			v.Summary = feature.ClipboardSummary{Kind: kind, Target: co.OID}
			return v, target, nil
		}
		v.Text = CommitText(co, kind, p.Short)
	case "diagram", "markdown-code":
		raw, ok := p.Markdown()
		if !ok {
			return Value{}, "", fmt.Errorf("Markdown 文件尚未读取")
		}
		v.Text, err = block(raw, target, kind == "diagram")
		if err == nil {
			v.Path, v.Revision = p.File()
		}
	case "path":
		path, _ := p.File()
		if path == "" || target != "" && target != path {
			return Value{}, "", fmt.Errorf("文件路径已变化")
		}
		v.Text, target, v.Path = path, path, path
	case "condition":
		v.Text, err = p.Condition(target)
	case "artifact":
		var ready bool
		target, v.Text, ready = p.Artifact()
		if !ready {
			return Value{}, "", fmt.Errorf("Diff/Patch 尚未读取")
		}
	case "tag-object", "tag-target":
		target, v.Text, err = p.Tag(kind == "tag-object")
	case "submodule-recorded", "submodule-head":
		module := p.Module()
		if module == nil {
			return Value{}, "", fmt.Errorf("子模块尚未读取")
		}
		target, v.Text = module.Path, module.Recorded
		if kind == "submodule-head" {
			v.Text = module.LocalHead
		}
	default:
		if !MetadataKind(kind) {
			return Value{}, "", fmt.Errorf("复制内容类型无效")
		}
		v.Text, err = p.Metadata(kind, target)
		if err == nil {
			switch kind {
			case "hunk-header", "hunk-section":
				v.Path, v.Revision = p.File()
			case "file-name", "file-path", "file-absolute":
				v.Path = target
			case "file-old-path":
				v.Path = v.Text
			}
		}
	}
	return v, target, err
}
func block(source, target string, diagram bool) (string, error) {
	i, err := strconv.Atoi(target)
	if err != nil {
		return "", fmt.Errorf("请选择图表源码块")
	}
	doc := parser.New(parser.Default)
	doc.Set(source)
	if i < 1 || i >= doc.Len() || doc.Block(i).Kind != parser.CodeBlock || doc.Block(i).Open || diagram && doc.Block(i).Language() != "mermaid" {
		return "", fmt.Errorf("图表源码块已变化")
	}
	return doc.Lines(i), nil
}
func CommitText(co gitread.Commit, kind string, short func(string) string) string {
	switch kind {
	case "hash":
		return co.OID
	case "short-hash":
		return short(co.OID)
	case "message":
		return co.Message
	case "author-name":
		return co.Author
	case "author-email":
		return co.Identity().Email
	case "committer-name":
		return co.Identity().Committer
	case "committer-email":
		return co.Identity().CommitterEmail
	}
	return ""
}

// Commit chooses a commit already shown on the page. Only a full hash
// can refer to a parent for which the page has no materialized row.
func Commit(current gitread.Commit, all iter.Seq2[int, gitread.Commit], comparison func(string) gitread.Commit, target string, parent bool) gitread.Commit {
	if target == "" || current.OID == target {
		return current
	}
	for _, co := range all {
		if co.OID == target {
			return co
		}
	}
	if co := comparison(target); co.OID != "" {
		return co
	}
	if parent && slices.Contains(current.Parents, target) {
		return gitread.Commit{OID: target}
	}
	return gitread.Commit{}
}
func Blame(lines iter.Seq[gitread.BlameLine], target string) gitread.Commit {
	for line := range lines {
		if line.OID == target {
			return gitread.Commit{OID: line.OID, Author: line.Author}.WithIdentity(gitread.CommitIdentity{Email: line.Email, Committer: line.Committer, CommitterEmail: line.CommitterEmail})
		}
	}
	return gitread.Commit{}
}
