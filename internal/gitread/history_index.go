package gitread

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
)

// EqualCommitWindows compares the complete published data, including runtime
// provenance. An identical OID list can carry different parents or messages.
func EqualCommitWindows(a, b []Commit) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := &a[i], &b[i]
		if x.OID != y.OID || x.originalSummary != y.originalSummary || x.SummaryOnly != y.SummaryOnly ||
			x.Shallow != y.Shallow || x.Time != y.Time || x.Identity() != y.Identity() ||
			x.Author != y.Author || x.Message != y.Message ||
			(x.Parents == nil) != (y.Parents == nil) || !slices.Equal(x.Parents, y.Parents) {
			return false
		}
	}
	return true
}

// HistoryIndex is an immutable snapshot of one filtered traversal. Fixed OIDs
// make subsequent pages independent of changing refs and of previous requests.
// No process, pipe or mutable cursor is retained between page reads.
type HistoryIndex struct {
	binding      *Binding
	endpoint     SSHConfig
	path         string
	common       string
	probePath    string
	probeVersion string
	query        Query
	ids          []string
	packed       *packedHistoryIDs // non-nil only in a compacted local paged index; ids is then nil
	shallow      map[string]bool
	prefixOnly   bool
	prefixStamp  string
	// Transport hint for the next progressive window, never a read cursor.
	summaryBatch int
}

func (h *HistoryIndex) SameLocation(r *Repo) bool {
	return h != nil && r != nil && h.endpoint.ID() == r.Endpoint.ID() && h.path == r.Path
}

// CanReuseSummaries admits data only. The new traversal and its tasks always
// use the incoming binding. At startup, opening the repository and verifying
// the configured Git run concurrently. The latter can fill in the previously
// empty path and version without changing the executable used by the former.
func (h *HistoryIndex) CanReuseSummaries(r *Repo, next *Binding) bool {
	if next == nil || !h.SameLocation(r) || h.common != r.Common || h.binding == nil {
		return false
	}
	if h.binding.info.ConfigurationID == next.info.ConfigurationID {
		return true
	}
	prior := h.binding.executor
	if h.probePath == "" || h.probeVersion == "" || h.probePath != r.Capabilities.localProbePath ||
		h.probeVersion != r.Capabilities.GitVersion {
		return false
	}
	prior.Path, prior.Version = h.probePath, h.probeVersion
	return prior == next.executor
}

func (h *HistoryIndex) Matches(r *Repo, q Query) bool {
	return h != nil && h.endpoint.ID() == r.Endpoint.ID() && h.path == r.Path && h.query.Order == q.Order && slices.Equal(h.query.Tips, q.Tips) && slices.Equal(h.query.Exact, q.Exact) && h.query.Text == q.Text && h.query.Kind == q.Kind && h.query.Path == q.Path && h.query.Since == q.Since && h.query.Until == q.Until && h.query.Regexp == q.Regexp && h.query.Follow == q.Follow && slices.Equal(h.query.Filters, q.Filters)
}

// WithLocalBinding shares an immutable local traversal with an equivalent execution configuration.
func (h *HistoryIndex) WithLocalBinding(ctx context.Context, r *Repo) *HistoryIndex {
	if h == nil || r.Endpoint.Host != "" || h.endpoint.Host != "" || h.path != r.Path {
		return nil
	}
	current := BindingFromContext(r.Context(ctx))
	if h.binding == current {
		return h
	}
	if h.binding == nil || h.binding.executor != current.executor {
		return nil
	}
	// Only the immutable traversal data crosses requests. Subsequent reads
	// must run with the newly admitted request's binding.
	copy := *h
	copy.binding = current
	return &copy
}

// Binding returns the execution snapshot for subsequent reads.
func (h *HistoryIndex) Binding() *Binding { return h.binding }

func (r *Repo) newHistoryIndex(ctx context.Context, q Query) *HistoryIndex {
	h := &HistoryIndex{binding: BindingFromContext(ctx), endpoint: endpointConfiguration(ExecutorFromContext(ctx).SSH), path: r.Path, common: r.Common, query: q, shallow: r.shallowIDs}
	// A background refresh can replace the repo descriptor without changing
	// its identity. Keep the original probe only for the binding that ran it.
	if e := h.binding.executor; h.binding == r.binding && e.SSH.Host == "" && e.Path == "" && e.Version == "" {
		h.probePath, h.probeVersion = r.Capabilities.localProbePath, r.Capabilities.GitVersion
	}
	h.query.Tips = slices.Clone(q.Tips)
	h.query.Filters = slices.Clone(q.Filters)
	h.query.Exact = slices.Clone(q.Exact)
	return h
}

// BranchTraversal contains no text, path, date or explicit commit filters.
func (q Query) BranchTraversal() bool {
	return q.Text == "" && q.Path == "" && q.Since == "" && q.Until == "" && len(q.Filters) == 0 && len(q.Exact) == 0
}

// FullBranchHistory obtains the index and immutable commit records from the
// same Git stream. The fast path is restricted to an unfiltered ref traversal,
// so parent identity is identical to the no-walk object reads used for paging.
func (r *Repo) FullBranchHistory(ctx context.Context, q Query) ([]Commit, *HistoryIndex, error) {
	return r.branchHistory(ctx, q, 0)
}

// BranchHistoryForDisplay keeps the single Git walk used for unlimited
// local reads. At or above minimum, the caller hydrates details on demand.
func (r *Repo) BranchHistoryForDisplay(ctx context.Context, q Query, minimum int) ([]Commit, *HistoryIndex, error) {
	if minimum <= 0 || r.Endpoint.Host != "" || q.Follow {
		return nil, nil, errors.New("需要本地分支历史和有效的摘要门槛")
	}
	return r.branchHistory(ctx, q, minimum)
}

func (r *Repo) branchHistory(ctx context.Context, q Query, minimum int) ([]Commit, *HistoryIndex, error) {
	if !q.BranchTraversal() || q.Skip != 0 {
		return nil, nil, errors.New("需要无过滤的分支历史")
	}
	ctx = r.Context(ctx)
	h := r.newHistoryIndex(ctx, q)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if len(q.Tips) == 0 {
		return nil, h, nil
	}
	format := historyRecordFormat
	if minimum > 0 {
		format += "%x00%s"
	}
	args, err := historyArgs(q, format, false)
	if err != nil {
		return nil, nil, err
	}
	var commits []Commit
	err = streamHistoryCommand(ctx, r.Path, args, nil, func(out io.Reader) error {
		var err error
		commits, err = parseBranchStream(out, minimum)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	// Apply the same provenance checks as indexed local reads. Replacements,
	// grafts, shallow boundaries or recoding can change a record at a fixed ID.
	original := minimum > 0 && len(commits) >= minimum && h.reusableSummaries(ctx)
	h.ids = make([]string, len(commits))
	for i := range commits {
		h.ids[i] = commits[i].OID
		commits[i].Shallow = h.shallow[commits[i].OID]
		commits[i].originalSummary = original
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	return commits, h, nil
}

// WithinAutoLimit checks whether the new traversal is a subset of this
// unfiltered index. It is a cost hint only; Git still supplies the actual result.
func (h *HistoryIndex) WithinAutoLimit(q Query, limit int) bool {
	if h == nil || h.prefixOnly || limit <= 0 || h.Len() > limit || h.endpoint.Host != "" || q.Skip != 0 || !q.BranchTraversal() || len(q.Tips) == 0 || len(q.Tips) > len(h.query.Tips) {
		return false
	}
	old := h.query
	if !old.BranchTraversal() {
		return false
	}
	if len(q.Tips) == 1 {
		return slices.Contains(old.Tips, q.Tips[0])
	}
	tips := make(map[string]bool, len(old.Tips))
	for _, id := range old.Tips {
		tips[id] = true
	}
	for _, id := range q.Tips {
		if !tips[id] {
			return false
		}
	}
	return true
}

func (r *Repo) HistoryIndex(ctx context.Context, q Query) (*HistoryIndex, error) {
	ctx = r.Context(ctx)
	h := r.newHistoryIndex(ctx, q)
	if q.Kind == ExpressionKind {
		return r.expressionIndex(ctx, q, h)
	}
	if len(q.Exact) > 0 {
		exact := map[string]bool{}
		for _, id := range q.Exact {
			if !validOID(id) {
				return nil, errors.New("选集含无效提交 ID")
			}
			exact[id] = true
		}
		base := q
		base.Exact = nil
		index, err := r.HistoryIndex(ctx, base)
		if err != nil {
			return nil, err
		}
		for _, id := range index.ids {
			if exact[id] {
				h.ids = append(h.ids, id)
			}
		}
		return h, nil
	}
	if q.Kind == "提交" && q.Text != "" {
		return r.combinedHistoryIndex(ctx, q, h)
	}
	if len(q.Filters) > 0 {
		return r.filteredHistoryIndex(ctx, q, h)
	}
	if len(q.Tips) == 0 {
		return h, nil
	}
	if r.needsHistoryDateFallback(ctx, q) {
		ids, err := r.datedHistoryIDs(ctx, q)
		if err != nil {
			return nil, err
		}
		h.ids = ids
		return h, nil
	}
	args, err := historyArgs(q, "%H", false)
	if err != nil {
		return nil, err
	}
	err = streamHistoryCommand(ctx, r.Path, args, nil, func(out io.Reader) error {
		var parseErr error
		h.ids, parseErr = parseHistoryIDs(out)
		return parseErr
	})
	if r.Endpoint.Host != "" && q.BranchTraversal() && ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		h.ids, err = r.pagedHistoryIDs(ctx, q)
	}
	if err != nil {
		return nil, err
	}
	return h, nil
}

// Read fetches exactly these indexed objects, without ancestry traversal or
// --skip. limit=0 reads all remaining objects using one bounded-record stream.
func (h *HistoryIndex) Read(ctx context.Context, skip, limit int) ([]Commit, bool, error) {
	if h.prefixOnly {
		return nil, false, errors.New("搜索索引尚未完整")
	}
	ctx = withEndpointBinding(ctx, h.endpoint, h.binding)
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	start := min(h.Len(), max(0, skip))
	end := h.Len()
	if limit > 0 {
		end = start + min(limit, end-start)
	}
	cs, err := readHistoryObjects(ctx, h.path, h.idRange(start, end))
	for i := range cs {
		cs[i].Shallow = h.shallow[cs[i].OID]
	}
	return cs, end < h.Len(), err
}

func splitHistoryField(data []byte, atEOF bool) (int, []byte, error) {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF && len(data) > 0 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	return 0, nil, nil
}

func readHistoryObjects(ctx context.Context, path string, ids []string) ([]Commit, error) {
	batch := len(ids)
	if ExecutorFromContext(ctx).SSH.Host != "" {
		batch = 1000
	}
	return readHistoryBatches(ctx, path, ids, batch)
}
func readHistoryBatches(ctx context.Context, path string, ids []string, batch int) ([]Commit, error) {
	if len(ids) <= max(1, batch) {
		return readHistoryObjectBatch(ctx, path, ids)
	}
	all := make([]Commit, 0, len(ids))
	for len(ids) > 0 {
		n := min(len(ids), max(1, batch))
		cs, err := readHistoryObjectBatch(ctx, path, ids[:n])
		if err != nil {
			return nil, err
		}
		all = append(all, cs...)
		ids = ids[n:]
	}
	return all, nil
}

const historyRecordFormat = "%H%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ct%x00%ce%x00%B"

func readHistoryObjectBatch(ctx context.Context, path string, ids []string) ([]Commit, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	cs := make([]Commit, 0, len(ids))
	args := []string{"log", "--no-walk=unsorted", "--no-show-signature", "-z", "--format=" + historyRecordFormat, "--stdin", "--"}
	err := streamHistoryCommand(ctx, path, args, &historyIDReader{ids: ids}, func(out io.Reader) error {
		return scanHistoryCommits(out, ids, func(c Commit) { cs = append(cs, c) })
	})
	if err != nil {
		return nil, err
	}
	// A failed Git process can also produce an empty or short stream.
	// Preserve its diagnostic before enforcing the snapshot contract.
	if err := linkHistoryIDs(cs, ids); err != nil {
		return nil, err
	}
	return cs, nil
}

// Each packed ID occupies its hex width plus one separator.
const historyIDBlockBytes = 2048

// A date-order walk often interleaves several branches. For a possible
// parent, try the rest of this logical group of packed IDs. This limits
// the search and keeps sparse selections from retaining distant blocks.
// Page boundaries may shift the packing, so always compare the full ID.
func findIndexedParent(raw []byte, ids []string, slot int) string {
	if slot+1 >= len(ids) || len(raw) != 40 && len(raw) != 64 {
		return ""
	}
	width := historyIDBlockBytes / (len(raw) + 1)
	end := min(len(ids), slot+width-slot%width)
	for i := slot + 1; i < end; i++ {
		if len(ids[i]) == len(raw) && ids[i][0] == raw[0] && string(raw) == ids[i] {
			return ids[i]
		}
	}
	return ""
}

func parseHistoryIDs(r io.Reader) ([]string, error) {
	// Separate pipe buffering from the per-field limit. Git can send a
	// single ID or many in one write. Keep the same storage in both cases.
	scanner := bufio.NewScanner(bufio.NewReaderSize(r, 4096))
	scanner.Split(splitHistoryField)
	scanner.Buffer(make([]byte, 256), 256)

	// Pack validated names into small immutable strings. An individual
	// selected ID must not pin the entire traversal. Count as we go so
	// the final index needs just one array of string headers.
	var blocks []string
	var block strings.Builder
	count := 0
	for scanner.Scan() {
		id := bytes.TrimSpace(scanner.Bytes())
		if block.Cap()-block.Len() < len(id)+1 {
			if block.Len() > 0 {
				blocks = append(blocks, block.String())
				block.Reset()
			}
			block.Grow(historyIDBlockBytes)
		}
		start := block.Len()
		block.Write(id)
		if !validOID(block.String()[start:]) {
			return nil, errors.New("提交 ID 格式错误")
		}
		block.WriteByte(0)
		count++
	}
	if count == 0 {
		return nil, scanner.Err()
	}
	blocks = append(blocks, block.String())
	ids := make([]string, 0, count)
	for _, text := range blocks {
		for len(text) > 0 {
			id, tail, _ := strings.Cut(text, "\x00")
			ids = append(ids, id)
			text = tail
		}
	}
	return ids, scanner.Err()
}

// A record remains capped at MaxOutput, while total output can exceed it.
// Parsing is incremental: a complete full-history byte buffer is never held.
func parseHistoryStream(r io.Reader) ([]Commit, error) { return parseBranchStream(r, 0) }

func parseBranchStream(r io.Reader, minimum int) ([]Commit, error) {
	var summary *branchSummaryStream
	if minimum > 0 {
		summary = &branchSummaryStream{minimum: minimum}
	}
	// The count is unknown until EOF. Keep short walks in a single slice,
	// then collect full blocks without repeatedly moving all earlier rows.
	const blockRows = 512
	var blocks [][]Commit
	var result []Commit
	err := scanHistoryRecords(r, nil, summary, func(c Commit) {
		if c.SummaryOnly && summary != nil && len(summary.prefix) > 0 {
			// Release the bounded full-text prefix as soon as the window
			// crosses the threshold, including any completed blocks.
			for _, part := range blocks {
				summary.compactPrefix(part)
			}
			summary.compactPrefix(result)
			summary.prefix = nil
		}
		if len(result) == blockRows {
			blocks = append(blocks, result)
			result = make([]Commit, 0, blockRows)
		}
		result = append(result, c)
	})
	if err != nil {
		return nil, err
	}
	if len(blocks) > 0 {
		joined := make([]Commit, 0, len(blocks)*blockRows+len(result))
		for _, part := range blocks {
			joined = append(joined, part...)
		}
		result = append(joined, result...)
	}
	return result, linkHistoryIDs(result, nil)
}

// Only link equal IDs in unpublished rows. Git determines the parent list
// even when the first parent happens to be the next result.
func linkHistoryIDs(result []Commit, ids []string) error {
	if ids != nil && len(result) != len(ids) {
		return errors.New("提交数据不完整")
	}
	for i := range result {
		if ids != nil {
			if result[i].OID != ids[i] {
				return errors.New("提交顺序与历史索引不一致")
			}
			result[i].OID = ids[i]
		}
		if i > 0 {
			parents := result[i-1].Parents
			if len(parents) > 0 && parents[0] == result[i].OID {
				parents[0] = result[i].OID
			}
		}
	}
	return nil
}

// Pool only short, repeated names and email addresses within this Git stream.
// Never retain a scanner buffer or normalize identity bytes.
type historyIdentities map[string]string

func (names historyIdentities) intern(raw []byte) string {
	if len(raw) > 256 {
		return string(raw)
	}
	if s, ok := names[string(raw)]; ok {
		return s
	}
	s := string(raw)
	if len(names) < 512 {
		names[s] = s
	}
	return s
}

func scanHistoryCommits(r io.Reader, ids []string, yield func(Commit)) error {
	return scanHistoryRecords(r, ids, nil, yield)
}

func scanHistoryRecords(r io.Reader, ids []string, summary *branchSummaryStream, yield func(Commit)) error {
	scanner := bufio.NewScanner(r)
	scanner.Split(splitHistoryField)
	scanner.Buffer(make([]byte, 64<<10), MaxOutput+1)
	record := historyFields{ids: ids}
	names := make(historyIdentities)
	pool := make(historyIdentityPool)
	fields, size := 0, 0
	for scanner.Scan() {
		raw := scanner.Bytes()
		if summary != nil && fields == historyFieldCount {
			// Only a display stream has the extra subject. Bound it separately
			// so the original full-record limit still applies unchanged.
			if len(raw) >= MaxOutput {
				return ErrLimit
			}
			summary.subject(&record, raw)
		} else {
			size += len(raw) + 1
			if size > MaxOutput {
				return ErrLimit
			}
			if summary == nil {
				record.read(fields, raw, names)
			} else if err := summary.read(&record, fields, raw, names); err != nil {
				return err
			}
			fields++
			if fields < historyFieldCount || summary != nil {
				continue
			}
		}
		c, err := record.finish(pool)
		if err != nil {
			return err
		}
		yield(c)
		record.slot++
		fields, size = 0, 0
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return ErrLimit
		}
		return err
	}
	if fields != 0 {
		return io.ErrUnexpectedEOF
	}
	return nil
}
