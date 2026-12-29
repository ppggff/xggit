package history

import (
	"fmt"
	"strings"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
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

// IdentityInputs applies the submitted spelling exactly once. A command
// can carry a literal email even when the title contains only a name.
// The applied or running range and unrelated draft filters must survive.
func IdentityInputs(draft historyread.Draft, base gitread.Query, kind, fallback string, submitted *string) (historyread.Draft, gitread.Query) {
	text := fallback
	if submitted != nil {
		text = *submitted
	}
	query := IdentityQuery(base, kind, text)
	return draft.Show(query), query
}
