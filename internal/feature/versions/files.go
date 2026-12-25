package versions

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"xggit/internal/fuzzymatch"
	"xggit/internal/gitread"
	"xggit/internal/repopath"
)

// A version with more files than this is not shown at all.
const (
	pathLimit = 50000
	pathBytes = 8 << 20
)

// Source is a repository that files are read from, by one of its worktrees.
type Source struct{ Common, Worktree, Catalog string }

type candidate struct{ id, title, path, revision string }

type match struct {
	item      candidate
	score     int
	highlight []int // runes of the title
}

// listing is every file of one version.
type listing struct {
	revision, key string
	candidates    []candidate // by path; never changed
}

// list never gives a part of the files as if it were all of them.
func list(ctx context.Context, files []gitread.File, from Source, revision string) (listing, error) {
	candidates := make([]candidate, 0, min(len(files), pathLimit))
	bytes := 0
	hash := sha256.New()
	var data []byte
	// Keep the standard JSON encoding of the first five array elements.
	shared, _ := json.Marshal([]string{"version-file", from.Common, from.Catalog, from.Worktree, revision})
	prefix := string(shared[:len(shared)-1]) + ","
	for i, f := range files {
		if i%512 == 0 {
			if err := ctx.Err(); err != nil {
				return listing{}, err
			}
		}
		if f.Mode == "160000" || f.Mode == "040000" {
			continue
		}
		if err := repopath.Validate(f.Path); err != nil {
			return listing{}, err
		}
		bytes += len(f.Path)
		if len(candidates) >= pathLimit || bytes > pathBytes {
			return listing{}, fmt.Errorf("版本文件候选超过上限（%d 条 / %d MiB）", pathLimit, pathBytes>>20)
		}
		id := versionFileID(prefix, f.Path)
		// Borrow only the exact original bytes. Escaped or replaced bytes
		// must not change a Git path or retain the original input buffer.
		name := id[len(prefix)+1 : len(id)-2]
		if name != f.Path {
			name = strings.Clone(f.Path)
		}
		candidates = append(candidates, candidate{id, name, name, revision})
		data = slices.Grow(data[:0], len(name)+1)
		data = append(data, name...)
		data = append(data, 0)
		hash.Write(data)
	}
	slices.SortFunc(candidates, func(a, b candidate) int { return strings.Compare(a.path, b.path) })
	for i := 1; i < len(candidates); i++ {
		if candidates[i-1].path == candidates[i].path {
			return listing{}, fmt.Errorf("版本文件候选包含重复路径")
		}
	}
	if err := ctx.Err(); err != nil {
		return listing{}, err
	}
	return listing{revision, fmt.Sprintf("%x", hash.Sum(nil)), candidates}, nil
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

// rank gives the best matches of a query, and how many there are. A leading '>'
// is part of a path here; it does not ask for commands.
func rank(source []candidate, query string) ([]match, int) {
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
		return strings.Compare(source[a.index].id, source[b.index].id)
	}
	total := 0
candidates:
	for index := range source {
		c := &source[index]
		score := 0
		if len(terms) > 0 {
			// Reject sparse misses before converting long paths. Once the
			// window is full, score directly to avoid scanning dense hits twice.
			if len(best) < visibleLimit && len(longest.RemainingAfter(c.title)) != 0 {
				continue
			}
			title = title[:0].AppendLower(c.title)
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
	rows := make([]match, len(best))
	for i, win := range best {
		rows[i] = match{item: source[win.index], score: win.score}
		if len(terms) == 0 {
			continue
		}
		title = title[:0].AppendLower(rows[i].item.title)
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
		rows[i].highlight = slices.Compact(positions)
	}
	return rows, total
}
