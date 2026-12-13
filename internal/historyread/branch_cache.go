package historyread

import (
	"context"
	"slices"
	"sync"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// BranchBudget bounds cached branch traversals across the application. The
// oldest entry comes first. A hit changes recency only after validation.
type BranchBudget struct {
	mu      sync.Mutex
	entries []branchWindow
}

// BranchWindows is a repository session's handle. A zero value uses a private
// budget. Sharing commit storage requires an explicit read-only request.
type BranchWindows struct {
	shared *BranchBudget
	local  BranchBudget
	closed bool // guarded by the chosen budget's mutex
}

func (pool *BranchBudget) NewSession() *BranchWindows {
	return &BranchWindows{shared: pool}
}

func (b *BranchWindows) budget() *BranchBudget {
	if b.shared != nil {
		return b.shared
	}
	return &b.local
}

// Close removes just this session. A worker may still finish its private
// copy, but it cannot repopulate the budget once the session has retired.
func (b *BranchWindows) Close() {
	pool := b.budget()
	pool.mu.Lock()
	defer pool.mu.Unlock()
	b.closed = true
	pool.entries = slices.DeleteFunc(pool.entries, func(e branchWindow) bool { return e.owner == b })
}

type branchWindow struct {
	owner  *BranchWindows
	repo   *gitread.Repo
	stamp  string
	result WindowResult
	packed *gitread.PackedSummaries // only a whole, graph-free local window
	bytes  int
}

const branchWindowBytes = 128 << 20
const cachedLayoutBytes = 24 << 20

func windowSize(w WindowResult) int {
	// Charge backing-array capacities and string payloads conservatively.
	n := cap(w.Commits)*160 + cap(w.Graph.Rows)*256 + w.Index.Len()*80 + len(w.Foldable)*80
	for i := range w.Commits {
		c := &w.Commits[i]
		id := c.Identity()
		n += len(c.Message) + len(c.Author) + len(id.Committer) + len(id.Email) + len(id.CommitterEmail) + len(c.OID) + cap(c.Parents)*80
	}
	n += w.Graph.EdgeCapacity() * 80
	return n
}

// When returning from a large complete branch to a paged range, keep
// fast return by storing an exact, compact copy of the displaced summaries.
// A graph already points at its rows, so only graph-free entries benefit.
func (b *BranchWindows) compactPrevious(ctx context.Context, repo *gitread.Repo, stamp string, previous []gitread.Commit) {
	if b == nil || stamp == "" || len(previous) < LargeBranchCommits || ctx.Err() != nil {
		return
	}
	pool := b.budget()
	matches := func(e *branchWindow) bool {
		w := &e.result
		return e.owner == b && e.repo == repo && e.stamp == stamp &&
			!w.More && w.Start == 0 && w.Graph.Lanes == 0 &&
			len(w.Commits) == len(previous) && &w.Commits[0] == &previous[0]
	}
	var index *gitread.HistoryIndex
	pool.mu.Lock()
	for i := range pool.entries {
		if matches(&pool.entries[i]) {
			index = pool.entries[i].result.Index
			break
		}
	}
	pool.mu.Unlock()
	if index == nil {
		return
	}
	packed := index.PackSummaries(ctx, previous)
	if packed == nil || ctx.Err() != nil {
		return
	}
	// Compare the existing entry again. Never insert after eviction or close,
	// change recency, or grow the budget based on compression.
	pool.mu.Lock()
	defer pool.mu.Unlock()
	for i := range pool.entries {
		e := &pool.entries[i]
		if e.result.Index == index && matches(e) {
			e.packed = packed
			e.result.Commits = nil
			return
		}
	}
}

// Read-only pages and the cache can hold the same immutable commit window.
// A writable caller always gets detached records. Fold choices stay private.
func copyBranchWindow(w WindowResult, shareCommits bool) WindowResult {
	if !shareCommits {
		w = cloneBranchWindow(w)
	}
	if w.Foldable != nil {
		m := make(map[string]bool, len(w.Foldable))
		for k, v := range w.Foldable {
			m[k] = v
		}
		w.Foldable = m
	}
	return w
}

func cloneBranchWindow(w WindowResult) WindowResult {
	w.Commits = slices.Clone(w.Commits)
	parents := 0
	for i := range w.Commits {
		parents += len(w.Commits[i].Parents)
	}
	// A single allocation covers all parent lists. Each returned slice ends
	// at its own capacity so appending cannot overwrite another commit.
	arena := make([]string, parents)
	for i := range w.Commits {
		co := &w.Commits[i]
		if co.Parents != nil {
			n := copy(arena, co.Parents)
			co.Parents = arena[:n:n]
			arena = arena[n:]
		}
	}
	w.Graph = w.Graph.CloneRows()
	// Only unfolded branch traversals enter this cache. Rebind every
	// row to the detached copy rather than retaining the original window.
	for i := range w.Graph.Rows {
		w.Graph.Rows[i].Commit = &w.Commits[i]
	}
	return w
}

func (b *BranchWindows) lookup(ctx context.Context, repo *gitread.Repo, stamp string, req WindowRequest) (WindowResult, bool) {
	hit, ok := b.match(ctx, repo, stamp, req)
	if !ok || hit.packed == nil {
		return hit.result, ok
	}
	// The ordinary lookup already checked repository, source, query, binding
	// and limit. Restore outside the application-wide budget lock.
	rows := hit.packed.Expand(ctx)
	if ctx.Err() != nil || len(rows) != hit.result.Index.Len() {
		return WindowResult{}, false
	}
	hit.result.Commits = rows
	if req.ShareCommits {
		pool := b.budget()
		pool.mu.Lock()
		for i := range pool.entries {
			e := &pool.entries[i]
			if e.owner == b && e.packed == hit.packed {
				e.packed = nil
				e.result.Commits = rows
				break
			}
		}
		pool.mu.Unlock()
	}
	return hit.result, true
}

func (b *BranchWindows) match(ctx context.Context, repo *gitread.Repo, stamp string, req WindowRequest) (branchWindow, bool) {
	if ctx.Err() != nil {
		return branchWindow{}, false
	}
	pool := b.budget()
	pool.mu.Lock()
	defer pool.mu.Unlock()
	for i, e := range pool.entries {
		if e.owner != b || e.repo != repo || e.stamp != stamp {
			continue
		}
		idx := e.result.Index.WithLocalBinding(ctx, repo)
		if !idx.Matches(repo, req.Query) {
			continue
		}
		// A summary hit cannot satisfy a caller requesting full messages.
		if !req.Compact && !(idx.Len() >= LargeBranchCommits && req.compactBySize(repo)) &&
			(e.packed != nil || len(e.result.Commits) > 0 && e.result.Commits[0].SummaryOnly) {
			continue
		}
		count := req.Query.Limit
		if count <= 0 || count > 1000 {
			count = 200
		}
		if req.All || req.AutoLimit == -1 || idx.Len() <= req.AutoLimit {
			count = idx.Len()
		}
		available := len(e.result.Commits)
		if e.packed != nil {
			available = idx.Len()
		}
		if available != min(count, idx.Len()) {
			continue
		}
		copy(pool.entries[i:], pool.entries[i+1:])
		pool.entries[len(pool.entries)-1] = e
		e.result.Index = idx
		return e, true
	}
	return branchWindow{}, false
}

func (b *BranchWindows) Read(ctx context.Context, repo *gitread.Repo, req WindowRequest) (WindowResult, error) {
	q := req.Query
	if repo == nil || ctx.Err() != nil || repo.Endpoint.Host != "" || !q.BranchTraversal() || len(req.Folds)+len(req.Anchors)+len(req.Prefix) != 0 || q.Skip != 0 || req.RestoreCount != 0 {
		return ReadWindow(ctx, repo, req)
	}
	// Even an unfiltered traversal contains Git-formatted subjects.
	stamp := repo.MessageHistoryStamp(ctx)
	if stamp != "" {
		if w, ok := b.lookup(ctx, repo, stamp, req); ok {
			w = copyBranchWindow(w, req.ShareCommits)
			if w.Graph.Lanes == 0 {
				w.Graph = req.buildGraph(w.Commits, nil)
			}
			return w, ctx.Err()
		}
	}
	w, err := ReadWindow(ctx, repo, req)
	if err != nil || stamp == "" {
		return w, err
	}
	b.remember(ctx, repo, stamp, w, req.ShareCommits)
	return w, ctx.Err()
}
func (b *BranchWindows) remember(ctx context.Context, repo *gitread.Repo, stamp string, w WindowResult, shareCommits bool) {
	saved := w
	size := windowSize(saved)
	if size > cachedLayoutBytes {
		// A wide graph has many transient lane edges. Keep the immutable Git
		// payload and fold decisions, then rebuild only the layout on a hit.
		saved.Graph = graph.Layout{}
		size = windowSize(saved)
	}
	if size > branchWindowBytes || repo.MessageHistoryStamp(ctx) != stamp {
		return
	}
	// Clone outside the shared lock. Readers never wait for Git or copying.
	b.store(branchWindow{repo: repo, stamp: stamp, result: copyBranchWindow(saved, shareCommits), bytes: size})
}

func (b *BranchWindows) store(next branchWindow) {
	pool := b.budget()
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if b.closed || next.bytes > branchWindowBytes {
		return
	}

	// Enforce the session limit first. Replacing its own oldest entry
	// may be sufficient without evicting another session's cache.
	total, count, oldest := next.bytes, 0, -1
	for i, e := range pool.entries {
		total += e.bytes
		if e.owner == b {
			if count == 0 {
				oldest = i
			}
			count++
		}
	}
	if count >= 2 {
		total -= pool.entries[oldest].bytes
		pool.entries = slices.Delete(pool.entries, oldest, oldest+1)
	}
	drop := 0
	for total > branchWindowBytes {
		total -= pool.entries[drop].bytes
		drop++
	}
	next.owner = b
	pool.entries = append(slices.Delete(pool.entries, 0, drop), next)
}
