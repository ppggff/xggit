package history

import (
	"fmt"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

type IdentityTab struct {
	Scope             Range
	Tips              []string
	Title, Text, Path string
	File              bool
}

// An identity opened from code uses the displayed revision. A history page
// inherits only its applied range and a file page retains the original path.
func (s State) IdentityTab(c gitread.Commit, name string, kind pagekind.Kind, repo *gitread.Repo, refs []gitread.Ref, trees []gitread.Worktree, revision func() string) IdentityTab {
	person, text := Identity(c, name)
	file := kind == pagekind.File
	scope := s.AppliedRange(file)
	tips := scope.Query().Tips
	if kind.Traits().List != pagekind.Commits {
		tips = []string{revision()}
	} else if len(tips) == 0 {
		tips = scope.Resolve(repo, refs, trees).Tips
	}
	return IdentityTab{Scope: scope, Tips: tips, Title: name + " · " + person, Text: text, File: file, Path: s.Criteria().Path}
}

func (v Plan) IdentityRequest() (kind string, co gitread.Commit, newTab bool) {
	kind = "作者"
	if v.Kind == "committer" {
		kind = "提交者"
	}
	co = gitread.Commit{Author: v.Name}.WithIdentity(gitread.CommitIdentity{Committer: v.Name})
	return kind, co, v.Mode != "current"
}
func (v Plan) WithIdentityFrom(co gitread.Commit) (Plan, error) {
	id := co.Identity()
	name, email := co.Author, id.Email
	if v.Kind == "committer" {
		name, email = id.Committer, id.CommitterEmail
	}
	if strings.TrimSpace(name+email) == "" {
		return Plan{}, fmt.Errorf("请输入搜索内容")
	}
	q := searchterm.Identity(name, email)
	v.Name, v.Query = name, &q
	return v, nil
}
