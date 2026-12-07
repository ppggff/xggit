// Package versionfiles prepares detached, bounded repository path candidates.
// Git IO, task ownership, command publication and UI belong to its callers.
package versionfiles

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"xggit/internal/fuzzymatch"
	"xggit/internal/repopath"
)

const PathLimit = 50000
const PathBytes = 8 << 20

type Entry struct{ Path, Mode string }
type Identity struct{ Common, Worktree, Source string }
type Candidate struct{ ID, Title, Path, Target string }
type Match struct {
	Item      Candidate
	Score     int
	Highlight []int
}
type Snapshot struct {
	Revision, Key string
	Candidates    []Candidate
}

// Build never publishes a prefix as a complete snapshot. The caller checks its
// execution context before/after this bounded calculation and owns all IO.
func Build(files []Entry, identity Identity, revision string) (Snapshot, error) {
	candidates := make([]Candidate, 0, min(len(files), PathLimit))
	bytes := 0
	hash := sha256.New()
	for _, f := range files {
		if f.Mode == "160000" || f.Mode == "040000" {
			continue
		}
		if err := repopath.Validate(f.Path); err != nil {
			return Snapshot{}, err
		}
		bytes += len(f.Path)
		if len(candidates) >= PathLimit || bytes > PathBytes {
			return Snapshot{}, fmt.Errorf("版本文件候选超过上限（%d 条 / %d MiB）", PathLimit, PathBytes>>20)
		}
		name := strings.Clone(f.Path)
		id, _ := json.Marshal([]string{"version-file", identity.Common, identity.Source, identity.Worktree, revision, name})
		candidates = append(candidates, Candidate{ID: string(id), Title: name, Path: name, Target: revision})
		hash.Write([]byte(name))
		hash.Write([]byte{0})
	}
	slices.SortFunc(candidates, func(a, b Candidate) int { return strings.Compare(a.Path, b.Path) })
	for i := 1; i < len(candidates); i++ {
		if candidates[i-1].Path == candidates[i].Path {
			return Snapshot{}, fmt.Errorf("版本文件候选包含重复路径")
		}
	}
	return Snapshot{Revision: revision, Key: fmt.Sprintf("%x", hash.Sum(nil)), Candidates: candidates}, nil
}

// Rank keeps the existing fuzzy ordering and rune highlights. A leading '>'
// is a literal path character, with no global command-palette grammar.
func Rank(source []Candidate, query string) ([]Match, int) {
	const visibleLimit = 50
	terms := strings.Fields(query)
	rows := make([]Match, 0, min(len(source), visibleLimit))
	total := 0
	for _, c := range source {
		score, ok := pathScore(c.Title, terms)
		if !ok {
			continue
		}
		total++
		row := Match{Item: c, Score: score}
		if len(rows) == visibleLimit {
			if compareMatch(row, rows[visibleLimit-1]) >= 0 {
				continue
			}
			rows = rows[:visibleLimit-1]
		}
		i, _ := slices.BinarySearchFunc(rows, row, compareMatch)
		rows = slices.Insert(rows, i, row)
	}
	for i := range rows {
		var positions []int
		for _, term := range terms {
			_, hits, _ := fuzzymatch.Field(rows[i].Item.Title, term)
			positions = append(positions, hits...)
		}
		slices.Sort(positions)
		rows[i].Highlight = slices.Compact(positions)
	}
	return rows, total
}

func pathScore(title string, terms []string) (int, bool) {
	score := 0
	for _, term := range terms {
		value, ok := fuzzymatch.Score(title, term)
		if !ok {
			return 0, false
		}
		score += value + 10000
	}
	return score * 100, true
}

func compareMatch(a, b Match) int {
	if a.Score > b.Score {
		return -1
	}
	if a.Score < b.Score {
		return 1
	}
	return strings.Compare(a.Item.ID, b.Item.ID)
}

func CloneSnapshot(s Snapshot) Snapshot { s.Candidates = slices.Clone(s.Candidates); return s }
func CloneMatches(rows []Match) []Match {
	rows = slices.Clone(rows)
	for i := range rows {
		rows[i].Highlight = slices.Clone(rows[i].Highlight)
	}
	return rows
}
