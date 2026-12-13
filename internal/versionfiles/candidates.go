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
	var data []byte
	// Keep the standard JSON encoding of the first five array elements.
	shared, _ := json.Marshal([]string{"version-file", identity.Common, identity.Source, identity.Worktree, revision})
	prefix := string(shared[:len(shared)-1]) + ","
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
		id := versionFileID(prefix, f.Path)
		// Borrow only the exact original bytes. Escaped or replaced bytes
		// must not change a Git path or retain the original input buffer.
		name := id[len(prefix)+1 : len(id)-2]
		if name != f.Path {
			name = strings.Clone(f.Path)
		}
		candidates = append(candidates, Candidate{ID: id, Title: name, Path: name, Target: revision})
		data = slices.Grow(data[:0], len(name)+1)
		data = append(data, name...)
		data = append(data, 0)
		hash.Write(data)
	}
	slices.SortFunc(candidates, func(a, b Candidate) int { return strings.Compare(a.Path, b.Path) })
	for i := 1; i < len(candidates); i++ {
		if candidates[i-1].Path == candidates[i].Path {
			return Snapshot{}, fmt.Errorf("版本文件候选包含重复路径")
		}
	}
	return Snapshot{Revision: revision, Key: fmt.Sprintf("%x", hash.Sum(nil)), Candidates: candidates}, nil
}

// A plain ASCII path can be inserted verbatim between JSON quotes.
// Defer escaping, Unicode and invalid UTF-8 handling to encoding/json.
func versionFileID(prefix, path string) string {
	for i := range len(path) {
		c := path[i]
		if c < ' ' || c >= 0x7f || c == '"' || c == '\\' || c == '&' || c == '<' || c == '>' {
			quoted, _ := json.Marshal(path)
			return prefix + string(quoted) + "]"
		}
	}
	return prefix + "\"" + path + "\"]"
}

// Rank keeps the existing fuzzy ordering and rune highlights. A leading '>'
// is a literal path character, with no global command-palette grammar.
func Rank(source []Candidate, query string) ([]Match, int) {
	const visibleLimit = 50
	words := strings.Fields(query)
	terms := make([]fuzzymatch.Text, len(words))
	var longest, title fuzzymatch.Text
	for i, word := range words {
		terms[i] = fuzzymatch.Text(nil).AppendLower(word)
		if len(terms[i]) > len(longest) {
			longest = terms[i]
		}
	}
	// Borrow source indices during this call. Copy only the visible
	// candidates and their detached rune positions into the result.
	type ranked struct{ index, score int }
	var winners [visibleLimit]ranked
	best := winners[:0]
	compare := func(a, b ranked) int {
		if a.score > b.score {
			return -1
		}
		if a.score < b.score {
			return 1
		}
		return strings.Compare(source[a.index].ID, source[b.index].ID)
	}
	total := 0
candidates:
	for index := range source {
		c := &source[index]
		score := 0
		if len(terms) > 0 {
			// Reject sparse misses before converting long paths. Once the
			// window is full, score directly to avoid scanning dense hits twice.
			if len(best) < visibleLimit && len(longest.RemainingAfter(c.Title)) != 0 {
				continue
			}
			title = title[:0].AppendLower(c.Title)
			for _, term := range terms {
				value, ok := title.Score(term)
				if !ok {
					continue candidates
				}
				score += value + 10000
			}
			score *= 100
		}
		total++
		row := ranked{index, score}
		if len(best) == visibleLimit {
			if compare(row, best[visibleLimit-1]) >= 0 {
				continue
			}
			best = best[:visibleLimit-1]
		}
		i, _ := slices.BinarySearchFunc(best, row, compare)
		best = slices.Insert(best, i, row)
	}
	rows := make([]Match, len(best))
	for i, win := range best {
		rows[i] = Match{Item: source[win.index], Score: win.score}
		if len(terms) == 0 {
			continue
		}
		title = title[:0].AppendLower(rows[i].Item.Title)
		var positions []int
		for _, term := range terms {
			_, hits, _ := title.Field(term)
			if len(positions) == 0 {
				positions = hits
			} else {
				positions = append(positions, hits...)
			}
		}
		slices.Sort(positions)
		rows[i].Highlight = slices.Compact(positions)
	}
	return rows, total
}

func CloneSnapshot(s Snapshot) Snapshot { s.Candidates = slices.Clone(s.Candidates); return s }
func CloneMatches(rows []Match) []Match {
	rows = slices.Clone(rows)
	for i := range rows {
		rows[i].Highlight = slices.Clone(rows[i].Highlight)
	}
	return rows
}
