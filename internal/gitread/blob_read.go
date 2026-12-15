package gitread

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// BlobSlice is an exact byte range. Size is the size of the original file.
type BlobSlice struct {
	Data []byte
	Size int64
	OID  string
}

var ErrOffset = errors.New("offset outside file")
var rangeComplete = errors.New("requested blob range complete")

// BlobRange reads a regular file from a fixed tree, stage zero or the working
// tree. The caller decides whether the path belongs to its visible file set.
func (r *Repo) BlobRange(ctx context.Context, rev, path string, offset int64, length int) (BlobSlice, error) {
	var out BlobSlice
	if err := validPath(path); err != nil {
		return out, err
	}
	if offset < 0 {
		return out, ErrOffset
	}
	if length < 1 || length > MaxOutput {
		return out, ErrLimit
	}
	ctx = r.Context(ctx)
	if rev == "WORKTREE" {
		root, err := r.fileRoot(ctx, worktreeRoot)
		if err != nil {
			return out, err
		}
		if err = validateRootName(root.repositoryRoot, path); err != nil {
			return out, err
		}
		if reader, ok := root.binding.files.(interface {
			ReadRange(context.Context, repositoryRoot, string, int64, int) (BlobSlice, error)
		}); ok {
			return reader.ReadRange(WithBinding(ctx, root.binding), root.repositoryRoot, path, offset, length)
		}
		// Keep adapter-specific root and size checks for transports without seek.
		data, _, err := r.WorkingFileWithSize(ctx, path, MaxOutput)
		if err != nil {
			return out, err
		}
		out.Size = int64(len(data))
		if offset > out.Size {
			return out, ErrOffset
		}
		out.Data = bytes.Clone(data[offset : offset+min(int64(length), out.Size-offset)])
		return out, nil
	}
	if !validOID(rev) && rev != "INDEX" {
		return out, ErrUnsupported
	}
	f, sized, err := r.FileEntrySize(ctx, rev, path)
	if err != nil {
		return out, err
	}
	if (f.Mode != "100644" && f.Mode != "100755") || !validOID(f.OID) {
		return out, ErrUnsupported
	}
	out.Size, out.OID = f.Size, f.OID
	if !sized {
		out.Size, err = r.BlobSize(ctx, rev, path)
		if err != nil {
			return BlobSlice{}, err
		}
	}
	if offset > out.Size {
		return BlobSlice{}, ErrOffset
	}
	n := min(int64(length), out.Size-offset)
	if n > 0 {
		q := gitQuery{Dir: r.Path, Args: []string{"cat-file", "blob", f.OID}, Operation: "cat-file"}
		result := BindingFromContext(ctx).runner.Stream(ctx, q, func(src io.Reader) error {
			if _, e := io.CopyN(io.Discard, src, offset); e != nil {
				return e
			}
			out.Data = make([]byte, n)
			if _, e := io.ReadFull(src, out.Data); e != nil {
				return e
			}
			// Stop the child for a prefix. Waiting on a pipe full of unread bytes deadlocks.
			if offset+n < out.Size {
				return rangeComplete
			}
			var extra [1]byte
			if _, e := io.ReadFull(src, extra[:]); e != io.EOF {
				return errors.New("unexpected blob size")
			}
			return nil
		})
		if result.Err != nil && !errors.Is(result.Err, rangeComplete) {
			return BlobSlice{}, result.Err
		}
	}
	if rev == "INDEX" {
		latest, e := r.FileEntry(ctx, rev, path)
		if e != nil || latest.OID != f.OID || latest.Mode != f.Mode {
			return BlobSlice{}, ErrIndexChanged
		}
	}
	return out, nil
}

var ErrIndexChanged = errors.New("index entry changed during read")

// TreeBlob preserves input order and per-path failures, including missing
// files. Data is read-only and can share storage with other entries.
type TreeBlob struct {
	File File
	Data []byte
	Err  error
}

// TreeBlobs groups literal paths into one metadata query and one cat-file
// batch for immutable blobs. Only validated object IDs cross the stdin boundary.
func (r *Repo) TreeBlobs(ctx context.Context, rev string, paths []string, perFile, total int) ([]TreeBlob, error) {
	if !validOID(rev) {
		return nil, ErrUnsupported
	}
	if len(paths) == 0 || len(paths) > 256 || perFile < 1 || total < 1 || total > MaxOutput {
		return nil, ErrLimit
	}
	for _, path := range paths {
		if err := validPath(path); err != nil {
			return nil, err
		}
	}
	ctx = r.Context(ctx)
	args := append([]string{"ls-tree", "-l", "-z", rev, "--"}, paths...)
	raw, err := run(ctx, r.Path, MaxOutput, args...)
	if err != nil {
		return nil, err
	}
	entries, err := parseTree(raw, "")
	if err != nil {
		return nil, err
	}
	byPath := make(map[string]File, len(entries))
	for _, f := range entries {
		byPath[f.Path] = f
	}
	result := make([]TreeBlob, len(paths))
	var ids strings.Builder
	size := 0
	for i, path := range paths {
		item := &result[i]
		f, exists := byPath[path]
		item.File = f
		switch {
		case !exists:
			item.File.Path = path
			item.Err = os.ErrNotExist
		case f.Mode != "100644" && f.Mode != "100755":
			item.Err = ErrUnsupported
		case !validOID(f.OID) || f.Size < 0:
			item.Err = ErrObjectUnavailable
		case f.Size > int64(min(perFile, total-size)):
			item.Err = ErrLimit
		default:
			size += int(f.Size)
			ids.WriteString(f.OID)
			ids.WriteByte('\n')
		}
	}
	if ids.Len() == 0 {
		return result, nil
	}
	batch := runQuery(ctx, gitQuery{Dir: r.Path, Operation: "cat-file", Args: []string{"cat-file", "--batch"}, Input: strings.NewReader(ids.String()), Limit: size + len(paths)*128})
	if batch.Err != nil {
		return nil, batch.Err
	}
	raw = batch.Output
	for i := range result {
		item := &result[i]
		if item.Err != nil {
			continue
		}
		head, tail, ok := bytes.Cut(raw, []byte{'\n'})
		if !ok {
			return nil, io.ErrUnexpectedEOF
		}
		raw = tail
		f := item.File
		if string(head) == f.OID+" missing" {
			item.Err = ErrObjectUnavailable
			continue
		}
		if string(head) != fmt.Sprintf("%s blob %d", f.OID, f.Size) || int64(len(raw)) <= f.Size || raw[f.Size] != '\n' {
			return nil, errors.New("invalid cat-file batch record")
		}
		item.Data = raw[:f.Size:f.Size]
		raw = raw[f.Size+1:]
	}
	if len(raw) != 0 {
		return nil, errors.New("unexpected cat-file batch data")
	}
	return result, nil
}
