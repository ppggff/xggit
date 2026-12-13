package app

import "xggit/internal/stdwidgets"

import (
	"encoding/json"
	"path/filepath"
	"slices"
)

type navCandidate struct {
	ID, Kind, Title, Detail, Target, Path, Command string
	Common, Worktree, SourceID                     string
	Owner                                          *session
	Page                                           *page
	Star, Recent, Current, Default                 bool
	Rank                                           int
	Disabled                                       string
	Keywords                                       string
	RecentID                                       string
}
type navMatch struct {
	Item      navCandidate
	Score     int
	Highlight []int
}
type navigatorState struct {
	commits                                   *navigatorCommitSource
	context                                   *session
	source                                    []navCandidate
	sourceHead                                *navCandidate
	results                                   []navMatch
	query, category, lastQuery, lastCategory  string
	selectedID                                string
	row, total                                int
	position                                  stdwidgets.ListPosition
	readingVersion, revealSerial, focusSerial uint64
	revealIndex                               int
	focus                                     bool
	dirty                                     bool
	sourceIncludesCommits                     bool
	err                                       string
	revision                                  uint64
	inputSession                              uint64
}

var navCategories = []string{"全部", "仓库", "工作区", "本地分支", "远程分支", "标签", "提交", "页面", "收藏", "最近", "命令"}
var navKinds = map[string]string{"repo": "仓库", "worktree": "工作区", "branch": "本地分支", "remote": "远程分支", "tag": "标签", "commit": "提交", "page": "页面", "command": "命令", "file": "文件历史", "blame": "Blame", "version-files": "版本文件"}

func navID(parts ...string) string { b, _ := json.Marshal(parts); return string(b) }
func repoName(s *session) string {
	if s.displayName != "" {
		return s.displayName
	}
	if s.unavailable != nil {
		name := filepath.Base(s.repo.Path)
		if s.repo.Endpoint.Host != "" {
			name += " · " + s.repo.Endpoint.Host
		}
		return name
	}
	name := filepath.Base(s.repo.Common)
	if name == ".git" {
		name = filepath.Base(filepath.Dir(s.repo.Common))
	}
	if s.repo.Endpoint.Host != "" {
		name += " · " + s.repo.Endpoint.Host
	}
	return name
}
func candidateID(v navCandidate) string {
	if v.RecentID != "" {
		return navID("recent-page", v.RecentID)
	}
	common, work := "", ""
	if v.Owner != nil {
		common = v.Owner.repo.Identity()
		work = v.Owner.repo.Path
	}
	if v.Page != nil {
		return navID("page", common, v.Page.repo.Path, v.Page.id)
	}
	if v.Kind == "repo" {
		if v.Owner != nil {
			return navID("repo", v.Owner.repo.Identity())
		}
		return navID("repo", v.Target)
	}
	return navID(common, work, v.Kind, v.Target, v.Path, v.Command)
}
func (n *navigatorState) refresh(locale ...string) {
	reset := n.query != n.lastQuery || n.category != n.lastCategory
	var head *navCandidate
	if len(n.source) > 0 {
		head = &n.source[0]
	}
	sourceChanged := head != n.sourceHead
	if !reset && !sourceChanged && n.results != nil {
		return
	}
	n.sourceHead = head
	n.results, n.total = rankCandidates(n.source, n.commits, n.query, n.category, n.context, locale...)
	n.addVersionFilesCandidate(locale...)
	// The previous List's selected key may be absent after filtering. Start
	// fresh so its key restoration cannot override our new best candidate.
	n.position = stdwidgets.ListPosition{}
	n.readingVersion++
	n.lastQuery, n.lastCategory = n.query, n.category
	n.row = -1
	if !reset {
		for i, v := range n.results {
			if v.Item.ID == n.selectedID {
				n.row = i
				break
			}
		}
	}
	if n.row < 0 {
		for i, v := range n.results {
			if v.Item.Disabled == "" && !v.Item.Current {
				n.row = i
				break
			}
		}
		if n.row < 0 && len(n.results) > 0 {
			n.row = 0
		}
		if n.row >= 0 {
			n.revealSerial++
			n.revealIndex = n.row
		}
	}
	if n.row >= 0 {
		n.selectedID = n.results[n.row].Item.ID
	} else {
		n.selectedID = ""
	}
}

func (n *navigatorState) addVersionFilesCandidate(locale ...string) {
	s, hash := n.context, navigatorHash(n.query)
	if s == nil || s.unavailable != nil || hash == "" || n.category != "全部" && n.category != "提交" {
		return
	}
	v := navCandidate{Kind: "version-files", Title: localeText(locale)("查看此版本的文件…"), Detail: hash, Target: hash, Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path}
	v.ID = candidateID(v)
	// Keep the existing default Enter target and make the alternate action
	// reachable even when the hash matches more than the visible row limit.
	if len(n.results) == navigatorVisibleLimit {
		n.results = n.results[:navigatorVisibleLimit-1]
	}
	n.results = slices.Insert(n.results, min(1, len(n.results)), navMatch{Item: v})
	n.total++
}
