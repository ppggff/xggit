package gitread

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RepositoryObservation is a bounded, read-only invalidation fingerprint, not saved
// application state. Working files are inspected only when requested by a
// foreground working-tree reader. Immutable commit readers need only refs.
type RepositoryObservation struct{ References, Worktree string }

func (r *Repo) Observe(ctx context.Context, working bool, selectedPath string) (RepositoryObservation, error) {
	ctx = r.Context(ctx)
	refHash, workHash := sha256.New(), sha256.New()

	// Git owns ref storage (loose, packed or reftable); bound every subprocess
	// by the caller context and output limit, without following arbitrary refs.
	refs, err := run(ctx, r.Path, MaxOutput, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(symref)")
	if err != nil {
		return RepositoryObservation{}, err
	}
	head, err := run(ctx, r.Path, 4096, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		var exit interface{ ExitCode() int }
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return RepositoryObservation{}, err
		}
	}
	branch, err := run(ctx, r.Path, 4096, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		var exit interface{ ExitCode() int }
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return RepositoryObservation{}, err
		}
	}
	shallow, err := run(ctx, r.Path, 4096, "rev-parse", "--is-shallow-repository", "--absolute-git-dir")
	if err != nil {
		return RepositoryObservation{}, err
	}
	fmt.Fprintf(refHash, "%s\x00%s\x00%s\x00%s", refs, head, branch, shallow)
	lines := strings.Split(strings.TrimSpace(string(shallow)), "\n")
	if lines[0] == "true" {
		root, e := r.fileRoot(ctx, commonRoot)
		if e != nil {
			return RepositoryObservation{}, e
		}
		data, e := root.read(ctx, "shallow", MaxOutput)
		if e != nil {
			return RepositoryObservation{}, e
		}
		refHash.Write(data)
	}
	if working && !r.Bare {
		// Git owns index/worktree semantics on both transports. Aggregate status
		// and line statistics avoid one SSH round trip per dirty path.
		for _, args := range [][]string{
			{"status", "--porcelain=v2", "-z", "--untracked-files=all"},
			{"diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--"},
		} {
			data, err := run(ctx, r.Path, MaxOutput, args...)
			if err != nil {
				return RepositoryObservation{}, err
			}
			fmt.Fprintf(workHash, "%d:", len(data))
			workHash.Write(data)
		}
		// Status/statistics alone cannot distinguish equal-size repeated edits.
		// Verify only the visible mutable file, through the existing bounded,
		// no-directory-symlink file adapter. Never scan all contents over SSH.
		if selectedPath != "" {
			data, size, err := r.WorkingFileWithSize(ctx, selectedPath, MaxOutput)
			switch {
			case errors.Is(err, os.ErrNotExist):
				fmt.Fprintf(workHash, "%s:missing", selectedPath)
			case errors.Is(err, ErrLimit) && size > MaxOutput:
				fmt.Fprintf(workHash, "%s:oversize:%d", selectedPath, size)
			case err != nil:
				if ctx.Err() != nil {
					return RepositoryObservation{}, ctx.Err()
				}
				// Optional content must not veto authoritative Git changes:
				// a selected file may now be a directory or unreadable. The
				// normal detail reader reports any persistent read failure.
				fmt.Fprintf(workHash, "%s:unavailable", selectedPath)
			default:
				fmt.Fprintf(workHash, "%s:%d:", selectedPath, size)
				workHash.Write(data)
			}
		}
	}
	return RepositoryObservation{fmt.Sprintf("%x", refHash.Sum(nil)), fmt.Sprintf("%x", workHash.Sum(nil))}, ctx.Err()
}

func plainLocalHistory(common string) bool {
	if common == "" || os.Getenv("GIT_GRAFT_FILE") != "" || os.Getenv("GIT_SHALLOW_FILE") != "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(common, "info", "grafts"))
	return os.IsNotExist(err)
}

// BranchHistoryStamp validates local ref storage, HEAD and shallow boundaries
// via Git. Histories with legacy or environment-selected grafts take the normal
// uncached path. Cache misses and explicit refreshes always perform a full read.
func (r *Repo) BranchHistoryStamp(ctx context.Context) string {
	if r.Endpoint.Host != "" || r.Shallow || !plainLocalHistory(r.Common) {
		return ""
	}
	ctx = r.Context(ctx)
	// Read HEAD's object and symbolic name with repository geometry in one
	// process. Newly shallow or unborn worktrees fall back to a fresh read.
	// These independent, local Git probes share the same request and both
	// settle before a fingerprint is accepted or the request returns.
	headResult := make(chan []byte, 1)
	go func() {
		head, err := run(ctx, r.Path, 4096, "rev-parse", "--is-shallow-repository", "--absolute-git-dir", "HEAD", "--symbolic-full-name", "HEAD")
		if err != nil {
			head = nil
		}
		headResult <- head
	}()
	refs, err := run(ctx, r.Path, MaxOutput, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(symref)")
	head := <-headResult
	if err != nil || !strings.HasPrefix(string(head), "false\n") {
		return ""
	}
	h := sha256.New()
	h.Write(head)
	h.Write([]byte{0})
	h.Write(refs)
	return fmt.Sprintf("%x", h.Sum(nil))
}
