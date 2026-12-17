package detailread

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"xggit/internal/gitread"
)

// FileRequest fixes the comparison, view, side and file independently of any page.
type FileRequest struct {
	Blobs      gitread.DiffBlobHint
	Comparison gitread.Comparison
	Mode, Side int
	Scope      string
	File       gitread.File
	Limit      int
	Strict     bool
}

// Payload contains only detached Git data. The caller decides how to render or install it.
type Payload struct {
	File                    gitread.File
	Revision, Path          string
	Module                  *gitread.SubmoduleInfo
	MissingConflict, Large  bool
	SelectedSize, DiffSize  int64
	Patch, HeaderPatch, Raw []byte
	PatchLimited            bool
	BlobError               error
}

func ReadFile(ctx context.Context, r *gitread.Repo, request FileRequest) (Payload, error) {
	if err := ctx.Err(); err != nil {
		return Payload{}, err
	}
	if r == nil || request.File.Path == "" {
		return Payload{}, fmt.Errorf("文件读取缺少仓库或路径")
	}
	comp, mode, side, scope, f, limit := request.Comparison, request.Mode, request.Side, request.Scope, request.File, request.Limit
	// Capture the task's binding once, including compatibility callers without
	// one. A chain must not assemble a new native file adapter per size/read.
	ctx = r.Context(ctx)
	rev, path := FileSource(r, comp, f, scope, side)
	out := Payload{File: f, Revision: rev, Path: path}
	wantPatch := mode == 0 && scope != "untracked" && scope != "conflicts" && f.Status != "?"
	fixedDiff := wantPatch && scope == "" && comp.Fixed()
	otherRev, otherPath := FileSource(r, comp, f, scope, 1)
	if otherRev == rev && otherPath == path {
		otherRev, otherPath = FileSource(r, comp, f, scope, 0)
	}
	distinctSide := otherRev != rev || otherPath != path
	var entrySize, otherSize int64
	var entrySizeKnown, pairKnown bool
	var patchBlobOID string
	if fixedDiff && distinctSide && f.Mode == "" && f.Status != "submodule" {
		entry, n, ok := request.Blobs.Sizes(ctx, r, comp, f, rev)
		if !ok {
			entry, n, ok = r.DiffBlobSizes(ctx, rev, path, otherRev, otherPath)
		}
		if ok {
			entrySize, otherSize, entrySizeKnown, pairKnown = entry.Size, n, true, true
			f.Mode = entry.Mode
			if f.Status == "M" && (entry.Mode == "100644" || entry.Mode == "100755") && max(entry.Size, n) <= gitread.MaxBlob {
				patchBlobOID = entry.OID
			}
			out.File = f
		} else if err := ctx.Err(); err != nil {
			return out, err
		}
	}
	if f.Mode == "" || scope == "conflicts" {
		entry, known, err := r.FileEntrySize(ctx, rev, path)
		if err == nil {
			entrySize, entrySizeKnown = entry.Size, known
			f.Mode = entry.Mode
			out.File = f
		}
		if scope == "conflicts" && side > 0 && errors.Is(err, fs.ErrNotExist) {
			out.MissingConflict = true
			return out, nil
		}
	}
	if f.Status == "submodule" || f.Mode == "160000" {
		info, err := r.Submodule(ctx, rev, path)
		out.Module = &info
		return out, err
	}
	if wantPatch && distinctSide && !pairKnown {
		if n, err := r.BlobSize(ctx, otherRev, otherPath); err == nil {
			otherSize = n
		}
	}
	selectedSize, selectedErr := int64(0), error(nil)
	prefetched := false
	if rev == "WORKTREE" && !(limit <= gitread.MaxBlob && otherSize > int64(limit)) {
		// A bounded adapter read returns its size in the same operation. A
		// large opposite side still gets metadata-only handling before opt-in.
		var n int64
		out.Raw, n, out.BlobError = r.WorkingFileWithSize(ctx, path, limit)
		if n >= 0 {
			selectedSize = n
		}
		selectedErr = out.BlobError
		prefetched = true
	} else if entrySizeKnown {
		selectedSize = entrySize
	} else {
		selectedSize, selectedErr = r.BlobSize(ctx, rev, path)
	}
	out.SelectedSize, out.DiffSize = selectedSize, max(selectedSize, otherSize)
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if selectedSize > int64(limit) || limit <= gitread.MaxBlob && out.DiffSize > int64(limit) {
		out.Large = true
		return out, nil
	}
	hint := int64(-1)
	if selectedErr == nil {
		hint = selectedSize
	}
	readBlob := func(readCtx context.Context) ([]byte, error) {
		return r.BlobWithSizeHint(readCtx, rev, path, limit, hint)
	}
	readPatches := func(parallel bool) error {
		if !wantPatch {
			return nil
		}
		if out.DiffSize > gitread.MaxOutput {
			out.PatchLimited = true
			return nil
		}
		// On a bounded fixed diff the two context sizes are independent.
		// Start both Git reads together; the full patch decides whether the
		// compact result (or its error) is relevant.
		type compactResult struct {
			data []byte
			err  error
		}
		var compact chan compactResult
		var stopCompact context.CancelFunc
		if parallel {
			var compactCtx context.Context
			compactCtx, stopCompact = context.WithCancel(ctx)
			defer stopCompact()
			compact = make(chan compactResult, 1)
			go func() {
				data, err := r.Patch(compactCtx, comp, f)
				compact <- compactResult{data, err}
			}()
		}
		var err error
		out.Patch, err = r.PatchContext(ctx, comp, f, true)
		if errors.Is(err, gitread.ErrLimit) {
			out.PatchLimited, out.Patch, err = true, nil, nil
		}
		if err != nil || len(out.Patch) == 0 {
			if compact != nil {
				stopCompact()
				<-compact
			}
			return err
		}
		if compact != nil {
			got := <-compact
			out.HeaderPatch = got.data
			return got.err
		}
		out.HeaderPatch, err = r.Patch(ctx, comp, f)
		return err
	}
	if patchBlobOID == "" && fixedDiff && r.Endpoint.Host == "" && out.DiffSize <= gitread.MaxOutput && selectedErr == nil {
		// Both sizes have passed the admission checks. The fixed local blob
		// and patches are independent; only publish after both reads finish.
		blobCtx, stopBlob := context.WithCancel(ctx)
		defer stopBlob()
		var raw []byte
		var blobErr error
		done := make(chan struct{})
		go func() {
			raw, blobErr = readBlob(blobCtx)
			close(done)
		}()
		err := readPatches(false)
		if err != nil {
			stopBlob()
		}
		<-done
		if err != nil {
			return out, err
		}
		out.Raw, out.BlobError = raw, blobErr
	} else {
		err := readPatches(patchBlobOID != "")
		if patchBlobOID != "" && ctx.Err() == nil && errors.Is(err, gitread.ErrSSH) {
			// A server may refuse the second channel. Both readers have
			// stopped, so retry the pair once in ordinary serial order.
			out.HeaderPatch = nil
			err = readPatches(false)
		}
		if err != nil {
			return out, err
		}
		if patchBlobOID != "" {
			out.Raw, prefetched = gitread.VerifiedPatchBlob(out.Patch, rev == comp.Old, selectedSize, patchBlobOID)
		}
		if !prefetched {
			out.Raw, out.BlobError = readBlob(ctx)
		}
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	if request.Strict && out.BlobError != nil {
		return out, out.BlobError
	}
	return out, nil
}

// DiffSource names the requested side, including an empty side. A source
// reader may subsequently choose the surviving blob or resolve HEAD.
func DiffSource(c gitread.Comparison, f gitread.File, scope string, old bool) (rev, path string) {
	rev, path = c.New, f.Path
	if old {
		rev = c.Old
		if f.OldPath != "" {
			path = f.OldPath
		}
	}
	if scope == "" {
		scope = c.Scope
	}
	if scope != "" {
		rev = "WORKTREE"
		if scope == "staged" {
			rev = "INDEX"
		}
		if old {
			rev = "HEAD"
			if scope == "unstaged" {
				rev = "INDEX"
			}
		}
	}
	return
}

func FileSource(r *gitread.Repo, c gitread.Comparison, f gitread.File, scope string, side int) (rev, path string) {
	rev, path = DiffSource(c, f, scope, side == 1 && scope != "conflicts")
	if scope == "conflicts" {
		switch side {
		case 1:
			rev = "STAGE1"
		case 2:
			rev = "STAGE2"
		case 3:
			rev = "STAGE3"
		}
		return
	}
	if side == 1 && rev == "HEAD" && (scope == "staged" || scope == "all") {
		rev = r.Head
	}
	if strings.HasPrefix(f.Status, "D") {
		rev = c.Old
		path = f.Path
		switch scope {
		case "unstaged":
			rev = "INDEX"
		case "staged", "all":
			rev = r.Head
		}
	}
	return
}
