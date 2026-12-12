package gitread

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Fixed identifies two object IDs, excluding worktree and index comparisons.
func (c Comparison) Fixed() bool {
	return c.Scope == "" && validOID(c.Old) && validOID(c.New)
}

// Speculative original-object reads are only supported on the local backend.
func (r *Repo) FixedLocalComparison(c Comparison) bool {
	return r.Endpoint.Host == "" && c.Fixed()
}

const diffBlobInfoFormat = "--batch-check=%(objectmode) %(objecttype) %(objectsize) %(objectname)"

// DiffBlobSizes reads tree mode and both blob sizes in one bounded Git query.
// Missing selected blobs, gitlinks and Git versions without the requested
// batch format fall back to the ordinary per-entry inspection.
func (r *Repo) DiffBlobSizes(ctx context.Context, rev, path, otherRev, otherPath string) (entry File, otherSize int64, ok bool) {
	if !validOID(rev) || !validOID(otherRev) || validPath(path) != nil || validPath(otherPath) != nil {
		return File{}, 0, false
	}
	// Framed stdin must enforce the same SSH path encoding as argv.
	if r.Endpoint.Host != "" && (!utf8.ValidString(path) || !utf8.ValidString(otherPath)) {
		return File{}, 0, false
	}
	first, other := rev+":"+path, otherRev+":"+otherPath
	input := strings.NewReader(first + "\x00" + other + "\x00")
	q := gitQuery{Dir: r.Path, Operation: "cat-file", Args: []string{"cat-file", "-Z", diffBlobInfoFormat}, Input: input, Limit: len(first) + len(other) + 128}
	result := runQuery(r.Context(ctx), q)
	if result.Err != nil {
		return File{}, 0, false
	}
	rows := bytes.Split(result.Output, []byte{0})
	if len(rows) != 3 || len(rows[2]) != 0 {
		return File{}, 0, false
	}
	entry, ok = parseDiffBlobInfo(rows[0])
	if !ok {
		return File{}, 0, false
	}
	if string(rows[1]) == other+" missing" {
		return entry, 0, true
	}
	otherEntry, ok := parseDiffBlobInfo(rows[1])
	return entry, otherEntry.Size, ok
}

func parseDiffBlobInfo(row []byte) (File, bool) {
	fields := strings.Fields(string(row))
	if len(fields) != 4 || !validOID(fields[3]) || fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755" && fields[0] != "120000") {
		return File{}, false
	}
	n, err := strconv.ParseInt(fields[2], 10, 64)
	return File{Mode: fields[0], Size: n, OID: fields[3]}, err == nil && n >= 0
}

// BlobSize inspects metadata only; it never reads the file payload.
func (r *Repo) BlobSize(ctx context.Context, rev, path string) (int64, error) {
	ctx = r.Context(ctx)
	if err := validPath(path); err != nil {
		return 0, err
	}
	if rev == "WORKTREE" {
		root, err := r.fileRoot(ctx, worktreeRoot)
		if err != nil {
			return 0, err
		}
		return root.size(ctx, path)
	}
	spec, err := blobSpec(rev, path)
	if err != nil {
		return 0, err
	}
	raw, err := run(ctx, r.Path, 4096, "cat-file", "-s", spec)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || n < 0 {
		return 0, errors.New("无效文件大小")
	}
	return n, nil
}
func blobSpec(rev, path string) (string, error) {
	if rev == "INDEX" {
		// Spell out stage zero so a path starting with "1:", "2:" or
		// "3:" cannot be parsed as a different path's merge stage.
		return ":0:" + path, nil
	}
	if strings.HasPrefix(rev, "STAGE") && len(rev) == 6 && rev[5] >= '1' && rev[5] <= '3' {
		return ":" + rev[5:] + ":" + path, nil
	}
	if validOID(rev) {
		return rev + ":" + path, nil
	}
	return "", errors.New("无效文件版本")
}

type SubmoduleInfo struct {
	Path, Revision, Recorded, LocalPath, LocalHead string
	Initialized, Dirty, HasRecorded                bool
	LocalError                                     string
}

func (r *Repo) Submodule(ctx context.Context, rev, path string) (SubmoduleInfo, error) {
	ctx = r.Context(ctx)
	result := SubmoduleInfo{Path: path, Revision: rev}
	if err := validPath(path); err != nil {
		return result, err
	}
	var data []byte
	var err error
	if rev == "WORKTREE" || rev == "INDEX" || strings.HasPrefix(rev, "STAGE") {
		data, err = run(ctx, r.Path, MaxOutput, "ls-files", "--stage", "-z", "--", path)
	} else if validOID(rev) {
		data, err = run(ctx, r.Path, MaxOutput, "ls-tree", "-z", rev, "--", path)
	} else {
		return result, errors.New("无效文件版本")
	}
	if err != nil {
		return result, err
	}
	for _, row := range bytes.Split(data, []byte{0}) {
		meta, name, ok := bytes.Cut(row, []byte{'\t'})
		if !ok || string(name) != path {
			continue
		}
		fields := strings.Fields(string(meta))
		if len(fields) != 3 || fields[0] != "160000" {
			continue
		}
		if rev == "WORKTREE" || rev == "INDEX" || strings.HasPrefix(rev, "STAGE") {
			stage := "0"
			if strings.HasPrefix(rev, "STAGE") {
				if _, e := blobSpec(rev, path); e != nil {
					return result, e
				}
				stage = rev[5:]
			}
			if fields[2] == stage {
				result.Recorded = fields[1]
			}
		} else {
			result.Recorded = fields[2]
		}
	}
	if result.Recorded == "" {
		return result, errors.New("该版本没有此子模块")
	}
	if r.Bare {
		return result, nil
	}
	root, err := r.fileRoot(ctx, worktreeRoot)
	if err != nil {
		return result, err
	}
	target, err := root.submodulePath(ctx, path)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return result, err
		}
		result.LocalError = err.Error()
		return result, nil
	}
	child, err := Open(ctx, target)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return result, err
		}
		result.LocalError = err.Error()
		return result, nil
	}
	if !BindingFromContext(ctx).paths.equal(child.Path, target) {
		result.LocalError = "子模块路径不是独立仓库"
		return result, nil
	}
	result.Initialized = true
	result.LocalPath = child.Location()
	result.LocalHead = child.Head
	_, err = child.Resolve(ctx, result.Recorded)
	result.HasRecorded = err == nil
	status, err := run(ctx, child.Path, MaxOutput, "status", "--porcelain=v1", "-z", "--untracked-files=normal", "--ignore-submodules=all")
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return result, err
	}
	if err != nil {
		result.LocalError = err.Error()
	} else {
		result.Dirty = len(status) > 0
	}
	return result, nil
}

// FileEntry reads a single tree/index entry, including gitlinks whose child
// commit object may not exist in the parent repository.
func (r *Repo) FileEntry(ctx context.Context, rev, path string) (File, error) {
	f, _, err := r.FileEntrySize(ctx, rev, path)
	return f, err
}

// FileEntrySize returns metadata from one fresh Git query. Size is known only
// for a blob in a fixed tree; index/worktree entries never authorize size reuse.
func (r *Repo) FileEntrySize(ctx context.Context, rev, path string) (File, bool, error) {
	ctx = r.Context(ctx)
	if err := validPath(path); err != nil {
		return File{}, false, err
	}
	var data []byte
	var err error
	index := rev == "WORKTREE" || rev == "INDEX" || strings.HasPrefix(rev, "STAGE")
	stage := "0"
	if index {
		if strings.HasPrefix(rev, "STAGE") {
			if _, err = blobSpec(rev, path); err != nil {
				return File{}, false, err
			}
			stage = rev[5:]
		}
		data, err = run(ctx, r.Path, MaxOutput, "ls-files", "--stage", "-z", "--", path)
	} else if validOID(rev) {
		data, err = run(ctx, r.Path, MaxOutput, "ls-tree", "-l", "-z", rev, "--", path)
	} else {
		return File{}, false, errors.New("无效文件版本")
	}
	if err != nil {
		return File{}, false, err
	}
	for _, row := range bytes.Split(data, []byte{0}) {
		meta, name, ok := bytes.Cut(row, []byte{'\t'})
		if !ok || string(name) != path {
			continue
		}
		fields := strings.Fields(string(meta))
		if index && len(fields) != 3 || !index && len(fields) != 4 {
			continue
		}
		oid := fields[2]
		if index {
			if fields[2] != stage {
				continue
			}
			oid = fields[1]
		}
		f := File{Path: path, Mode: fields[0], OID: oid}
		if !index && fields[1] == "blob" {
			// With no lazy fetch, ls-tree -l may retain an entry but report
			// BAD size for a missing blob. Preserve its path/mode/OID.
			if fields[3] == "BAD" {
				return f, false, nil
			}
			size, err := strconv.ParseInt(fields[3], 10, 64)
			if err != nil || size < 0 {
				return File{}, false, errors.New("无效文件大小")
			}
			f.Size = size
			return f, true, nil
		}
		return f, false, nil
	}
	return File{}, false, os.ErrNotExist
}
