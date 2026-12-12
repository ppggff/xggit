package gitread

import (
	"bufio"
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The list needs Git's subject and graph edges, not a copy of every message.
const summaryFormat = "%H%x00%P%x00%an%x00%at%x00%s"

func scanSummaries(r io.Reader) ([]Commit, error) {
	scanner := bufio.NewScanner(r)
	scanner.Split(splitHistoryField)
	scanner.Buffer(make([]byte, 64<<10), MaxOutput+1)
	var fields [5]string
	var commits []Commit
	n, size := 0, 0
	for scanner.Scan() {
		size += len(scanner.Bytes()) + 1
		if size > MaxOutput {
			return nil, ErrLimit
		}
		fields[n] = scanner.Text()
		n++
		if n != len(fields) {
			continue
		}
		stamp, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil || !validOID(fields[0]) {
			return nil, errors.New("提交数据不完整")
		}
		parents := strings.Fields(fields[1])
		for _, id := range parents {
			if !validOID(id) {
				return nil, errors.New("提交 ID 格式错误")
			}
		}
		commits = append(commits, Commit{OID: fields[0], Parents: parents, Author: fields[2], Time: stamp, Message: fields[4], SummaryOnly: true})
		n, size = 0, 0
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if n != 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return commits, nil
}

// FirstSummaries uses the same pinned tips and order as HistoryIndex. One
// lookahead record distinguishes an exact page from a still unknown total.
func (r *Repo) FirstSummaries(ctx context.Context, q Query) ([]Commit, *HistoryIndex, error) {
	ctx = r.Context(ctx)
	h := r.newHistoryIndex(ctx, q)
	if !q.BranchTraversal() || q.Skip != 0 || q.Limit < 1 || q.Limit > 1000 {
		return nil, nil, errors.New("需要无过滤的分支历史")
	}
	if len(q.Tips) == 0 {
		return nil, h, ctx.Err()
	}
	q.Limit++
	args, err := historyArgs(q, summaryFormat, true)
	if err != nil {
		return nil, nil, err
	}
	commits, err := streamSummaries(ctx, r.Path, args, nil)
	if err != nil {
		return nil, nil, err
	}
	if len(commits) > q.Limit {
		return nil, nil, errors.New("提交数据不完整")
	}
	if len(commits) == q.Limit {
		h.prefixOnly = true
		commits = commits[:len(commits)-1]
	}
	original := originalHistoryObjects(ctx, r.Path)
	for i := range commits {
		commits[i].originalSummary = original
		commits[i].Shallow = h.shallow[commits[i].OID]
		h.ids = append(h.ids, commits[i].OID)
	}
	return commits, h, ctx.Err()
}

func streamSummaries(ctx context.Context, path string, args []string, input io.Reader) ([]Commit, error) {
	var rows []Commit
	err := streamHistoryCommand(ctx, path, args, input, func(out io.Reader) error {
		var err error
		rows, err = scanSummaries(out)
		return err
	})
	return rows, err
}

// Slow links can hit the process deadline on the ID walk alone. Retry it
// in pages against the fixed tips, without accepting a truncated traversal.
func (r *Repo) pagedHistoryIDs(ctx context.Context, q Query) ([]string, error) {
	q.Limit = 10000
	var ids []string
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		q.Skip = len(ids)
		args, err := historyArgs(q, "%H", true)
		if err != nil {
			return nil, err
		}
		var page []string
		err = streamHistoryCommand(ctx, r.Path, args, nil, func(out io.Reader) error {
			var parseErr error
			page, parseErr = parseHistoryIDs(out)
			return parseErr
		})
		if err != nil {
			if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) && q.Limit > 500 {
				q.Limit = max(500, q.Limit/2)
				continue
			}
			return nil, err
		}
		if len(page) > q.Limit {
			return nil, errors.New("历史索引超出请求范围")
		}
		ids = append(ids, page...)
		if len(page) < q.Limit {
			return ids, nil
		}
	}
}

// ReadSummaries reuses records only by exact object ID. Ordering, membership
// and shallow boundaries always come from the newly resolved traversal.
func (h *HistoryIndex) ReadSummaries(ctx context.Context, start, count int, previous []Commit) ([]Commit, error) {
	return h.readSummaries(ctx, start, count, previous, nil)
}

// NextSummaries carries the learned SSH batch size across successive windows
// of this traversal. Refreshes and independent reads start with a fresh budget.
// Copy the descriptor, sharing only immutable IDs, query and binding.
func (h *HistoryIndex) NextSummaries(ctx context.Context, start, count int) ([]Commit, *HistoryIndex, error) {
	if !h.TotalKnown() {
		return nil, nil, errors.New("历史结果与原请求不匹配")
	}
	next := *h
	rows, err := h.readSummaries(ctx, start, count, nil, &next.summaryBatch)
	if err != nil {
		return nil, nil, err
	}
	return rows, &next, nil
}

// Check both when collecting and when reusing a summary. A temporary graft
// can change parents without changing an OID, even after the graft is gone.
func (h *HistoryIndex) reusableSummaries(ctx context.Context) bool {
	if h.endpoint.Host == "" {
		if h.shallow != nil || !plainLocalHistory(h.common) {
			return false
		}
		// Git can recode subjects and author names using repository settings.
		// Only an explicit "no matches" authorizes reuse.
		if _, err := run(ctx, h.path, 4096, "config", "--includes", "--get-regexp", "^i18n\\."); !isExitStatus(err, 1) {
			return false
		}
	}
	return originalHistoryObjects(ctx, h.path)
}

func (h *HistoryIndex) readSummaries(ctx context.Context, start, count int, previous []Commit, hint *int) ([]Commit, error) {
	if !h.TotalKnown() || start < 0 || start > h.Len() || count < 0 || count > h.Len()-start {
		return nil, errors.New("历史结果与原请求不匹配")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx = withEndpointBinding(ctx, h.endpoint, h.binding)
	original := count > 0 && h.reusableSummaries(ctx)
	var known map[string]int
	if original && len(previous) > 0 {
		known = make(map[string]int, len(previous))
		for i, commit := range previous {
			if commit.SummaryOnly && commit.originalSummary {
				known[commit.OID] = i
			}
		}
	}
	rows := make([]Commit, count)
	var missing []int
	for i, id := range h.ids[start : start+count] {
		if j, ok := known[id]; ok {
			rows[i] = previous[j]
		} else {
			missing = append(missing, i)
		}
	}
	batch := 1000
	if h.endpoint.Host == "" {
		batch = len(missing)
	} else if hint != nil && *hint > 0 {
		batch = *hint
	}
	args := []string{"log", "--no-walk=unsorted", "--no-show-signature", "-z", "--format=" + summaryFormat, "--stdin", "--"}
	for len(missing) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		positions := missing[:min(batch, len(missing))]
		var input strings.Builder
		for _, i := range positions {
			input.WriteString(h.ids[start+i])
			input.WriteByte('\n')
		}
		began := time.Now()
		part, err := streamSummaries(ctx, h.path, args, strings.NewReader(input.String()))
		if err != nil {
			if ctx.Err() == nil && h.endpoint.Host != "" && len(positions) > 50 && errors.Is(err, context.DeadlineExceeded) {
				batch = max(50, len(positions)/2)
				continue
			}
			return nil, err
		}
		if len(part) != len(positions) {
			return nil, errors.New("提交数据不完整")
		}
		for j, i := range positions {
			if part[j].OID != h.ids[start+i] {
				return nil, errors.New("提交顺序与历史索引不一致")
			}
			rows[i] = part[j]
		}
		missing = missing[len(positions):]
		if elapsed := time.Since(began); elapsed < 2*time.Second && len(positions) == batch {
			batch = min(5000, batch*2)
		} else if elapsed > 5*time.Second {
			batch = max(50, batch/2)
		}
	}
	if hint != nil {
		*hint = batch
	}
	for i := range rows {
		rows[i].originalSummary = original
		rows[i].Shallow = h.shallow[rows[i].OID]
	}
	return rows, ctx.Err()
}

// A small, session-local detail cache. Keep parent slices private and bound
// both the number and the size of messages retained after a selection.
type commitDetails struct {
	mu    sync.Mutex
	rows  []Commit
	bytes int
}

func (r *Repo) CompleteCommit(ctx context.Context, row Commit) (Commit, error) {
	if !row.SummaryOnly {
		return row, ctx.Err()
	}
	cache := r.details
	if cache != nil && (!row.originalSummary || !originalHistoryObjects(r.Context(ctx), r.Path)) {
		cache = nil
	}
	if err := ctx.Err(); err != nil {
		return Commit{}, err
	}
	if cache != nil {
		cache.mu.Lock()
		for _, saved := range cache.rows {
			if saved.OID == row.OID {
				cache.mu.Unlock()
				saved.Parents = slices.Clone(saved.Parents)
				saved.Shallow = r.shallowIDs[row.OID]
				return saved, ctx.Err()
			}
		}
		cache.mu.Unlock()
	}
	rows, err := r.CommitObjects(ctx, []string{row.OID})
	if err != nil {
		return Commit{}, err
	}
	full := rows[0]
	if cache != nil && len(full.Message) <= 1<<20 {
		saved := full
		saved.Parents = slices.Clone(full.Parents)
		cache.mu.Lock()
		cache.rows = append(cache.rows, saved)
		cache.bytes += len(saved.Message)
		for len(cache.rows) > 128 || cache.bytes > 4<<20 {
			cache.bytes -= len(cache.rows[0].Message)
			cache.rows[0] = Commit{}
			cache.rows = cache.rows[1:]
		}
		cache.mu.Unlock()
	}
	return full, nil
}
