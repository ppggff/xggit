package sourceread

import (
	"context"
	"strings"
	"unicode/utf8"

	"xggit/internal/automation"
	"xggit/internal/gitread"
)

// TextPage indexes logical lines from zero. ByteOffset is relative to that
// line, including for patches whose records retain their line terminator.
type TextPage struct {
	Line, ByteOffset int
	Limit, Bytes     int
}

// Project selects complete lines where possible. A fragment always occupies
// its own page, so its start and next byte are unambiguous even for UTF-8.
func (p TextPage) Project(lines []string, patch bool) (part []string, next TextPage, err error) {
	next = p
	if p.Line < 0 || p.Line >= len(lines) && !(p.Line == 0 && len(lines) == 0) || p.ByteOffset < 0 || p.Limit <= 0 || p.Bytes < 4 {
		return nil, next, problem{"cursor_expired"}
	}
	if p.ByteOffset > 0 && (p.Line >= len(lines) || p.ByteOffset >= len(lines[p.Line]) || !utf8.RuneStart(lines[p.Line][p.ByteOffset])) {
		return nil, next, problem{"cursor_expired"}
	}
	left := p.Bytes
	for next.Line < len(lines) && len(part) < p.Limit {
		text := lines[next.Line][next.ByteOffset:]
		cost := len(text)
		if !patch {
			cost++
		}
		if cost > left {
			if len(part) > 0 {
				break
			}
			// A final fragment can exactly fill the page without a separator.
			if len(text) > left {
				fragment := boundedText(text, left)
				next.ByteOffset += len(fragment)
				return []string{fragment}, next, nil
			}
		}
		part = append(part, text)
		left -= cost
		next.Line++
		next.ByteOffset = 0
		if left <= 0 || p.ByteOffset != 0 {
			break
		}
	}
	return part, next, nil
}

func (t Target) page() TextPage {
	size := t.PageBytes
	if size <= 0 || size > automation.CLISourceBytes {
		size = automation.CLISourceBytes
	}
	return TextPage{Line: t.LineOffset, ByteOffset: t.LineByteOffset, Bytes: size, Limit: min(t.LineLimit, automation.CLISourceLines)}
}

func (r *Result) pageLines(lines []string, p TextPage) error {
	part, next, err := p.Project(lines, false)
	if err != nil {
		return err
	}
	r.LineByteOffset = p.ByteOffset
	r.NextPage = next
	r.PartialLine = next.ByteOffset > 0
	r.Truncated = next.Line < len(lines)
	for i, text := range part {
		r.Lines = append(r.Lines, Line{Number: p.Line + i + 1, Text: text})
	}
	return nil
}

// ReadBytes applies the same source visibility rules as text reads. A binary
// preview is deliberately not a text anchor or a discussion reference.
func ReadBytes(ctx context.Context, repo *gitread.Repo, rev, path string, offset int64, length int) (gitread.BlobSlice, error) {
	if !automation.CLISourcePath(path) {
		return gitread.BlobSlice{}, problem{"path_unavailable"}
	}
	if rev == "WORKTREE" || rev == "INDEX" {
		if repo.Bare {
			return gitread.BlobSlice{}, problem{"capability_unavailable"}
		}
		if rev == "WORKTREE" {
			if err := visibleWorktreeFile(ctx, repo, path); err != nil {
				return gitread.BlobSlice{}, err
			}
		}
	}
	return repo.BlobRange(ctx, rev, path, offset, length)
}

// ReadFiles reads the first text page for each requested path in order.
// rev is a resolved commit, INDEX or WORKTREE. Per-file failures stay local.
func ReadFiles(ctx context.Context, repo *gitread.Repo, rev string, paths []string, limit int) ([]Result, error) {
	if len(paths) == 0 || len(paths) > automation.MaxReadPaths || limit < 1 || limit > automation.CLISourceLines {
		return nil, problem{"invalid_arguments"}
	}
	for _, path := range paths {
		if !automation.CLISourcePath(path) {
			return nil, problem{"path_unavailable"}
		}
	}
	// Leave room for escaped text, line metadata and addresses in a single reply.
	pageBytes := min(automation.CLISourceBytes, (96<<10)/len(paths))
	mutable := rev == "WORKTREE" || rev == "INDEX"
	var blobs []gitread.TreeBlob
	var err error
	if !mutable {
		blobs, err = repo.TreeBlobs(ctx, rev, paths, readBudget, 16<<20)
		if err != nil {
			return nil, err
		}
	}
	results := make([]Result, len(paths))
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t := Target{GitRequest: automation.GitRequest{Path: path}, LineLimit: limit, PageBytes: pageBytes}
		var result Result
		var e error
		if mutable {
			t.Version = strings.ToLower(rev)
			result, e = versionFile(ctx, repo, t, 0)
		} else {
			b := blobs[i]
			e = b.Err
			if e == nil {
				result = Result{Kind: "comparison", Path: path, Old: rev, New: rev, Side: "new", Version: rev, Object: b.File.OID}
				var lines []string
				lines, e = textLines(b.Data)
				if e == nil {
					e = t.projectFileLines(&result, lines, 0, 0, 0)
				}
			}
		}
		if e != nil {
			results[i] = Failure(e)
		} else {
			result.Status = "current"
			results[i] = result
		}
	}
	return results, ctx.Err()
}
