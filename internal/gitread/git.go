// Package gitread exposes read-only Git operations through a captured binding.
package gitread

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"xggit/internal/historyorder"
)

const MaxOutput = 32 << 20
const MaxBlob = 12 << 20

var ErrLimit = errors.New("内容超过读取上限，请缩小查询范围")

// Keep the buffer named: embedding it would promote ReadFrom and let io.Copy
// bypass Write and its limit.
type capped struct {
	buffer   bytes.Buffer
	limit    int
	hitLimit bool
}

func (b *capped) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buffer.Len() {
		b.hitLimit = true
		return 0, ErrLimit
	}
	return b.buffer.Write(p)
}

func (b *capped) Bytes() []byte  { return b.buffer.Bytes() }
func (b *capped) String() string { return b.buffer.String() }

type Repo struct {
	details                               *commitDetails
	binding                               *Binding
	Endpoint                              SSHConfig `json:"endpoint,omitempty"`
	Path, Common, Head, Branch, EmptyTree string
	Bare                                  bool
	Shallow                               bool
	Capabilities                          Capabilities
	shallowIDs                            map[string]bool
}
type Ref struct {
	Name, OID, Kind       string
	Upstream              string
	ObjectOID, TargetType string
	Time                  int64
}
type Worktree struct {
	Path, Head, Branch string
	Bare               bool
}
type Commit struct {
	// Runtime provenance only. Restored summaries cannot authorize cache reuse.
	originalSummary bool
	SummaryOnly     bool
	Shallow         bool
	commitTime      uint32 // Inline committer seconds when representable.
	OID             string
	Parents         []string
	Author, Message string
	Time            int64
	identity        *CommitIdentity
}

// Match git log %s for full %B messages without changing their original bytes.
// Most subjects occupy a single line and need no extra storage.
func (c Commit) Subject() string {
	if c.SummaryOnly {
		return c.Message
	}
	var first string
	var joined strings.Builder
	for line := range strings.SplitSeq(c.Message, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if line == "" {
			if first != "" {
				break
			}
			continue
		}
		if first == "" {
			first = line
			continue
		}
		if joined.Len() == 0 {
			joined.WriteString(first)
		}
		joined.WriteByte(' ')
		joined.WriteString(line)
	}
	if joined.Len() != 0 {
		return joined.String()
	}
	return first
}
func Short(s string) string { return shortOID(s) }

func shortOID[T string | []byte](s T) T { return s[:min(len(s), 9)] }

func Open(ctx context.Context, dir string) (*Repo, error) {
	endpoint, remotePath, err := ParseLocation(dir)
	if err != nil {
		return nil, err
	}
	inherited := ExecutorFromContext(ctx).SSH
	if endpoint.Host != "" {
		if inherited.ID() == endpoint.ID() {
			endpoint = inherited
		}
		dir = remotePath
	} else if inherited.Host != "" {
		endpoint = inherited
	}
	ctx = WithSSH(ctx, endpoint)
	abs, err := BindingFromContext(ctx).paths.absolute(dir)
	if err != nil {
		return nil, err
	}
	capabilities, err := probeGit(ctx, abs)
	if err != nil {
		return nil, err
	}
	b, err := run(ctx, abs, 4096, "rev-parse", "--path-format=absolute", "--is-bare-repository", "--is-shallow-repository", "--show-object-format", "--git-common-dir")
	if err != nil {
		return nil, err
	}
	// Fixed fields come first. The final path may itself contain whitespace
	// or newlines, so remove only the record terminator supplied by Git.
	fields := strings.SplitN(strings.TrimSuffix(string(b), "\n"), "\n", 4)
	if len(fields) != 4 || fields[2] == "" || fields[3] == "" || (fields[0] != "true" && fields[0] != "false") || (fields[1] != "true" && fields[1] != "false") {
		return nil, errors.New("无法识别仓库")
	}
	r := &Repo{binding: BindingFromContext(ctx), Endpoint: endpointConfiguration(endpoint), Path: abs, Common: fields[3], Bare: fields[0] == "true", Shallow: fields[1] == "true", Capabilities: capabilities}
	if !r.Bare {
		b, err = run(ctx, abs, 4096, "rev-parse", "--show-toplevel")
		if err != nil {
			return nil, err
		}
		r.Path = strings.TrimSuffix(string(b), "\n")
	}
	if r.Shallow {
		root, e := r.fileRoot(ctx, commonRoot)
		if e != nil {
			return nil, e
		}
		data, e := root.read(ctx, "shallow", MaxOutput)
		if e != nil {
			return nil, e
		}
		r.shallowIDs = map[string]bool{}
		for _, id := range strings.Fields(string(data)) {
			if !validOID(id) {
				return nil, errors.New("浅克隆边界格式错误")
			}
			r.shallowIDs[id] = true
		}
	}
	r.Head, err = r.Resolve(ctx, "HEAD")
	if errors.Is(err, ErrSSH) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, err
	}
	b, err = run(ctx, r.Path, 4096, "symbolic-ref", "--quiet", "--short", "HEAD")
	if errors.Is(err, ErrSSH) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil, err
	}
	r.Branch = strings.TrimSpace(string(b))
	r.Capabilities.ObjectFormat = fields[2]
	// Git hashes the canonical header and empty payload. Avoid a separate
	// round trip for known formats, retaining Git's answer for future ones.
	switch fields[2] {
	case "sha1":
		r.EmptyTree = fmt.Sprintf("%x", sha1.Sum([]byte("tree 0\x00")))
	case "sha256":
		r.EmptyTree = fmt.Sprintf("%x", sha256.Sum256([]byte("tree 0\x00")))
	default:
		b, err = run(ctx, r.Path, 4096, "hash-object", "-t", "tree", "--stdin")
		if err != nil {
			return nil, err
		}
		r.EmptyTree = strings.TrimSpace(string(b))
	}
	b, err = run(ctx, r.Path, 4096, "config", "--includes", "--get-regexp", `^(extensions\.partialclone|remote\..*\.promisor)$`)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil || isExitStatus(err, 1) {
		r.Capabilities.PartialClone, r.Capabilities.PartialCloneKnown = partialCloneConfig(string(b))
	}
	// Optional metadata cannot prevent opening an otherwise readable repository.
	// A size limit or unusual config is shown as unknown, with the failed probe in diagnostics.
	r.details = &commitDetails{}
	return r, nil
}
func (r *Repo) Resolve(ctx context.Context, rev string) (string, error) {
	ctx = r.Context(ctx)
	if rev == "" || strings.ContainsRune(rev, 0) {
		return "", errors.New("缺少版本")
	}
	b, e := run(ctx, r.Path, 4096, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
	return strings.TrimSpace(string(b)), e
}

// WorkingBase is the immutable left endpoint of a HEAD-based working comparison.
func (r *Repo) WorkingBase() string {
	if r.Head != "" {
		return r.Head
	}
	return r.EmptyTree
}

var ErrReadHeadChanged = errors.New("工作区 HEAD 已变化，请重新读取")

// CheckReadHead checks the captured HEAD under the same binding as a read.
func (r *Repo) CheckReadHead(ctx context.Context) error {
	head, err := r.Resolve(ctx, "HEAD")
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, ErrSSH) {
		return err
	}
	if head != r.Head {
		return ErrReadHeadChanged
	}
	if head == "" {
		// An unborn branch has no commit to resolve.
		return nil
	}
	return err
}

// ReadMetadata overlaps the three independent SSH channels only after Open
// has established the binding. Never expose a partially successful snapshot.
func (r *Repo) ReadMetadata(ctx context.Context) (refs []Ref, worktrees []Worktree, stashes []Ref, err error) {
	if r.Endpoint.Host != "" {
		var group sync.WaitGroup
		var worktreeErr, stashErr error
		group.Go(func() { worktrees, worktreeErr = r.Worktrees(ctx) })
		group.Go(func() { stashes, stashErr = r.Stashes(ctx) })
		refs, err = r.Refs(ctx)
		group.Wait()
		if ctx.Err() != nil {
			return nil, nil, nil, ctx.Err()
		}
		for _, failure := range []error{err, worktreeErr, stashErr} {
			if failure != nil && !errors.Is(failure, ErrSSH) {
				return nil, nil, nil, failure
			}
		}
		if err == nil && worktreeErr == nil && stashErr == nil {
			return refs, worktrees, stashes, nil
		}
		// Some hosts allow only a single channel. Retry once serially.
	}
	if refs, err = r.Refs(ctx); err != nil {
		return nil, nil, nil, err
	}
	if worktrees, err = r.Worktrees(ctx); err != nil {
		return nil, nil, nil, err
	}
	if stashes, err = r.Stashes(ctx); err != nil {
		return nil, nil, nil, err
	}
	return refs, worktrees, stashes, nil
}

func (r *Repo) Refs(ctx context.Context) ([]Ref, error) {
	ctx = r.Context(ctx)
	b, e := run(ctx, r.Path, MaxOutput, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(*objectname)%00%(objecttype)%00%(*objecttype)%00%(creatordate:unix)%00%(upstream)", "refs/heads", "refs/remotes", "refs/tags")
	if e != nil {
		return nil, e
	}
	var out []Ref
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte{'\n'}) {
		f := strings.Split(string(line), "\x00")
		if len(f) != 7 {
			continue
		}
		oid, typ := f[1], f[3]
		if typ == "tag" {
			oid, typ = f[2], f[4]
			if typ == "tag" {
				info, err := r.TagInfo(ctx, f[1])
				if err != nil {
					return nil, err
				}
				oid, typ = info.Target, info.TargetType
			}
		}
		if typ != "commit" && !strings.HasPrefix(f[0], "refs/tags/") {
			continue
		}

		kind := "branch"
		if strings.HasPrefix(f[0], "refs/remotes/") {
			kind = "remote"
		}
		if strings.HasPrefix(f[0], "refs/tags/") {
			kind = "tag"
		}
		t, _ := strconv.ParseInt(f[5], 10, 64)
		out = append(out, Ref{Name: f[0], OID: oid, Kind: kind, Time: t, Upstream: f[6], ObjectOID: f[1], TargetType: typ})
	}
	return out, nil
}
func (r *Repo) Worktrees(ctx context.Context) ([]Worktree, error) {
	ctx = r.Context(ctx)
	b, e := run(ctx, r.Path, MaxOutput, "worktree", "list", "--porcelain", "-z")
	if e != nil {
		return nil, e
	}
	var out []Worktree
	var w Worktree
	for _, v := range bytes.Split(b, []byte{0}) {
		s := string(v)
		switch {
		case s == "":
			if w.Path != "" {
				// Git reports an absorbed submodule's main worktree as its
				// common git directory. Resolve core.worktree from there, even
				// when the caller is a linked worktree of that submodule.
				if !r.Bare && !w.Bare && BindingFromContext(ctx).paths.equal(w.Path, r.Common) {
					root, err := run(ctx, r.Common, 4096, "rev-parse", "--show-toplevel")
					if err != nil {
						return nil, err
					}
					w.Path = strings.TrimSuffix(string(root), "\n")
				}
				out = append(out, w)
				w = Worktree{}
			}
		case strings.HasPrefix(s, "worktree "):
			w.Path = strings.TrimPrefix(s, "worktree ")
		case strings.HasPrefix(s, "HEAD "):
			w.Head = strings.TrimPrefix(s, "HEAD ")
		case strings.HasPrefix(s, "branch "):
			w.Branch = strings.TrimPrefix(s, "branch ")
		case s == "bare":
			w.Bare = true
		}
	}
	return out, nil
}
func (r *Repo) Stashes(ctx context.Context) ([]Ref, error) {
	ctx = r.Context(ctx)
	b, e := run(ctx, r.Path, MaxOutput, "stash", "list", "--format=%H%x00%gd%x00%gs")
	if e != nil {
		return nil, e
	}
	var out []Ref
	for _, l := range bytes.Split(b, []byte{'\n'}) {
		f := strings.Split(string(l), "\x00")
		if len(f) == 3 {
			out = append(out, Ref{Name: f[1] + " · " + f[2], OID: f[0], Kind: "stash"})
		}
	}
	return out, nil
}

// HistoryFilter is one path/date conjunction; Filters is their union.
// The remaining Query fields constrain that union (e.g. text or file history).
type HistoryFilter struct{ Path, Since, Until string }

// Label describes the filter to the user; text translates a message key.
func (f HistoryFilter) Label(text func(string) string) string {
	var parts []string
	for _, part := range []struct{ key, value string }{{"路径：", f.Path}, {"起始：", f.Since}, {"结束：", f.Until}} {
		if part.value != "" {
			parts = append(parts, text(part.key)+part.value)
		}
	}
	return strings.Join(parts, " · ")
}

type Query struct {
	Filters                        []HistoryFilter
	Order                          string
	Tips                           []string
	Exact                          []string
	Skip, Limit                    int
	Text, Kind, Path, Since, Until string
	Follow                         bool
	Regexp                         bool
}

// LimitLists omits whole lists outside the caller's budget. The retained
// slices still belong to the original query.
func (q Query) LimitLists(filters, ids int) (Query, bool) {
	complete := true
	if len(q.Filters) > filters {
		q.Filters = nil
		complete = false
	}
	if len(q.Exact) > ids {
		q.Exact = nil
		complete = false
	}
	if len(q.Tips) > ids {
		q.Tips = nil
		complete = false
	}
	return q, complete
}

// Clone detaches every variable-length part without changing paging or
// turning a nil exact-match set into an explicitly empty one.
func (q Query) Clone() Query {
	q.Tips, q.Exact, q.Filters = slices.Clone(q.Tips), slices.Clone(q.Exact), slices.Clone(q.Filters)
	return q
}

// Whole is a copy of its own that starts at the first result and has no limit.
func (q Query) Whole() Query {
	q = q.Clone()
	q.Skip, q.Limit = 0, 0
	return q
}

func (r *Repo) History(ctx context.Context, q Query) ([]Commit, error) {
	ctx = r.Context(ctx)
	if indexedSearch(q) || r.needsHistoryDateFallback(ctx, q) {
		index, err := r.HistoryIndex(ctx, q)
		if err != nil {
			return nil, err
		}
		limit := q.Limit
		if limit <= 0 || limit > 1000 {
			limit = 200
		}
		cs, _, err := index.Read(ctx, q.Skip, limit)
		return cs, err
	}
	if len(q.Tips) == 0 {
		return nil, nil
	}
	if q.Limit <= 0 || q.Limit > 1000 {
		q.Limit = 200
	}
	args, e := historyArgs(q, historyRecordFormat, true)
	if e != nil {
		return nil, e
	}
	b, e := run(ctx, r.Path, MaxOutput, args...)
	if e != nil {
		return nil, e
	}
	cs, err := parseCommits(b)
	for i := range cs {
		cs[i].Shallow = r.shallowIDs[cs[i].OID]
	}
	return cs, err
}

// HistoryPosition locates an OID in precisely the same filtered traversal.
// Only IDs are read, so jumping does not load full commit messages for the repo.
func (r *Repo) HistoryPosition(ctx context.Context, q Query, id string) (int, error) {
	ctx = r.Context(ctx)
	if !validOID(id) {
		return -1, errors.New("定位需要完整提交 ID")
	}
	if indexedSearch(q) || r.needsHistoryDateFallback(ctx, q) {
		index, err := r.HistoryIndex(ctx, q)
		if err != nil {
			return -1, err
		}
		return index.Position(id), nil
	}
	if !validOID(id) {
		return -1, errors.New("定位需要完整提交 ID")
	}
	if len(q.Tips) == 0 {
		return -1, nil
	}
	args, e := historyArgs(q, "%H", false)
	if e != nil {
		return -1, e
	}
	b, e := run(ctx, r.Path, MaxOutput, args...)
	if e != nil {
		return -1, e
	}
	for i, part := range bytes.Split(b, []byte{0}) {
		if strings.TrimSpace(string(part)) == id {
			return i, nil
		}
	}
	return -1, nil
}
func historyArgs(q Query, format string, paged bool) ([]string, error) {
	if q.Order == "" {
		q.Order = historyorder.Default
	}
	order, ok := historyorder.Lookup(q.Order)
	if !ok {
		return nil, errors.New("未知历史排序")
	}
	args := []string{"log", order.Argument, "--no-show-signature", "-z", "--format=" + format}
	if paged {
		args = append(args, fmt.Sprintf("--max-count=%d", q.Limit), fmt.Sprintf("--skip=%d", max(0, q.Skip)))
	}
	if q.Text != "" {
		mode := "--fixed-strings"
		if q.Regexp {
			mode = "--extended-regexp"
		}
		switch q.Kind {
		case "提交":
			return nil, errors.New("组合提交搜索必须通过历史索引")
		case "作者":
			args = append(args, mode, "--regexp-ignore-case", "--author="+q.Text)
		case "提交者":
			args = append(args, mode, "--regexp-ignore-case", "--committer="+q.Text)
		case "代码变更":
			args = append(args, "-S"+q.Text, "--no-ext-diff", "--no-textconv")
			if q.Regexp {
				args = append(args, "--pickaxe-regex")
			}
		default:
			args = append(args, mode, "--regexp-ignore-case", "--grep="+q.Text)
		}
	}
	if q.Since != "" {
		// A child can have an earlier timestamp than its parent. Filter
		// the entire traversal instead of pruning ancestors at the first cutoff.
		args = append(args, "--since-as-filter="+q.Since)
	}
	if q.Until != "" {
		args = append(args, "--until="+q.Until)
	}
	if q.Follow && q.Path != "" {
		args = append(args, "--follow")
	}
	for _, tip := range q.Tips {
		if !validOID(tip) {
			return nil, errors.New("历史范围必须是已解析的提交 ID")
		}
		args = append(args, tip)
	}
	args = append(args, "--")
	if q.Path != "" {
		if e := validPath(q.Path); e != nil {
			return nil, e
		}
		args = append(args, q.Path)
	}
	return args, nil
}
func (r *Repo) Commit(ctx context.Context, rev string) (Commit, error) {
	ctx = r.Context(ctx)
	id, e := r.Resolve(ctx, rev)
	if e != nil {
		return Commit{}, e
	}
	cs, e := r.History(ctx, Query{Tips: []string{id}, Limit: 1})
	if e != nil {
		return Commit{}, e
	}
	if len(cs) == 0 {
		return Commit{}, errors.New("提交不存在")
	}
	return cs[0], nil
}

// CommitObjects reads metadata for already resolved commit IDs in a single batch.
func (r *Repo) CommitObjects(ctx context.Context, ids []string) ([]Commit, error) {
	for _, id := range ids {
		if !validOID(id) {
			return nil, errors.New("提交 ID 格式错误")
		}
	}
	commits, err := readHistoryObjects(r.Context(ctx), r.Path, ids)
	for i := range commits {
		commits[i].Shallow = r.shallowIDs[commits[i].OID]
	}
	return commits, err
}

// RemoteURLs lists configured fetch addresses, origin first. They may contain
// credentials, so callers must not show or log them.
func (r *Repo) RemoteURLs(ctx context.Context) []string {
	b, err := run(r.Context(ctx), r.Path, 64<<10, "config", "--includes", "--null", "--get-regexp", `^remote\..*\.url$`)
	if err != nil {
		return nil
	}
	var urls []string
	for item := range strings.SplitSeq(string(b), "\x00") {
		key, value, ok := strings.Cut(item, "\n")
		if !ok || value == "" {
			continue
		}
		if key == "remote.origin.url" {
			urls = slices.Insert(urls, 0, value)
		} else {
			urls = append(urls, value)
		}
	}
	return urls
}

// Zero rejects the byte. Canonical lowercase hex digits use their value
// plus one, so validation and decoding can use the same alphabet.
var lowerHexDigit = [256]byte{
	'0': 1, '1': 2, '2': 3, '3': 4, '4': 5, '5': 6, '6': 7, '7': 8, '8': 9, '9': 10,
	'a': 11, 'b': 12, 'c': 13, 'd': 14, 'e': 15, 'f': 16,
}

func validOID[T string | []byte](s T) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := range len(s) {
		if lowerHexDigit[s[i]] == 0 {
			return false
		}
	}
	return true
}
func validPath(p string) error {
	if p == "" || strings.ContainsRune(p, 0) || path.IsAbs(p) || p == ".." || strings.HasPrefix(path.Clean(p), "../") {
		return errors.New("非法仓库相对路径")
	}
	return nil
}

type File struct {
	Path, OldPath, Status, OID, Mode string
	Size                             int64
	Stats                            *LineStats
}

func (r *Repo) Tree(ctx context.Context, rev string) ([]File, error) {
	ctx = r.Context(ctx)
	if !validOID(rev) {
		return nil, errors.New("无效版本")
	}
	b, e := run(ctx, r.Path, MaxOutput, "ls-tree", "-r", "-l", "-z", rev)
	if e != nil {
		return nil, e
	}
	return parseTree(b, "")
}

func parseTree(b []byte, prefix string) ([]File, error) {
	b = bytes.Trim(b, "\x00")
	if len(b) == 0 {
		return nil, nil
	}

	// A real record contains at least a 40-byte object name. Bound
	// the reservation even for malformed output with repeated delimiters.
	capacity := min(bytes.Count(b, []byte{0})+1, len(b)/40)
	out := make([]File, 0, capacity)
	var mode string
	for row := range bytes.SplitSeq(b, []byte{0}) {
		if len(row) == 0 {
			continue
		}
		meta, p, ok := bytes.Cut(row, []byte{'\t'})
		if !ok {
			return nil, errors.New("文件树格式错误")
		}
		var fields [4][]byte
		n := 0
		for field := range bytes.FieldsSeq(meta) {
			if n == len(fields) {
				return nil, errors.New("文件树字段错误")
			}
			fields[n] = field
			n++
		}
		if n != len(fields) {
			return nil, errors.New("文件树字段错误")
		}
		size, _ := strconv.ParseInt(string(fields[3]), 10, 64)
		status := ""
		if string(fields[1]) == "commit" {
			status = "submodule"
		}
		// Consecutive entries usually have the same mode. Detach all
		// retained strings from the command output before it is released.
		if string(fields[0]) != mode {
			mode = string(fields[0])
		}
		out = append(out, File{Path: prefix + string(p), OID: string(fields[2]), Mode: mode, Size: size, Status: status})
	}
	return out, nil
}

// Comparison endpoints are immutable commit/tree IDs; Scope addresses a worktree.
type Comparison struct {
	Old, New, Scope string
	IgnoreSpace     bool
}

func (r *Repo) diffArgs(c Comparison) ([]string, error) {
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--find-renames", "--ignore-submodules=none"}
	if c.IgnoreSpace {
		args = append(args, "--ignore-all-space")
	}
	switch c.Scope {
	case "staged":
		args = append(args, "--cached", r.WorkingBase())
	case "unstaged":
	case "all":
		args = append(args, r.WorkingBase())
	case "":
		if !validOID(c.Old) || !validOID(c.New) {
			return nil, errors.New("比较需要两个有效版本")
		}
		args = append(args, c.Old, c.New)
	default:
		return nil, errors.New("未知比较范围")
	}
	return args, nil
}
func (r *Repo) Changes(ctx context.Context, c Comparison) ([]File, error) {
	// Fixed endpoints share Git's rename detection and diff walk across transports.
	if c.Scope == "" {
		args, err := r.diffArgs(c)
		if err != nil {
			return nil, err
		}
		data, err := run(r.Context(ctx), r.Path, MaxOutput, append(args, "--raw", "--numstat", "-z", "--")...)
		if err == nil {
			return parseRawChanges(data)
		}
		if !errors.Is(err, ErrLimit) {
			return nil, err
		}
		// Preserve the independent output limits for exceptionally large comparisons.
	}
	out, err := r.ChangedPaths(ctx, c)
	if err != nil {
		return nil, err
	}
	stats, err := r.ChangeLineStats(ctx, c)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Stats = stats[out[i].Path]
	}
	return out, nil
}

// With -z, raw metadata and its one or two paths come first, followed by
// numstat records. Consume paths by arity so punctuation in names is literal.
func parseRawChanges(data []byte) ([]File, error) {
	var out []File
	for len(data) > 0 && data[0] == ':' {
		f, _, rest, err := takeRawChange(data)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
		data = rest
	}
	stats, err := parseLineStats(data)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Stats = stats[out[i].Path]
	}
	return out, nil
}

// takeRawChange consumes Git's one- or two-path record without interpreting
// its header's mode and object fields. Ordinary diffs may abbreviate the IDs.
func takeRawChange(data []byte) (File, []byte, []byte, error) {
	header, rest, ok := bytes.Cut(data, []byte{0})
	if !ok {
		return File{}, nil, nil, errors.New("变更元数据不完整")
	}
	last := bytes.LastIndexByte(header, ' ')
	if last < 0 || last+1 == len(header) {
		return File{}, nil, nil, errors.New("变更状态不完整")
	}
	status := string(header[last+1:])
	old, rest, ok := bytes.Cut(rest, []byte{0})
	if !ok || len(old) == 0 {
		return File{}, nil, nil, errors.New("变更路径不完整")
	}
	path := old
	if status[0] == 'R' || status[0] == 'C' {
		path, rest, ok = bytes.Cut(rest, []byte{0})
		if !ok || len(path) == 0 {
			return File{}, nil, nil, errors.New("重命名数据不完整")
		}
	}

	return File{Path: string(path), OldPath: string(old), Status: status}, header, rest, nil
}

// ChangedPaths returns change status and rename aliases without computing line counts.
func (r *Repo) ChangedPaths(ctx context.Context, c Comparison) ([]File, error) {
	return r.changedPaths(ctx, c, nil, nil)
}

func (r *Repo) changedPaths(ctx context.Context, c Comparison, options, paths []string) ([]File, error) {
	args, err := r.diffArgs(c)
	if err != nil {
		return nil, err
	}
	args = append(args, options...)
	args = append(args, "--name-status", "-z", "--")
	b, err := run(r.Context(ctx), r.Path, MaxOutput, append(args, paths...)...)
	if err != nil {
		return nil, err
	}
	f := bytes.Split(b, []byte{0})
	var out []File
	for i := 0; i < len(f) && len(f[i]) > 0; {
		status := string(f[i])
		i++
		if i >= len(f) {
			return nil, errors.New("变更数据不完整")
		}
		a := string(f[i])
		i++
		p := a
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			if i >= len(f) {
				return nil, errors.New("重命名数据不完整")
			}
			p = string(f[i])
			i++
		}
		out = append(out, File{Path: p, OldPath: a, Status: status})
	}
	return out, nil
}
func (r *Repo) Patch(ctx context.Context, c Comparison, f File) ([]byte, error) {
	ctx = r.Context(ctx)
	return r.PatchContext(ctx, c, f, false)
}
func (r *Repo) PatchContext(ctx context.Context, c Comparison, f File, full bool) ([]byte, error) {
	return r.PatchContextWithin(ctx, c, f, full, MaxOutput)
}

func (r *Repo) PatchContextWithin(ctx context.Context, c Comparison, f File, full bool, maxBytes int) ([]byte, error) {
	ctx = r.Context(ctx)
	args, e := r.diffArgs(c)
	if e != nil {
		return nil, e
	}
	if e = validPath(f.Path); e != nil {
		return nil, e
	}
	contextLines := "--unified=3"
	if full {
		contextLines = "--unified=2147483647"
	}
	args = append(args, "--patch", contextLines, "--submodule=short")
	if f.Status == "T" {
		// The two type-change records must identify the same repository path
		// even in repositories using mnemonic diff prefixes.
		args = append(args, "--src-prefix=a/", "--dst-prefix=b/")
	}
	paths := []string{f.Path}
	if f.OldPath != "" && f.OldPath != f.Path {
		if e = validPath(f.OldPath); e != nil {
			return nil, e
		}
		if strings.HasPrefix(f.Path, f.OldPath+"/") || strings.HasPrefix(f.OldPath, f.Path+"/") {
			return r.nestedRenamePatch(ctx, args, f, maxBytes)
		}
		paths = append(paths, f.OldPath)
	}
	// Even a literal Git pathspec descends into the tree on the other
	// side of a file/directory replacement. Exclude descendants before
	// rename detection and output limits. A literal exclusion ending in
	// '/' would also drop the gitlink itself. Match only descendants with
	// a fixed /** suffix and quote every wildcard in the repository path.
	args = append([]string{"--no-literal-pathspecs"}, args...)
	args = append(args, "--")
	for _, name := range paths {
		args = append(args, ":(top,literal)"+name, ":(top,exclude,glob)"+escapePathGlob.Replace(name)+"/**")
	}
	result := runQuery(ctx, gitQuery{Dir: r.Path, Args: args, Limit: maxBytes, Operation: "diff"})
	return result.Output, result.Err
}

var escapePathGlob = strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`, "]", `\]`)

// A rename such as a -> a/b needs both the parent and its child. Only
// one file exists on the parent side, so at most one rename can match.
// Check both raw paths in case a competing child wins rename detection.
func (r *Repo) nestedRenamePatch(ctx context.Context, args []string, f File, limit int) ([]byte, error) {
	args = append(args, "--diff-filter=R", "--raw", "-z", "--", f.Path, f.OldPath)
	data, err := run(ctx, r.Path, limit, args...)
	if err != nil {
		return nil, err
	}
	got, _, rest, err := takeRawChange(data)
	if err != nil || got.Path != f.Path || got.OldPath != f.OldPath || len(rest) < 2 || rest[0] != 0 {
		return nil, errors.New("重命名路径与所选变更不一致")
	}
	return rest[1:], nil
}
func (r *Repo) Blob(ctx context.Context, rev, p string, limit int) ([]byte, error) {
	return r.BlobWithSizeHint(ctx, rev, p, limit, -1)
}

// BlobWithSizeHint reuses a size already inspected in the same read task. The
// hint only avoids a duplicate metadata request: content still has the runner's
// byte limit, even if INDEX changed or the hint is stale. A negative hint asks
// for the normal preflight. WORKTREE always uses its bounded file adapter.
func (r *Repo) BlobWithSizeHint(ctx context.Context, rev, p string, limit int, sizeHint int64) ([]byte, error) {
	ctx = r.Context(ctx)
	if e := validPath(p); e != nil {
		return nil, e
	}
	if rev == "WORKTREE" {
		return r.WorkingFileContext(ctx, p, limit)
	}
	spec, e := blobSpec(rev, p)
	if e != nil {
		return nil, e
	}
	if sizeHint < 0 {
		size, err := run(ctx, r.Path, 4096, "cat-file", "-s", spec)
		if err != nil {
			return nil, err
		}
		sizeHint, _ = strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64)
	}
	if sizeHint > int64(limit) {
		return nil, fmt.Errorf("%w（%.1f MiB）", ErrLimit, float64(sizeHint)/(1<<20))
	}
	return run(ctx, r.Path, limit, "cat-file", "blob", spec)
}
func (r *Repo) WorkingFile(p string, limit int) ([]byte, error) {
	return r.WorkingFileContext(context.Background(), p, limit)
}
func (r *Repo) WorkingFileContext(ctx context.Context, p string, limit int) ([]byte, error) {
	ctx = r.Context(ctx)
	root, err := r.fileRoot(ctx, worktreeRoot)
	if err != nil {
		return nil, err
	}
	return root.read(ctx, p, limit)
}
func (r *Repo) Untracked(ctx context.Context) ([]File, error) {
	ctx = r.Context(ctx)
	b, e := run(ctx, r.Path, MaxOutput, "ls-files", "--others", "--exclude-standard", "-z")
	if e != nil {
		return nil, e
	}
	var out []File
	for _, p := range bytes.Split(b, []byte{0}) {
		if len(p) > 0 {
			out = append(out, File{Path: string(p), Status: "?"})
		}
	}
	return out, nil
}
func (r *Repo) Conflicts(ctx context.Context) ([]File, error) {
	ctx = r.Context(ctx)
	b, e := run(ctx, r.Path, MaxOutput, "diff", "--name-only", "--diff-filter=U", "-z", "--no-ext-diff", "--no-textconv", "--")
	if e != nil {
		return nil, e
	}
	var out []File
	for _, p := range bytes.Split(b, []byte{0}) {
		if len(p) > 0 {
			out = append(out, File{Path: string(p), Status: "U"})
		}
	}
	return out, nil
}

type BlameLine struct {
	OID, Author, Text                string
	Email, Committer, CommitterEmail string
	Time, CommitTime                 int64
	Line, Original                   int
}

func (r *Repo) Blame(ctx context.Context, rev, p string) ([]BlameLine, error) {
	ctx = r.Context(ctx)
	if !validOID(rev) {
		return nil, errors.New("blame 需要已提交的版本")
	}
	if e := validPath(p); e != nil {
		return nil, e
	}
	b, e := run(ctx, r.Path, MaxOutput, "blame", "--line-porcelain", rev, "--", p)
	if e != nil {
		return nil, e
	}
	var out []BlameLine
	var cur BlameLine
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "\t") {
			cur.Text = line[1:]
			out = append(out, cur)
			continue
		}
		f := strings.Fields(line)
		if len(f) >= 3 && validOID(f[0]) {
			cur = BlameLine{OID: f[0]}
			cur.Original, _ = strconv.Atoi(f[1])
			cur.Line, _ = strconv.Atoi(f[2])
		} else if strings.HasPrefix(line, "author ") {
			cur.Author = line[7:]
		} else if strings.HasPrefix(line, "author-mail ") {
			cur.Email = strings.Trim(line[12:], "<>")
		} else if strings.HasPrefix(line, "author-time ") {
			cur.Time, _ = strconv.ParseInt(line[12:], 10, 64)
		} else if strings.HasPrefix(line, "committer ") {
			cur.Committer = line[10:]
		} else if strings.HasPrefix(line, "committer-mail ") {
			cur.CommitterEmail = strings.Trim(line[15:], "<>")
		} else if strings.HasPrefix(line, "committer-time ") {
			cur.CommitTime, _ = strconv.ParseInt(line[15:], 10, 64)
		}
	}
	return out, nil
}

type MatchRange struct{ Start, End int } // byte offsets in a matching line

type Match struct {
	Ranges     []MatchRange
	Path, Text string
	Line       int
}

type SearchOptions struct{ Regexp, WithRanges bool }

func (r *Repo) Grep(ctx context.Context, rev, text string, options ...SearchOptions) ([]Match, error) {
	ctx = r.Context(ctx)
	if text == "" {
		return nil, nil
	}
	if rev != "WORKTREE" && !validOID(rev) {
		return nil, errors.New("搜索需要一个明确版本")
	}
	args := []string{"grep", "-n", "-z", "--color=never", "-I", "--no-textconv"}
	if len(options) > 0 && options[0].Regexp {
		args = append(args, "-E", "-i")
	} else {
		args = append(args, "-F")
	}
	args = append(args, "-e", text)
	if rev != "WORKTREE" {
		args = append(args, rev)
	}
	args = append(args, "--")
	b, e := run(ctx, r.Path, MaxOutput, args...)
	if e != nil {
		if !errors.Is(e, ErrObjectUnavailable) && isExitStatus(e, 1) {
			return nil, nil
		}
		return nil, e
	}
	var out []Match
	for len(b) > 0 {
		p, rest, ok := bytes.Cut(b, []byte{0})
		if !ok {
			break
		}
		n, rest, ok := bytes.Cut(rest, []byte{0})
		if !ok {
			break
		}
		line, rest, _ := bytes.Cut(rest, []byte{'\n'})
		b = rest
		name := string(p)
		if rev != "WORKTREE" {
			name = strings.TrimPrefix(name, rev+":")
		}
		num, _ := strconv.Atoi(string(n))
		out = append(out, Match{Path: name, Text: string(line), Line: num})
	}
	if len(options) > 0 && options[0].WithRanges && len(out) > 0 {
		if err := r.grepRanges(ctx, rev, text, options[0], out); err != nil && !errors.Is(err, ErrLimit) {
			return nil, err
		}
	}
	return out, nil
}

// PathAt follows rename records after at, mapping a path at tip back to at.
// This has Git --follow's single-file heuristic semantics, not copy identity.
func (r *Repo) PathAt(ctx context.Context, tip, at, path string) (string, error) {
	ctx = r.Context(ctx)
	if !validOID(tip) || !validOID(at) {
		return "", errors.New("跟随重命名需要固定版本")
	}
	if e := validPath(path); e != nil {
		return "", e
	}
	if tip == at {
		return path, nil
	}
	b, e := run(ctx, r.Path, MaxOutput, "log", "--follow", "--format=", "--name-status", "-z", "--no-ext-diff", "--no-textconv", tip, "^"+at, "--", path)
	if e != nil {
		return "", e
	}
	fields := bytes.Split(b, []byte{0})
	for i := 0; i < len(fields); {
		status := strings.TrimSpace(string(fields[i]))
		i++
		if status == "" {
			continue
		}
		if i >= len(fields) {
			return "", errors.New("路径追踪数据不完整")
		}
		old := string(fields[i])
		i++
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			if i >= len(fields) {
				return "", errors.New("重命名路径缺失")
			}
			nw := string(fields[i])
			i++
			if nw == path {
				path = old
			}
		}
	}
	return path, nil
}

// StashComparisons describes saved snapshots without applying the stash.
func (r *Repo) StashComparisons(ctx context.Context, target string) (Commit, []Comparison, error) {
	ctx = r.Context(ctx)
	c, err := r.Commit(ctx, target)
	if err != nil {
		return c, nil, err
	}
	if len(c.Parents) < 2 {
		return c, nil, errors.New("该对象不是包含 index 快照的 stash")
	}
	pairs := []Comparison{{Old: c.Parents[0], New: c.OID}, {Old: c.Parents[0], New: c.Parents[1]}, {Old: c.Parents[1], New: c.OID}}
	if len(c.Parents) > 2 {
		pairs = append(pairs, Comparison{Old: r.EmptyTree, New: c.Parents[2]})
	}
	return c, pairs, nil
}

// HistoryReferences returns reference names whose peeled commit occurs in the
// entire filtered traversal. Pagination deliberately does not affect membership.
func (r *Repo) HistoryReferences(ctx context.Context, q Query, refs []Ref) (map[string]bool, error) {
	ctx = r.Context(ctx)
	if indexedSearch(q) || r.needsHistoryDateFallback(ctx, q) {
		index, err := r.HistoryIndex(ctx, q)
		if err != nil {
			return nil, err
		}
		ids := make(map[string]bool, len(index.ids))
		for _, id := range index.ids {
			ids[id] = true
		}
		visible := map[string]bool{}
		for _, ref := range refs {
			if ids[ref.OID] {
				visible[ref.Name] = true
			}
		}
		return visible, nil
	}
	visible := map[string]bool{}
	if len(q.Tips) == 0 {
		return visible, nil
	}
	args, err := historyArgs(q, "%H", false)
	if err != nil {
		return nil, err
	}
	b, err := run(ctx, r.Path, MaxOutput, args...)
	if err != nil {
		return nil, err
	}
	wanted := map[string][]string{}
	for _, ref := range refs {
		wanted[ref.OID] = append(wanted[ref.OID], ref.Name)
	}
	for _, id := range bytes.Split(b, []byte{0}) {
		for _, name := range wanted[strings.TrimSpace(string(id))] {
			visible[name] = true
		}
	}
	return visible, nil
}

// LineStats is unavailable when nil; binary changes have no text-line count.
type LineStats struct {
	Added, Deleted int
	Binary         bool
}

func (r *Repo) ChangeLineStats(ctx context.Context, c Comparison) (map[string]*LineStats, error) {
	ctx = r.Context(ctx)
	args, err := r.diffArgs(c)
	if err != nil {
		return nil, err
	}
	args = append(args, "--numstat", "-z", "--")
	data, err := run(ctx, r.Path, MaxOutput, args...)
	if err != nil {
		return nil, err
	}
	return parseLineStats(data)
}
func parseLineStats(data []byte) (map[string]*LineStats, error) {
	out := map[string]*LineStats{}
	fields := bytes.Split(data, []byte{0})
	for i := 0; i < len(fields) && len(fields[i]) > 0; i++ {
		parts := bytes.SplitN(fields[i], []byte{'\t'}, 3)
		if len(parts) != 3 {
			return nil, errors.New("文件行数数据格式错误")
		}
		path := string(parts[2])
		if path == "" {
			if i+2 >= len(fields) || len(fields[i+1]) == 0 || len(fields[i+2]) == 0 {
				return nil, errors.New("重命名行数数据不完整")
			}
			i += 2
			path = string(fields[i])
		}
		stats := &LineStats{}
		if string(parts[0]) == "-" && string(parts[1]) == "-" {
			stats.Binary = true
		} else {
			var err error
			stats.Added, err = strconv.Atoi(string(parts[0]))
			if err != nil || stats.Added < 0 {
				return nil, errors.New("新增行数无效")
			}
			stats.Deleted, err = strconv.Atoi(string(parts[1]))
			if err != nil || stats.Deleted < 0 {
				return nil, errors.New("删除行数无效")
			}
		}
		out[path] = stats
	}
	return out, nil
}
