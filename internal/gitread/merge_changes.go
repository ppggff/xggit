package gitread

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"sync"
)

// MergeChanges is session-local. It keeps at most two validated large file lists,
// each within 4 MiB. Readers never receive the cache's mutable stats pointers.
type MergeChanges struct {
	blobs   *mergeBlobSizes
	mu      sync.Mutex
	entries []mergeChangeEntry
}
type mergeChangeEntry struct {
	repo       *Repo
	comparison Comparison
	config     string
	stamp      [32]byte
	files      []File
}

// PendingMerge seals the file identities and Git inputs for one comparison.
// Its reads share the lifetime of the selection that requested them.
type PendingMerge struct {
	releaseStats  func()
	blobs         *mergeBlobSizes
	cache         *MergeChanges
	selection     context.Context
	repo          *Repo
	comparison    Comparison
	configuration string
	firstOnly     bool
	tree          [32]byte
	names, counts *mergeFileRead
	paths         []File
	stamp         [32]byte
}

func copyChangeList(files []File) []File {
	out := slices.Clone(files)
	counts := make([]LineStats, len(out))
	for i := range out {
		if out[i].Stats != nil {
			counts[i] = *out[i].Stats
			out[i].Stats = &counts[i]
		}
	}
	return out
}
func (m *MergeChanges) First(ctx, selection context.Context, r *Repo, c Comparison) ([]File, *PendingMerge, error) {
	if r == nil {
		return nil, nil, errors.New("缺少合并来源")
	}
	if r.Endpoint.Host != "" || c.Scope != "" || !validOID(c.Old) || !validOID(c.New) {
		f, err := r.Changes(ctx, c)
		return f, nil, err
	}
	if files, ok := m.Cached(ctx, r, c); ok {
		return files, nil, ctx.Err()
	}
	raw, err := r.rawMergeTree(ctx, c)
	var plain []File
	if err == nil {
		plain, err = parseRawChanges(raw)
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	needsRenames := err != nil || mergeNeedsRenames(plain)
	files := plain
	var prepared *PendingMerge
	if needsRenames && len(plain) >= 1024 && mergeListFits(plain) {
		var firstOK bool
		prepared, firstOK = r.prepareMerge(ctx, selection, c, raw, plain)
		if firstOK {
			prepared.cache = m
			return []File{plain[0]}, prepared, nil
		}
	}
	if prepared != nil {
		files, err = prepared.names.wait(ctx)
	} else if needsRenames {
		files, err = r.ChangedPaths(ctx, c)
	}
	if err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		return files, nil, ctx.Err()
	}
	if len(files) >= 256 {
		if mergeListFits(files) {
			if stamp, ok := r.changeStamp(ctx, c, files); ok {
				return files, &PendingMerge{selection: selection, repo: r, comparison: c, configuration: BindingFromContext(r.Context(ctx)).Info().ConfigurationID, paths: slices.Clone(files), stamp: stamp}, nil
			}
		}
		// If Git cannot validate a staged comparison, finish the normal single read.
		all, err := r.Changes(ctx, c)
		return all, nil, err
	}
	stats, err := r.ChangeLineStats(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	for i := range files {
		files[i].Stats = stats[files[i].Path]
	}
	return files, nil, nil
}

// Seal mutable Git inputs before starting the authoritative comparison. The
// independent first-file check decides how much the initial frame may show.
func (r *Repo) prepareMerge(ctx, selection context.Context, c Comparison, raw []byte, plain []File) (*PendingMerge, bool) {
	sources, possible := firstMergeSources(plain)
	if !possible {
		return nil, false
	}
	confirmed := make(chan bool, 1)
	go func() { confirmed <- r.unpairedFirst(ctx, c, plain[0], sources) }()
	tree := sha256.Sum256(raw)
	stamp, ok := r.mergeSourceStamp(ctx, c, plain, &tree)
	if !ok || ctx.Err() != nil {
		<-confirmed
		return nil, false
	}
	pending := &PendingMerge{
		selection: selection, repo: r, comparison: c, configuration: BindingFromContext(r.Context(ctx)).Info().ConfigurationID,
		paths: plain, stamp: stamp, tree: tree, firstOnly: true,
	}
	pending.names = startMergeFileRead(ctx, selection, func(work context.Context) ([]File, error) {
		return r.checkedMergePaths(work, c, raw)
	})
	return pending, <-confirmed
}

// Cached is usable by other reads of the same fixed merge, including the
// detail opened by a history search. A miss leaves their normal read policy intact.
func (m *MergeChanges) Cached(ctx context.Context, r *Repo, c Comparison) ([]File, bool) {
	config := BindingFromContext(r.Context(ctx)).Info().ConfigurationID
	m.mu.Lock()
	var hit mergeChangeEntry
	for _, e := range m.entries {
		if e.repo == r && e.comparison == c && e.config == config {
			hit = e
			break
		}
	}
	m.mu.Unlock()
	if hit.files != nil {
		stamp, ok := r.changeStamp(ctx, c, hit.files)
		if ok && stamp == hit.stamp {
			return copyChangeList(hit.files), true
		}
	}
	return nil, false
}
func (p *PendingMerge) NeedsPaths() bool { return p != nil && p.firstOnly }

// Expand verifies the displayed file against Git's complete rename-aware order.
// The original source stamp remains attached until statistics are installed.
func (p *PendingMerge) Expand(ctx context.Context, r *Repo, c Comparison) (_ []File, _ *PendingMerge, err error) {
	if !p.NeedsPaths() || !p.matches(ctx, r, c) {
		return nil, nil, errors.New("合并文件清单与原读取不匹配")
	}
	if err := p.selection.Err(); err != nil {
		return nil, nil, err
	}
	// The raw list already fixes both endpoints of every ordinary path.
	// Let a single worker count during rename detection. Neither validation
	// nor publication of the canonical list waits for these provisional rows.
	plain := p.paths
	namesReady := make(chan struct{})
	release := make(chan struct{})
	counts := startMergeFileRead(ctx, p.selection, func(work context.Context) ([]File, error) {
		rows, _ := r.countMergePaths(work, c, plain, earlyStatPrefix(plain), namesReady, release)
		return rows, work.Err()
	})
	defer func() {
		if err != nil {
			counts.stop()
		}
	}()
	files, err := p.names.wait(ctx)
	if err != nil {
		return nil, nil, err
	}
	if len(files) == 0 || !sameChange(files[0], p.paths[0]) || !mergeListFits(files) {
		return nil, nil, errors.New("合并文件范围已变化，请刷新详情")
	}
	close(namesReady)
	stamp, ok := r.mergeSourceStamp(ctx, c, files, &p.tree)
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := p.selection.Err(); err != nil {
		return nil, nil, err
	}
	if !ok || stamp != p.stamp {
		return nil, nil, errors.New("合并文件清单来源已变化，请刷新详情")
	}
	next := *p
	next.cache = nil
	if p.cache != nil && p.selection.Done() != nil {
		next.blobs = startMergeBlobSizes(ctx, p.selection, r, c, p.configuration, files[0].Path)
		p.cache.mu.Lock()
		p.cache.blobs = next.blobs
		p.cache.mu.Unlock()
	}
	next.firstOnly, next.paths, next.names, next.counts = false, slices.Clone(files), nil, counts
	next.releaseStats = sync.OnceFunc(func() { close(release) })
	return files, &next, nil
}

func (p *PendingMerge) matches(ctx context.Context, r *Repo, c Comparison) bool {
	return p != nil && r != nil && p.repo == r && p.comparison == c && p.configuration == BindingFromContext(r.Context(ctx)).Info().ConfigurationID
}

func (m *MergeChanges) Complete(ctx context.Context, r *Repo, c Comparison, pending *PendingMerge) ([]File, error) {
	if !pending.matches(ctx, r, c) || pending.NeedsPaths() {
		return nil, errors.New("合并统计与原读取不匹配")
	}
	if pending.blobs != nil {
		defer pending.blobs.read.stop()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := pending.selection.Err(); err != nil {
		return nil, err
	}
	var files []File
	var ok bool
	if pending.counts != nil {
		// Count the actual rename pairs while the first two ordinary workers
		// continue. Open the other slots after this short, independent read.
		renames, accepted := r.mergeRenameCounts(ctx, c, pending.paths)
		pending.releaseStats()
		if accepted {
			plain, err := pending.counts.wait(ctx)
			if err != nil {
				return nil, err
			}
			files, ok = confirmMergeCounts(pending.paths, plain, renames)
		} else {
			pending.counts.stop()
		}
	}
	if !ok {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := pending.selection.Err(); err != nil {
			return nil, err
		}
		files, ok = r.mergeStatistics(ctx, c, pending.paths)
	}
	if !ok {
		var err error
		files, err = r.Changes(ctx, c)
		if err != nil {
			return nil, err
		}
	}
	if !slices.EqualFunc(files, pending.paths, sameChange) {
		return nil, errors.New("合并文件范围已变化，请刷新详情")
	}
	stamp, ok := r.changeStamp(ctx, c, pending.paths)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := pending.selection.Err(); err != nil {
		return nil, err
	}
	if !ok || stamp != pending.stamp {
		return nil, errors.New("合并统计来源已变化，请刷新详情")
	}
	entry := mergeChangeEntry{repo: r, comparison: c, config: pending.configuration, stamp: stamp, files: copyChangeList(files)}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = slices.DeleteFunc(m.entries, func(old mergeChangeEntry) bool { return old.repo == r && old.comparison == c })
	if len(m.entries) == 2 {
		m.entries = slices.Delete(m.entries, 0, 1)
	}
	m.entries = append(m.entries, entry)
	return files, nil
}

func sameChange(a, b File) bool {
	return a.Path == b.Path && a.OldPath == b.OldPath && a.Status == b.Status
}

// The raw tree difference verifies fixed objects and ordering without doing
// rename detection. Git resolves attributes for both names, including deleted
// paths, and reads effective configuration (including includes) on every hit.
func (r *Repo) changeStamp(ctx context.Context, c Comparison, files []File) ([32]byte, bool) {
	return r.mergeSourceStamp(ctx, c, files, nil)
}

func (r *Repo) rawMergeTree(ctx context.Context, c Comparison) ([]byte, error) {
	args, err := r.diffArgs(c)
	if err != nil {
		return nil, err
	}
	return run(r.Context(ctx), r.Path, MaxOutput, append(args, "--no-renames", "--raw", "--no-abbrev", "-z", "--")...)
}

func (r *Repo) mergeSourceStamp(ctx context.Context, c Comparison, files []File, knownTree *[32]byte) ([32]byte, bool) {
	var stamp [32]byte
	ctx = r.Context(ctx)
	// Tree and attribute observations use independent Git commands. Join the
	// worker on every return so all subprocesses remain owned by this read.
	type observation struct {
		digest [32]byte
		valid  bool
	}
	tree := make(chan observation, 1)
	go func() {
		var result observation
		defer func() { tree <- result }()
		if replaced, err := r.HasReplacements(ctx); err != nil || replaced {
			return
		}
		if knownTree != nil {
			result = observation{*knownTree, true}
			return
		}
		raw, err := r.rawMergeTree(ctx, c)
		if err == nil {
			result = observation{sha256.Sum256(raw), true}
		}
	}()
	var cfg []byte
	var configErr error
	configDone := make(chan struct{})
	go func() {
		defer close(configDone)
		cfg, configErr = r.effectiveConfig(ctx)
	}()
	// The raw walk lists both ends separately. The final list joins renames.
	// Query the same byte-sorted path set in both representations.
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Path)
		if f.OldPath != "" && f.OldPath != f.Path {
			names = append(names, f.OldPath)
		}
	}
	slices.Sort(names)
	var input bytes.Buffer
	for _, name := range slices.Compact(names) {
		input.WriteString(name)
		input.WriteByte(0)
	}
	attrs := runQuery(ctx, gitQuery{Dir: r.Path, Operation: "check-attr", Args: []string{"check-attr", "--stdin", "-z", "--all"}, Input: &input, Limit: MaxOutput})
	root := <-tree
	<-configDone
	if configErr != nil || !root.valid || attrs.Err != nil {
		return stamp, false
	}
	// A configured order file is an external, mutable input to rename ordering.
	// Let the ordinary full Git read handle it without staging or cache reuse.
	for entry := range bytes.SplitSeq(cfg, []byte{0}) {
		key, _, _ := bytes.Cut(entry, []byte{'\n'})
		if bytes.EqualFold(key, []byte("diff.orderfile")) {
			return stamp, false
		}
	}
	config := sha256.Sum256(cfg)
	h := sha256.New()
	h.Write(root.digest[:])
	h.Write(config[:])
	h.Write(attrs.Output)
	copy(stamp[:], h.Sum(nil))
	return stamp, true
}
func (r *Repo) effectiveConfigDigest(ctx context.Context) ([32]byte, error) {
	cfg, err := r.effectiveConfig(ctx)
	return sha256.Sum256(cfg), err
}

func (r *Repo) effectiveConfig(ctx context.Context) ([]byte, error) {
	return run(ctx, r.Path, MaxOutput, "config", "--includes", "--null", "--list")
}
