package gitread

import (
	"bufio"
	"bytes"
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

// An unindexed stream often names a parent shortly before that object
// appears. The slot only selects a candidate. Keep independent strings
// so an isolated row cannot retain a large unrelated block of IDs.
type summaryIDs [512]string

func (s *summaryIDs) id(raw []byte) string {
	slot := (uint(raw[0])*31 + uint(raw[1])*17 + uint(raw[2])) % uint(len(s))
	if string(raw) != s[slot] {
		s[slot] = string(raw)
	}
	return s[slot]
}

// Parallel backports often repeat subjects. Short candidates retain
// at most 1 + ... + 127 bytes. Long ones use only the preceding value.
type summarySubjects [128]string

func (s *summarySubjects) intern(raw []byte, previous string) string {
	if len(raw) < len(s) {
		if last := s[len(raw)]; string(raw) == last {
			return last
		}
	}
	if string(raw) != previous {
		previous = string(raw)
	}
	if len(raw) < len(s) {
		s[len(raw)] = previous
	}
	return previous
}

func summaryParentID(raw []byte, ids []string, slot int, recent *summaryIDs) string {
	if recent != nil {
		return recent.id(raw)
	}
	if parent := findIndexedParent(raw, ids, slot); parent != "" {
		return parent
	}
	return string(raw)
}

// Parent lists must remain independently writable. Handle the two
// common cases without first copying the whole field from the scanner.
func summaryParents(raw []byte, ids []string, slot int, recent *summaryIDs) ([]string, error) {
	if validOID(raw) {
		return []string{summaryParentID(raw, ids, slot, recent)}, nil
	}
	if a, b, ok := bytes.Cut(raw, []byte{' '}); ok && validOID(a) && validOID(b) {
		return []string{summaryParentID(a, ids, slot, recent), summaryParentID(b, ids, slot, recent)}, nil
	}
	// Keep the general field grammar for roots, octopus merges and
	// noncanonical whitespace. Even a wide merge needs only one copy.
	parents := strings.Fields(string(raw))
	for _, id := range parents {
		if !validOID(id) {
			return nil, errors.New("提交 ID 格式错误")
		}
	}
	return parents, nil
}

// A batch addresses absolute rows in the complete traversal. Continuous
// reads (including a cached prefix) need no per-row position storage.
// A sparse selection must be independent of rows: the Git input writer
// and output scanner can run concurrently and a retry may rewrite rows.
type summarySlots struct {
	first, count int
	sparse       []int
}

func (s summarySlots) at(row int) int {
	if s.sparse != nil {
		return s.sparse[row]
	}
	return s.first + row
}

func (s summarySlots) batch(offset, limit int) summarySlots {
	n := min(limit, s.count-offset)
	if s.sparse != nil {
		return summarySlots{count: n, sparse: s.sparse[offset : offset+n]}
	}
	return summarySlots{first: s.first + offset, count: n}
}

func (s summarySlots) input(ids []string) *historyIDReader {
	if s.sparse == nil {
		ids = ids[s.first : s.first+s.count]
	}
	return &historyIDReader{ids: ids, positions: s.sparse}
}

// Compare scanner bytes before allocating duplicate ID strings. The
// initial SSH prefix has no index yet and must validate each ID on its own.
func scanSummaries(r io.Reader, ids []string, positions summarySlots, yield func(int, Commit) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Split(splitHistoryField)
	scanner.Buffer(make([]byte, 64<<10), MaxOutput+1)
	authors := make(historyIdentities)
	var subjects summarySubjects
	var c Commit
	field, size, row, slot := 0, 0, 0, 0
	for scanner.Scan() {
		raw := scanner.Bytes()
		size += len(raw) + 1
		if size > MaxOutput {
			return ErrLimit
		}
		switch field {
		case 0:
			slot = row
			if ids == nil {
				c.OID = scanner.Text()
				if !validOID(c.OID) {
					return errors.New("提交数据不完整")
				}
			} else {
				if row >= positions.count {
					return errors.New("提交数据不完整")
				}
				slot = positions.at(row)
				c.OID = ids[slot]
				if string(raw) != c.OID {
					return errors.New("提交顺序与历史索引不一致")
				}
			}
		case 1:
			// Keep the single adjacent parent cheap even at a block boundary.
			if slot+1 < len(ids) && string(raw) == ids[slot+1] {
				c.Parents = []string{ids[slot+1]}
				break
			}
			parents, err := summaryParents(raw, ids, slot, nil)
			if err != nil {
				return err
			}
			c.Parents = parents
		case 2:
			c.Author = authors.intern(raw)
		case 3:
			stamp, err := strconv.ParseInt(string(raw), 10, 64)
			if err != nil {
				return errors.New("提交数据不完整")
			}
			c.Time = stamp
		case 4:
			c.Message = subjects.intern(raw, c.Message)
			c.SummaryOnly = true
			if err := yield(slot, c); err != nil {
				return err
			}
			row++
			field, size = 0, 0
			continue
		}
		field++
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if field != 0 {
		return io.ErrUnexpectedEOF
	}
	return nil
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
	var commits []Commit
	err = streamHistoryCommand(ctx, r.Path, args, nil, func(out io.Reader) error {
		return scanSummaries(out, nil, summarySlots{}, func(_ int, c Commit) error {
			if h.prefixOnly {
				return errors.New("提交数据不完整")
			}
			if len(commits) == q.Limit-1 {
				// The lookahead proves there are more rows. Do not retain
				// its payload in the backing array of the visible prefix.
				h.prefixOnly = true
				return nil
			}
			commits = append(commits, c)
			return nil
		})
	})
	if err != nil {
		return nil, nil, err
	}
	original := originalHistoryObjects(ctx, r.Path)
	for i := range commits {
		commits[i].originalSummary = original
		commits[i].Shallow = h.shallow[commits[i].OID]
		h.ids = append(h.ids, commits[i].OID)
	}
	return commits, h, ctx.Err()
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

// SummaryPositions is used only for this read. MatchesOrder must reject
// duplicates and incomplete or reordered views. The request carries a
// concrete immutable table, never a callback or a reference to a page.
type SummaryPositions interface {
	MatchesOrder([]Commit) bool
	Lookup(string) (int, bool)
}

type summaryReadMode uint8

const (
	summaryDetached summaryReadMode = iota
	summaryPublished
	summaryPreview
)

// ReadPreviewSummaries is for a temporary first screen that will be
// replaced by a full read. Ask Git for every requested row, without
// accepting previous records or authorizing reuse of this result.
func (h *HistoryIndex) ReadPreviewSummaries(ctx context.Context, start, count int) ([]Commit, error) {
	return h.readSummaries(ctx, start, count, nil, nil, nil, summaryPreview)
}

// ReadSummaries reuses records only by exact object ID. Ordering, membership
// and shallow boundaries always come from the newly resolved traversal.
func (h *HistoryIndex) ReadSummaries(ctx context.Context, start, count int, previous []Commit) ([]Commit, error) {
	return h.readSummaries(ctx, start, count, previous, nil, nil, summaryDetached)
}

// ReadIndexedSummaries can borrow an existing index for the previous window.
func (h *HistoryIndex) ReadIndexedSummaries(ctx context.Context, start, count int, previous []Commit, positions SummaryPositions) ([]Commit, error) {
	return h.readSummaries(ctx, start, count, previous, positions, nil, summaryDetached)
}

// PublishedSummaries is for a complete, read-only window. Reuse the previous
// array only in the exact new Git order. Keep the new execution binding and
// index, including when Git gave two different scopes the same sequence.
func (h *HistoryIndex) PublishedSummaries(ctx context.Context, previous []Commit, positions SummaryPositions) ([]Commit, *HistoryIndex, error) {
	if !h.TotalKnown() || h.endpoint.Host != "" || !h.query.BranchTraversal() {
		return nil, nil, errors.New("历史结果与原请求不匹配")
	}
	rows, err := h.readSummaries(ctx, 0, h.Len(), previous, positions, nil, summaryPublished)
	if err != nil {
		return nil, nil, err
	}
	// The index already published with the first screen must stay immutable.
	// The final index can use the validated strings in the chosen records.
	if len(previous) == 0 || len(rows) == 0 || !rows[0].originalSummary {
		return rows, h, nil
	}
	next := *h
	next.packed = nil
	next.ids = make([]string, len(rows))
	for i := range rows {
		next.ids[i] = rows[i].OID
	}
	return rows, &next, ctx.Err()
}

func (h *HistoryIndex) matchesSummaries(previous []Commit) bool {
	if len(previous) != len(h.ids) || cap(previous) != len(previous) {
		return false
	}
	for i := range previous {
		c := &previous[i]
		if !c.SummaryOnly || !c.originalSummary || c.OID != h.ids[i] || c.Shallow != h.shallow[c.OID] {
			return false
		}
	}
	return true
}

// NextSummaries carries the learned SSH batch size across successive windows
// of this traversal. Refreshes and independent reads start with a fresh budget.
// Copy the descriptor, sharing only immutable IDs, query and binding.
func (h *HistoryIndex) NextSummaries(ctx context.Context, start, count int) ([]Commit, *HistoryIndex, error) {
	if !h.TotalKnown() {
		return nil, nil, errors.New("历史结果与原请求不匹配")
	}
	next := *h
	rows, err := h.readSummaries(ctx, start, count, nil, nil, &next.summaryBatch, summaryDetached)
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

// Reuse positions only for a complete, unique source. The fallback
// keeps the last eligible record per ID, even with mixed provenance.
func (h *HistoryIndex) summaryLookup(start, count int, previous []Commit, positions SummaryPositions) func(string) (int, bool) {
	if len(previous) == 0 {
		return nil
	}
	if positions != nil && positions.MatchesOrder(previous) {
		return func(id string) (int, bool) {
			i, ok := positions.Lookup(id)
			if !ok || i < 0 || i >= len(previous) {
				return 0, false
			}
			c := &previous[i]
			return i, c.SummaryOnly && c.originalSummary && c.OID == id
		}
	}
	// A first screen can be much smaller than the previous traversal.
	// Only keep matches for its own IDs in that case.
	small := count < len(previous)
	known := make(map[string]int, min(count, len(previous)))
	if small {
		for _, id := range h.ids[start : start+count] {
			known[id] = -1
		}
	}
	for i := range previous {
		commit := &previous[i]
		if commit.SummaryOnly && commit.originalSummary {
			if small {
				if _, wanted := known[commit.OID]; !wanted {
					continue
				}
			}
			known[commit.OID] = i
		}
	}
	if len(known) == 0 {
		return nil
	}
	return func(id string) (int, bool) {
		i, ok := known[id]
		return i, ok && i >= 0
	}
}

// Fill the hits in Git order, then describe the remaining IDs for log
// --stdin. Only disjoint gaps need a second pass and an exact-size list.
func (h *HistoryIndex) fillSummaries(rows []Commit, start int, previous []Commit, lookup func(string) (int, bool), published bool) summarySlots {
	if lookup == nil {
		return summarySlots{first: start, count: len(rows)}
	}
	var missing summarySlots
	last := -1
	for i, id := range h.ids[start : start+len(rows)] {
		if j, ok := lookup(id); ok {
			rows[i] = previous[j]
			if !published {
				rows[i].Parents = slices.Clone(rows[i].Parents)
			}
			continue
		}
		if missing.count == 0 {
			missing.first = start + i
		}
		missing.count++
		last = start + i
	}
	if missing.count > 0 && last-missing.first+1 != missing.count {
		missing.sparse = make([]int, 0, missing.count)
		for i := missing.first; i <= last; i++ {
			if !rows[i-start].SummaryOnly {
				missing.sparse = append(missing.sparse, i)
			}
		}
	}
	return missing
}

func (h *HistoryIndex) readSummaries(ctx context.Context, start, count int, previous []Commit, priorPositions SummaryPositions, hint *int, mode summaryReadMode) ([]Commit, error) {
	if !h.TotalKnown() || start < 0 || start > h.Len() || count < 0 || count > h.Len()-start {
		return nil, errors.New("历史结果与原请求不匹配")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if h.packed != nil {
		// Use a private, range-relative view for this batch. Positions in
		// the published traversal and any previous window remain unchanged.
		batch := *h
		batch.ids = h.idRange(start, start+count)
		batch.packed = nil
		h = &batch
		start = 0
	}
	ctx = withEndpointBinding(ctx, h.endpoint, h.binding)
	published := mode == summaryPublished
	original := mode != summaryPreview && count > 0 && h.reusableSummaries(ctx)
	if published && original && start == 0 && count == h.Len() && h.matchesSummaries(previous) {
		return previous, ctx.Err()
	}
	var lookup func(string) (int, bool)
	if original {
		lookup = h.summaryLookup(start, count, previous, priorPositions)
	}
	rows := make([]Commit, count)
	missing := h.fillSummaries(rows, start, previous, lookup, published)
	batch := 1000
	if h.endpoint.Host == "" {
		batch = missing.count
	} else if hint != nil && *hint > 0 {
		batch = *hint
	}
	args := []string{"log", "--no-walk=unsorted", "--no-show-signature", "-z", "--format=" + summaryFormat, "--stdin", "--"}
	for offset := 0; offset < missing.count; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		positions := missing.batch(offset, batch)
		input := positions.input(h.ids)
		began := time.Now()
		// Fill the unpublished result directly. Retried batches start at
		// the same position and must replace every partially decoded row.
		received := 0
		err := streamHistoryCommand(ctx, h.path, args, input, func(out io.Reader) error {
			return scanSummaries(out, h.ids, positions, func(i int, c Commit) error {
				rows[i-start] = c
				received++
				return nil
			})
		})
		if err != nil {
			if ctx.Err() == nil && h.endpoint.Host != "" && positions.count > 50 && errors.Is(err, context.DeadlineExceeded) {
				batch = max(50, positions.count/2)
				continue
			}
			return nil, err
		}
		// Check completeness after the command so a partial timeout can retry.
		if received != positions.count {
			return nil, errors.New("提交数据不完整")
		}
		offset += positions.count
		if elapsed := time.Since(began); elapsed < 2*time.Second && positions.count == batch {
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
