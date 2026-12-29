package pages

import (
	"context"
	"fmt"
	"iter"
	"path/filepath"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// SidebarRequest translates facts from an activated leaf. Other kinds of
// rows keep their original navigation behavior.
func SidebarRequest(owner cmdexec.Address, kind, target, path string, head func() string) (Request, bool) {
	switch kind {
	case "working":
		return Working(owner), true
	case "stash":
		return Stash(owner, target), true
	case "submodule":
		return Submodule(owner, head(), path), true
	case "file", "blame":
		return File(owner, target, path, kind == "blame"), true
	case "worktree":
		return Worktree(owner, path), true
	}
	return Request{}, false
}

type ModuleFile struct {
	Title string
	Load
}

func ReadModule(ctx context.Context, revision, path string, entry func(context.Context, string, string) (gitread.File, error)) (ModuleFile, error) {
	f, err := entry(ctx, revision, path)
	if err != nil {
		return ModuleFile{}, err
	}
	if f.Mode != "160000" {
		return ModuleFile{}, fmt.Errorf("该路径不是子模块")
	}
	return ModuleFile{Title: "Submodule · " + path, Load: Load{ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{New: revision}}, Mode: 1, Files: []gitread.File{{Path: path, Mode: "160000", Status: "submodule"}}}}, nil
}

// FileOpening keeps the bookmark for the explicit revision even when
// history later follows a rename.
type FileOpening struct {
	Title   string
	History bool
	Recent  bookmark.Bookmark
}

func OpenFile(revision, path string, kind pagekind.Kind) (FileOpening, bool) {
	if len(revision) < 40 {
		return FileOpening{}, false
	}
	prefix := string(kind) + " · "
	return FileOpening{Title: prefix + filepath.Base(path), History: kind == pagekind.File, Recent: bookmark.Bookmark{Kind: string(kind), Target: revision, Path: path, Label: prefix + path}}, true
}
func (v FileOpening) Query(base gitread.Query) gitread.Query {
	base.Tips = []string{v.Recent.Target}
	if v.History {
		base.Path = v.Recent.Path
	}
	return base
}

type SearchOpening struct {
	Title, Revision string
	Draft           historyread.Draft
}

func OpenSearch(revision, query string, regexp bool) SearchOpening {
	return SearchOpening{Title: "搜索 · " + query, Revision: revision, Draft: historyread.NewDraft().WithText(query).WithRegexp(regexp)}
}

type StashOpening struct {
	Title   string
	Initial gitread.Comparison
}

// A successful stash lookup supplies its ordered parts. Show the
// first comparison and keep all parts available for navigation.
func OpenStash(id string, parts []gitread.Comparison, short func(string) string) StashOpening {
	return StashOpening{Title: "Stash · " + short(id), Initial: parts[0]}
}

type WorkingPage[P any] struct {
	Existing     *P
	Title, Scope string
}

// OpenWorking reuses a working tab of this exact checkout only when
// activation is still allowed. A background request needs its own page.
func OpenWorking[P any](repo *gitread.Repo, source *P, active func() bool, tabs iter.Seq2[int, *P], describe func(*P) (pagekind.Kind, *gitread.Repo)) (WorkingPage[P], error) {
	if err := repo.Require(gitread.CapWorkingTree); err != nil {
		return WorkingPage[P]{}, err
	}
	if active() {
		if kind, _ := describe(source); kind == pagekind.Working {
			return WorkingPage[P]{Existing: source}, nil
		}
		for _, p := range tabs {
			if kind, other := describe(p); kind == pagekind.Working && other.Location() == repo.Location() {
				return WorkingPage[P]{Existing: p}, nil
			}
		}
	}
	return WorkingPage[P]{Title: "未提交 · " + filepath.Base(repo.Path), Scope: "unstaged"}, nil
}
