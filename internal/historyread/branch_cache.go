package historyread

import (
	"context"
	"slices"
	"sync"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// BranchWindows retains the last two immutable layouts of a repository session.
// Mutable slices and fold maps are detached on entry and on return.
// No execution, cursor or undo data is cached.
type BranchWindows struct {
	mu      sync.Mutex
	entries []branchWindow
}
type branchWindow struct {
	repo   *gitread.Repo
	stamp  string
	result WindowResult
	bytes  int
}

const branchWindowBytes = 128 << 20
const cachedLayoutBytes = 24 << 20

func windowSize(w WindowResult) int {
	// Charge backing-array capacities and string payloads conservatively.
	n := cap(w.Commits)*160 + cap(w.Graph.Rows)*256 + w.Index.Len()*80 + len(w.Foldable)*80
	for i := range w.Commits {
		c := &w.Commits[i]
		n += len(c.Message) + len(c.Author) + len(c.Committer) + len(c.Email) + len(c.CommitterEmail) + len(c.OID) + cap(c.Parents)*80
	}
	for i := range w.Graph.Rows {
		n += w.Graph.Rows[i].EdgeCapacity() * 80
	}
	return n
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
	w.Graph.Rows = slices.Clone(w.Graph.Rows)
	for i := range w.Graph.Rows {
		row := &w.Graph.Rows[i]
		row.Commit.Parents = slices.Clone(row.Commit.Parents)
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

func (b *BranchWindows) lookup(ctx context.Context, repo *gitread.Repo, stamp string, req WindowRequest) (WindowResult, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for i, e := range b.entries {
		idx := e.result.Index.WithLocalBinding(ctx, repo)
		if e.repo != repo || e.stamp != stamp || !idx.Matches(repo, req.Query) {
			continue
		}
		count := req.Query.Limit
		if count <= 0 || count > 1000 {
			count = 200
		}
		if req.All || req.AutoLimit == -1 || idx.Len() <= req.AutoLimit {
			count = idx.Len()
		}
		if len(e.result.Commits) != min(count, idx.Len()) {
			continue
		}
		copy(b.entries[i:], b.entries[i+1:])
		b.entries[len(b.entries)-1] = e
		w := e.result
		w.Index = idx
		return w, true
	}
	return WindowResult{}, false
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
			w = cloneBranchWindow(w)
			if w.Graph.Lanes == 0 {
				w.Graph = graph.Build(w.Commits, nil)
			}
			return w, ctx.Err()
		}
	}
	w, err := ReadWindow(ctx, repo, req)
	if err != nil || stamp == "" {
		return w, err
	}
	b.remember(ctx, repo, stamp, w)
	return w, ctx.Err()
}
func (b *BranchWindows) remember(ctx context.Context, repo *gitread.Repo, stamp string, w WindowResult) {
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
	saved = cloneBranchWindow(saved)
	b.mu.Lock()
	defer b.mu.Unlock()
	for len(b.entries) > 0 && (len(b.entries) >= 2 || b.entries[0].bytes+size > branchWindowBytes) {
		b.entries = slices.Delete(b.entries, 0, 1)
	}
	b.entries = append(b.entries, branchWindow{repo, stamp, saved, size})
}
