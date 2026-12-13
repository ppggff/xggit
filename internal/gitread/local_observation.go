package gitread

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// RepositoryObservation is a bounded, read-only invalidation fingerprint, not saved
// application state. Working files are inspected only when requested by a
// foreground working-tree reader. Immutable commit readers need only refs.
type RepositoryObservation struct{ References, Worktree string }

// Reference fingerprints must cover the exact Git output, including NULs
// and newlines. A history source also includes the concurrently read HEAD
// first. Do not publish a partial hash, or keep the entire ref list in RAM.
func (r *Repo) hashReferences(ctx context.Context, dst io.Writer, prefix func()) error {
	args := []string{"for-each-ref", "--format=%(refname)%00%(objectname)%00%(symref)"}
	return streamHistoryCommand(ctx, r.Path, args, nil, func(out io.Reader) error {
		if prefix != nil {
			prefix()
		}
		n, err := io.CopyBuffer(dst, io.LimitReader(out, MaxOutput+1), make([]byte, 8192))
		if n > MaxOutput {
			return ErrLimit
		}
		return err
	})
}

func (r *Repo) Observe(ctx context.Context, working bool, selectedPath string) (RepositoryObservation, error) {
	ctx = r.Context(ctx)
	refHash, workHash := sha256.New(), sha256.New()

	// Git owns ref storage (loose, packed or reftable); bound every subprocess
	// by the caller context and output limit, without following arbitrary refs.
	if err := r.hashReferences(ctx, refHash, nil); err != nil {
		return RepositoryObservation{}, err
	}
	head, branch, shallow, err := r.observationHead(ctx)
	if err != nil {
		return RepositoryObservation{}, err
	}
	// Hash large ref sets directly, preserving the old field separators.
	for _, value := range [][]byte{head, branch, shallow} {
		refHash.Write([]byte{0})
		refHash.Write(value)
	}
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

// Keep each field exactly as the individual Git commands returned it,
// including its trailing LF. Only the final path can contain newlines.
func splitObservedHead(out []byte) (head, branch, shallow []byte, ok bool) {
	id, rest, found := bytes.Cut(out, []byte{'\n'})
	if !found || !validOID(id) {
		return nil, nil, nil, false
	}
	name, geometry, found := bytes.Cut(rest, []byte{'\n'})
	if !found {
		return nil, nil, nil, false
	}
	flag, dir, found := bytes.Cut(geometry, []byte{'\n'})
	if !found || (string(flag) != "false" && string(flag) != "true") || len(dir) < 2 || dir[len(dir)-1] != '\n' {
		return nil, nil, nil, false
	}
	switch {
	case string(name) == "HEAD":
		// Detached HEAD has no symbolic-ref output.
	case bytes.HasPrefix(name, []byte("refs/")) && len(name) > len("refs/"):
		branch = rest[:len(name)+1]
	default:
		return nil, nil, nil, false
	}
	return out[:len(id)+1], branch, geometry, true
}

func (r *Repo) observationHead(ctx context.Context) (head, branch, shallow []byte, err error) {
	if r.Head != "" {
		// A single rev-parse can report the three independent parts of HEAD
		// without three transport round trips. An unborn or ambiguous reference
		// may omit fields even on a successful exit.
		data, e := run(ctx, r.Path, 4096, "rev-parse", "HEAD", "--symbolic-full-name", "HEAD", "--is-shallow-repository", "--absolute-git-dir")
		if e == nil {
			if h, b, s, ok := splitObservedHead(data); ok {
				return h, b, s, nil
			}
		} else if !isExitStatus(e, 128) && !errors.Is(e, ErrLimit) {
			return nil, nil, nil, e
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, err
		}
	}
	head, err = run(ctx, r.Path, 4096, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil && !isExitStatus(err, 1) {
		return nil, nil, nil, err
	}
	branch, err = run(ctx, r.Path, 4096, "symbolic-ref", "--quiet", "HEAD")
	if err != nil && !isExitStatus(err, 1) {
		return nil, nil, nil, err
	}
	shallow, err = run(ctx, r.Path, 4096, "rev-parse", "--is-shallow-repository", "--absolute-git-dir")
	return head, branch, shallow, err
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
	refs, _ := r.historySource(ctx, false)
	return refs
}

// A cache lookup that also depends on Git configuration checks all three
// independent inputs in one local round. Join every reader before returning,
// including on cancellation. None of the probes changes the repository.
func (r *Repo) historySource(ctx context.Context, withConfig bool) (string, []byte) {
	if ctx.Err() != nil || r.Endpoint.Host != "" || r.Shallow || !plainLocalHistory(r.Common) {
		return "", nil
	}
	ctx = r.Context(ctx)
	var head, config []byte
	var headErr, configErr error
	var headRead, configRead sync.WaitGroup
	headRead.Go(func() {
		head, headErr = run(ctx, r.Path, 4096, "rev-parse", "--is-shallow-repository", "--absolute-git-dir", "HEAD", "--symbolic-full-name", "HEAD")
	})
	if withConfig {
		configRead.Go(func() { config, configErr = r.effectiveConfig(ctx) })
	}
	h := sha256.New()
	err := r.hashReferences(ctx, h, func() {
		headRead.Wait()
		h.Write(head)
		h.Write([]byte{0})
	})
	// Starting the ref command can fail before it calls the prefix writer.
	headRead.Wait()
	configRead.Wait()
	if err != nil || headErr != nil || configErr != nil || ctx.Err() != nil || !strings.HasPrefix(string(head), "false\n") {
		return "", nil
	}
	return fmt.Sprintf("%x", h.Sum(nil)), config
}
