package versionfiles

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/repopath"
)

type State struct {
	Open                                                                     bool
	Common, Worktree, Source, RevisionDraft, Query, Kind, Selected, Revision string
	Loaded                                                                   bool
	Snapshot                                                                 string
	// candidates is installed once and is immutable across command plans.
	candidates                    []Candidate
	Matches                       []Match
	Total, Row                    int
	MatchedSnapshot, MatchedQuery string
}

type Environment struct {
	Current         Identity
	DefaultRevision string
	ContextMatches  bool
}
type Request struct {
	ID, Revision, Kind, Query, Path string
	HasRevision, HasKind, HasQuery  bool
}
type Plan struct {
	State                                          State
	NewSession, StopRead, ResetPosition, RevealRow bool
}

func (s State) CandidateCount() int { return len(s.candidates) }

func cloneReading(s State) State {
	s.Matches = CloneMatches(s.Matches)
	return s
}

func clearSnapshot(s State) State {
	s.Loaded = false
	s.Snapshot = ""
	s.Revision = ""
	s.candidates = nil
	s.Matches = nil
	s.Total = 0
	s.MatchedSnapshot = ""
	s.MatchedQuery = ""
	s.Selected = ""
	s.Row = -1
	return s
}

func refresh(s State) State {
	if s.Matches == nil || s.MatchedSnapshot != s.Snapshot || s.MatchedQuery != s.Query {
		s.Matches, s.Total = Rank(s.candidates, s.Query)
		s.MatchedSnapshot, s.MatchedQuery = s.Snapshot, s.Query
	}
	s.Row = -1
	for i, m := range s.Matches {
		if m.Item.Path == s.Selected {
			s.Row = i
			break
		}
	}
	if s.Row < 0 && len(s.Matches) > 0 {
		s.Row = 0
	}
	s.Selected = ""
	if s.Row >= 0 {
		s.Selected = s.Matches[s.Row].Item.Path
	}
	return s
}

func CandidateFor(s State, name string, visible bool) (Candidate, error) {
	if !s.Loaded {
		return Candidate{}, fmt.Errorf("请重新加载当前版本文件")
	}
	if err := repopath.Validate(name); err != nil {
		return Candidate{}, err
	}
	i, found := slices.BinarySearchFunc(s.candidates, name, func(c Candidate, p string) int { return strings.Compare(c.Path, p) })
	if !found {
		return Candidate{}, fmt.Errorf("此版本没有该文件路径")
	}
	if visible {
		if !slices.ContainsFunc(s.Matches, func(m Match) bool { return m.Item.Path == name }) {
			return Candidate{}, fmt.Errorf("当前候选中没有此路径，请先调整查询")
		}
	}
	return s.candidates[i], nil
}

func Prepare(original State, env Environment, req Request) (Plan, error) {
	s := cloneReading(original)
	p := Plan{}
	setRevision := req.HasRevision && (req.ID == "navigation.files.open" || req.ID == "navigation.files.configure")
	if setRevision && (strings.ContainsRune(req.Revision, 0) || len(req.Revision) > 4096) {
		return Plan{}, fmt.Errorf("版本草稿格式无效")
	}
	switch req.ID {
	case "navigation.files.open":
		if !env.ContextMatches {
			s = State{Common: env.Current.Common, Worktree: env.Current.Worktree, Source: env.Current.Source, RevisionDraft: env.DefaultRevision, Kind: "history", Row: -1}
			p.NewSession, p.StopRead = true, true
		}
		s.Open = true
		if s.Kind == "" {
			s.Kind = "history"
		}
	case "navigation.files.configure":
		if !req.HasRevision && !req.HasKind {
			return Plan{}, fmt.Errorf("请提供版本或文件跳转方式")
		}
		if req.HasKind && req.Kind != "history" && req.Kind != "blame" {
			return Plan{}, fmt.Errorf("文件跳转方式无效")
		}
		if req.HasKind {
			s.Kind = req.Kind
		}
	case "navigation.files.filter":
		if req.HasQuery {
			if s.Query != req.Query {
				p.ResetPosition = true
			}
			s.Query = req.Query
			s.Selected = ""
		}
		s = refresh(s)
		p.RevealRow = true
	case "navigation.files.select":
		if _, err := CandidateFor(s, req.Path, true); err != nil {
			return Plan{}, err
		}
		s.Selected = req.Path
		s = refresh(s)
		p.ResetPosition = true
	case "navigation.files.cancel":
		p.StopRead = true
	case "navigation.files.close":
		p.StopRead = true
		p.NewSession = s.Open
		s.Open = false
	default:
		return Plan{}, fmt.Errorf("未知版本文件面板操作")
	}
	if setRevision && req.Revision != s.RevisionDraft {
		s = clearSnapshot(s)
		s.RevisionDraft = req.Revision
		p.StopRead, p.ResetPosition = true, true
	}
	p.State = s
	return p, nil
}

func PrepareRead(s State) (State, error) {
	if strings.TrimSpace(s.RevisionDraft) == "" || strings.ContainsRune(s.RevisionDraft, 0) || len(s.RevisionDraft) > 4096 {
		return State{}, fmt.Errorf("请输入提交、分支或 tag")
	}
	selected := s.Selected
	s = clearSnapshot(s)
	s.Selected = selected
	return s, nil
}

func Install(s State, snapshot Snapshot) State {
	s.candidates = slices.Clone(snapshot.Candidates)
	s.Revision, s.Snapshot, s.Loaded = snapshot.Revision, snapshot.Key, true
	s.Matches = nil
	s.MatchedSnapshot = ""
	return refresh(s)
}

// Context invalidation retains the user's raw draft and fixed revision anchor.
// A removed repository releases its derived arrays; it never creates a read.
func Invalidate(s State, ownerRemoved bool) State {
	s = cloneReading(s)
	s.Open = false
	if ownerRemoved {
		s.Loaded = false
		s.Snapshot = ""
		s.candidates = nil
		s.Matches = nil
		s.Total = 0
		s.Row = -1
		s.MatchedSnapshot = ""
		s.MatchedQuery = ""
	}
	return s
}
