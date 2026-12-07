package gitread

import (
	"context"
	"maps"
	"slices"
	"strings"
)

const (
	minStatShardFiles = 1024
	maxStatShardFiles = 16384
)

type statShard struct {
	paths   []string
	weight  int
	renames bool
}

// Rename detection must see the complete comparison. Once Git has supplied its
// pairs, ordinary files can be counted independently with rename detection off.
// All rename endpoints stay together, and every accepted pair must exactly
// match the full traversal. An ambiguous split falls back to a single Git diff.
func planStatShards(files []File, workers int, early string) ([]statShard, map[string]bool) {
	if len(files) < minStatShardFiles || len(files) > maxStatShardFiles {
		return nil, nil
	}
	prefixWeights := map[string]int{}
	renamePaths := map[string]bool{}
	parent := statPrefix(early, 3)
	for _, f := range files {
		if f.OldPath != f.Path {
			renamePaths[f.Path] = true
			renamePaths[f.OldPath] = true
		}
		prefix := statPrefix(f.Path, 3)
		if early != "" && early != parent && prefix == parent {
			prefix = statPrefix(f.Path, 4)
		}
		if prefix != early {
			prefixWeights[prefix]++
		}
	}
	if len(renamePaths) > 256 {
		return nil, nil
	}
	if len(renamePaths) > 0 {
		workers--
	}
	var shards []statShard
	// If one directory outweighs an entire worker's share, split oversized
	// prefixes a level deeper and let workers take another group when free.
	if early != "" {
		shards = groupStatPrefixes(prefixWeights, 2*workers)
	} else if refined := refineStatPrefixes(files, prefixWeights, workers); refined != nil {
		shards = groupStatPrefixes(refined, 2*workers)
	}
	if len(shards) == 0 {
		shards = groupStatPrefixes(prefixWeights, workers)
	}
	if len(shards) == 0 && (early == "" || len(prefixWeights) != 0) {
		return nil, nil
	}
	if len(renamePaths) > 0 {
		names := slices.Sorted(maps.Keys(renamePaths))
		if !statPathsFit(names) {
			return nil, nil
		}
		// A short rename check can release its worker for ordinary files.
		shards = append([]statShard{{paths: names, renames: true}}, shards...)
	}
	if early != "" {
		shards = append([]statShard{{paths: []string{early}}}, shards...)
	}
	return shards, renamePaths
}

func statPrefix(path string, depth int) string {
	for i := 0; i < len(path); i++ {
		if path[i] == '/' {
			depth--
			if depth == 0 {
				return path[:i]
			}
		}
	}
	return path
}

func refineStatPrefixes(files []File, weights map[string]int, workers int) map[string]int {
	limit := (len(files) + workers - 1) / workers
	refine := false
	for _, weight := range weights {
		if weight > limit {
			refine = true
			break
		}
	}
	if !refine {
		return nil
	}
	next := make(map[string]int, len(weights))
	for _, f := range files {
		p := statPrefix(f.Path, 3)
		if weights[p] > limit {
			p = statPrefix(f.Path, 4)
		}
		next[p]++
	}
	if len(next) == len(weights) {
		return nil
	}
	return next
}

// Prefetch one directory in the existing background slot. A directory up to
// half the comparison can be counted as a whole. For a larger one use a child.
func earlyStatPrefix(files []File) string {
	if len(files) < minStatShardFiles || len(files) > maxStatShardFiles {
		return ""
	}
	parentWeights := map[string]int{}
	for _, f := range files {
		parentWeights[statPrefix(f.Path, 3)]++
	}
	parent, n := largestStatPrefix(parentWeights)
	if n <= len(files)/4 {
		return ""
	}
	if n <= (len(files)+1)/2 && statPathsFit([]string{parent}) {
		return parent
	}
	children := map[string]int{}
	for _, f := range files {
		if statPrefix(f.Path, 3) == parent {
			children[statPrefix(f.Path, 4)]++
		}
	}
	p, weight := largestStatPrefix(children)
	if p == parent || weight < (len(files)+15)/16 || weight > (len(files)+3)/4 || !statPathsFit([]string{p}) {
		return ""
	}
	return p
}

func largestStatPrefix(weights map[string]int) (string, int) {
	var best string
	var maxWeight int
	for p, n := range weights {
		if n > maxWeight || n == maxWeight && p < best {
			best, maxWeight = p, n
		}
	}
	return best, maxWeight
}

func statPathsFit(paths []string) bool {
	size := 0
	for _, p := range paths {
		size += len(p) + 9
	}
	return size <= 64<<10
}

func groupStatPrefixes(prefixWeights map[string]int, groups int) []statShard {
	if len(prefixWeights) == 0 {
		return nil
	}
	prefixes := make([]string, 0, len(prefixWeights))
	for p := range prefixWeights {
		prefixes = append(prefixes, p)
	}
	slices.SortFunc(prefixes, func(a, b string) int {
		if diff := prefixWeights[b] - prefixWeights[a]; diff != 0 {
			return diff
		}
		return strings.Compare(a, b)
	})
	shards := make([]statShard, min(groups, len(prefixes)))
	for _, p := range prefixes {
		j := 0
		for i := range shards {
			if shards[i].weight < shards[j].weight {
				j = i
			}
		}
		shards[j].paths = append(shards[j].paths, p)
		shards[j].weight += prefixWeights[p]
	}
	for _, shard := range shards {
		if !statPathsFit(shard.paths) {
			return nil
		}
	}
	return shards
}

func (r *Repo) readStatShard(ctx context.Context, c Comparison, shard statShard) ([]File, error) {
	args, err := r.diffArgs(c)
	if err != nil {
		return nil, err
	}
	if !shard.renames {
		args = append(args, "--no-renames")
	}
	args = append(args, "--no-abbrev", "--raw", "--numstat", "-z", "--")
	data, err := run(ctx, r.Path, MaxOutput, append(args, shard.paths...)...)
	if err != nil {
		return nil, err
	}
	return parseRawChanges(data)
}

func (r *Repo) mergeStatistics(ctx context.Context, c Comparison, files []File) ([]File, bool) {
	return r.countMergePaths(ctx, c, files, "", nil, nil)
}
func (r *Repo) countMergePaths(ctx context.Context, c Comparison, files []File, early string, namesReady, release <-chan struct{}) ([]File, bool) {
	const workers = 4
	shards, renamePaths := planStatShards(files, workers, early)
	if len(shards) == 0 {
		return nil, false
	}
	paths := make(map[string]int, len(files))
	for i, f := range files {
		paths[f.Path] = i
	}
	type shardResult struct {
		files   []File
		renames bool
		err     error
	}
	results := make(chan shardResult, len(shards))
	child, cancel := context.WithCancel(r.Context(ctx))
	defer cancel()
	work := make(chan statShard, len(shards))
	for _, shard := range shards {
		work <- shard
	}
	close(work)
	for i := range min(workers, len(shards)) {
		go func() {
			// The first worker overlaps rename detection. The second overlaps
			// source validation. All four slots are available after the pairs.
			gate := release
			if i == 1 {
				gate = namesReady
			}
			if i > 0 && gate != nil {
				select {
				case <-gate:
				case <-child.Done():
				}
			}
			for shard := range work {
				var got []File
				err := child.Err()
				if err == nil {
					got, err = r.readStatShard(child, c, shard)
				}
				results <- shardResult{got, shard.renames, err}
			}
		}()
	}
	out := slices.Clone(files)
	seen := make([]bool, len(out))
	valid := true
	for range shards {
		res := <-results
		if res.err != nil {
			valid = false
			cancel()
			continue
		}
		for _, f := range res.files {
			i, ok := paths[f.Path]
			if !ok || f.OldPath != files[i].OldPath || f.Status != files[i].Status {
				if !res.renames && renamePaths[f.Path] {
					continue
				}
				valid = false
				continue
			}
			if res.renames != (f.Path != f.OldPath) {
				continue
			}
			if seen[i] {
				valid = false
			}
			seen[i] = true
			out[i].Stats = f.Stats
		}
	}
	if !valid || slices.Contains(seen, false) || ctx.Err() != nil {
		return nil, false
	}
	return out, true
}

// Check every pair and similarity score together against the canonical list.
func (r *Repo) mergeRenameCounts(ctx context.Context, c Comparison, files []File) ([]File, bool) {
	var pairs []string
	expected := make(map[string]File)
	for _, f := range files {
		if f.OldPath != f.Path {
			pairs = append(pairs, f.OldPath, f.Path)
			expected[f.Path] = f
		}
	}
	if len(pairs) == 0 {
		return nil, true
	}
	if len(pairs) > 256 || !statPathsFit(pairs) {
		return nil, false
	}
	rows, err := r.readStatShard(ctx, c, statShard{paths: pairs, renames: true})
	if err != nil {
		return nil, false
	}
	var matches []File
	for _, f := range rows {
		if f.OldPath == f.Path {
			continue
		}
		want, ok := expected[f.Path]
		if !ok || !sameChange(want, f) {
			return nil, false
		}
		matches = append(matches, f)
		delete(expected, f.Path)
	}
	return matches, len(expected) == 0
}

// Use provisional counts only for identities confirmed by the full Git walk.
func confirmMergeCounts(files, plain, renames []File) ([]File, bool) {
	if plain == nil {
		return nil, false
	}
	counted := make(map[string]File, len(plain))
	for _, f := range plain {
		counted[f.Path] = f
	}
	for _, f := range renames {
		counted[f.Path] = f
	}
	out := slices.Clone(files)
	for i, f := range out {
		found, ok := counted[f.Path]
		if !ok || !sameChange(f, found) {
			return nil, false
		}
		out[i].Stats = found.Stats
	}
	return out, true
}
