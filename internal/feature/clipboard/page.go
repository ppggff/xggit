package clipboard

import (
	"fmt"
	"github.com/egoist/mygo/ui/markdown/parser"
	"iter"
	"slices"
	"strconv"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Fill the prepared value in place. A summary can require a later read
// even when its ID already identifies the precise requested commit.
func (v *Value) fromPage(r Request, p Page, d Definition) (string, error) {
	var err error
	kind, target := r.Kind, r.Target
	switch d.Source {
	case PublicNumber:
		number, ok := p.Number(d.NumberKind, target)
		if !ok {
			return "", fmt.Errorf("协作存储不可用")
		}
		if number == 0 {
			return "", fmt.Errorf("公开编号不可用")
		}
		v.Text = fmt.Sprintf("#%d", number)
	case commit:
		co, blame := p.Commit(target, d.format.input == parentID)
		if blame && target != "" && d.format.input == fullMessage {
			return "", fmt.Errorf("Blame 行尚未读取完整提交信息")
		}
		if co.OID == "" {
			return "", fmt.Errorf("提交尚未读取或已不在该页面")
		}
		target, v.Revision = co.OID, co.OID
		if co.SummaryOnly && d.format.needsRead() {
			v.Pending = co
			return target, nil
		}
		v.Text = d.format.text(commitValue{co, p})
	case diagram, codeBlock:
		raw, ok := p.Markdown()
		if !ok {
			return "", fmt.Errorf("Markdown 文件尚未读取")
		}
		v.Text, err = block(raw, target, kind == "diagram")
		if err == nil {
			v.Path, v.Revision = p.File()
		}
	case currentPath:
		path, _ := p.File()
		if path == "" || target != "" && target != path {
			return "", fmt.Errorf("文件路径已变化")
		}
		v.Text, target, v.Path = path, path, path
	case condition:
		v.Text, err = p.Condition(target)
	case artifact:
		var ready bool
		target, v.Text, ready = p.Artifact()
		if !ready {
			return "", fmt.Errorf("Diff/Patch 尚未读取")
		}
	case tag:
		target, v.Text, err = p.Tag(kind == "tag-object")
	case module:
		module := p.Module()
		if module == nil {
			return "", fmt.Errorf("子模块尚未读取")
		}
		target, v.Text = module.Path, module.Recorded
		if kind == "submodule-head" {
			v.Text = module.LocalHead
		}
	default:
		if !d.metadata() {
			return "", fmt.Errorf("复制内容类型无效")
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
	return target, err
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

// FinishCommit uses the same projection and content checks as a copy
// from an already materialized row. The caller still owns the read.
func FinishCommit(pending feature.ClipboardSummary, expected string, co gitread.Commit) (Value, error) {
	d := Describe(pending.Kind)
	if d.format == nil || !d.format.needsRead() || co.SummaryOnly || pending.Target == "" {
		return Value{}, fmt.Errorf("复制目标已变化，请重新选择")
	}
	v := Value{Text: d.format.text(commitValue{Commit: co}), Revision: co.OID}
	if err := v.finish(&d, co.OID, pending.Target, expected); err != nil {
		return Value{}, err
	}
	return v, nil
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
