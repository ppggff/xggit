package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// Public admission freezes the object independently of the foreground page.
func (a *App) resolveTagOpen(args cmdexec.Args) (*session, string, error) {
	if a.closing {
		return nil, "", fmt.Errorf("应用正在关闭")
	}
	s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, "", err
	}
	if s.unavailable != nil {
		return nil, "", fmt.Errorf("仓库暂不可用，请重试")
	}
	if args.Worktree != "" && args.Worktree != p.repo.Path {
		return nil, "", fmt.Errorf("工作区已变化，请重新选择")
	}
	object := ""
	for _, ref := range s.refs {
		if ref.Kind == "tag" && ref.Name == args.Target {
			object = ref.ObjectOID
			if object == "" {
				object = ref.OID
			}
			break
		}
	}
	if object == "" && fixedFileRevision(args.Target) {
		object = args.Target
	}
	if object == "" {
		return nil, "", fmt.Errorf("标签已不存在，请重新选择")
	}
	if args.Revision != "" && args.Revision != object {
		return nil, "", fmt.Errorf("引用目标已变化，请重新查询")
	}
	if a.win == nil && a.uiPost == nil {
		return nil, "", fmt.Errorf("此命令需要应用窗口")
	}
	return s, object, nil
}

func referenceHasHistory(s *session, name string) bool {
	for _, r := range s.refs {
		if r.Name == name {
			return r.IsCommit()
		}
	}
	return true
}

func (a *App) rememberTagPage(s *session, p *page) {
	a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: p, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: p.title})
}
func (a *App) openSubmodulePage(s *session, source *page, revision, path string) {
	r := source.repo
	a.taskRepo(&source.sourceJob, r, "inspect-submodule", func(ctx context.Context) (func(), error) {
		entry, err := r.FileEntry(ctx, revision, path)
		if err != nil {
			return nil, err
		}
		if entry.Mode != "160000" {
			return nil, fmt.Errorf("该路径不是子模块")
		}
		return func() {
			p := newReadingPage(r, "Submodule · "+path, readingLoad{ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{New: revision}}, mode: 1, files: []gitread.File{{Path: path, Mode: "160000", Status: "submodule"}}})
			if !a.addReadingPage(s, p) {
				return
			}
			a.loadFile(p, p.files[0])
		}, nil
	})
}

func taggerLabel(raw string) string {
	at := strings.LastIndex(raw, "> ")
	if at < 0 {
		return raw
	}
	fields := strings.Fields(raw[at+2:])
	if len(fields) != 2 {
		return raw
	}
	stamp, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return raw
	}
	return raw[:at+1] + " · " + time.Unix(stamp, 0).Format("2006-01-02 15:04 -07:00")
}

func tagPageIndex(s *session, name, object, location string) int {
	for i, p := range s.pages.All() {
		if p.repo.Location() == location && p.kind == pagekind.Tag && p.sourceRev == object && p.tagName == name {
			return i
		}
	}
	return -1
}

func tagPayloadReady(p *page) bool {
	return p != nil && p.kind == pagekind.Tag && p.tag != nil && strings.EqualFold(p.tag.OID, p.sourceRev) && p.tag.Name == p.tagName
}

// nameTag sets the tag a page shows. The search field starts with the same text.
func (p *page) nameTag(name string) {
	p.tagName, p.draft = name, p.draft.WithText(name)
}

// savedSearchText is the search text of a saved page. A tag page keeps its name
// there, whatever has been typed into its search field since.
func (p *page) savedSearchText() string {
	if p.kind == pagekind.Tag {
		return p.tagName
	}
	return p.draft.Text()
}

func (p *page) savedInputs() *pageInputs {
	v := captureInputs(p)
	v.Text = p.savedSearchText()
	return v
}
