package sourceread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/workingcommentread"
)

const readBudget = 2 << 20

type body struct {
	data         []byte
	object, mode string
}

func loadBody(ctx context.Context, repo *gitread.Repo, rev, path string) (body, error) {
	if rev == "" || rev == repo.EmptyTree || path == "" {
		return body{}, os.ErrNotExist
	}
	if !automation.CLISourcePath(path) {
		return body{}, problem{"path_unavailable"}
	}
	if rev == "WORKTREE" {
		data, err := repo.WorkingFileContext(ctx, path, readBudget)
		return body{data: data}, err
	}
	f, sized, err := repo.FileEntrySize(ctx, rev, path)
	if err != nil {
		return body{}, err
	}
	if f.Mode != "100644" && f.Mode != "100755" {
		return body{}, problem{"capability_unavailable"}
	}
	size := int64(-1)
	if sized {
		size = f.Size
	}
	data, err := repo.BlobWithSizeHint(ctx, rev, path, readBudget, size)
	if err == nil && rev == "INDEX" {
		latest, e := repo.FileEntry(ctx, rev, path)
		if e != nil || latest.OID != f.OID || latest.Mode != f.Mode {
			return body{}, problem{"source_changed"}
		}
	}
	return body{data: data, object: f.OID, mode: f.Mode}, err
}

func sideTarget(r Result, f gitread.File, side string) (rev, path string) {
	if side == "old" {
		if f.Status == "?" || strings.HasPrefix(f.Status, "A") {
			return "", ""
		}
		return r.Old, f.OldPath
	}
	if strings.HasPrefix(f.Status, "D") {
		return "", ""
	}
	return r.New, f.Path
}

func fingerprint(ctx context.Context, repo *gitread.Repo, r Result, f gitread.File) (string, error) {
	return fileFingerprint(ctx, repo, r, f, "", body{})
}

// The selected body's bytes are also the bytes hashed for a follow-up read.
func fileFingerprint(ctx context.Context, repo *gitread.Repo, r Result, f gitread.File, selected string, content body) (string, error) {
	values := []string{r.Worktree, r.Head, r.Scope, f.Path, f.OldPath, f.Status}
	for _, side := range []string{"old", "new"} {
		rev, path := sideTarget(r, f, side)
		b, err := content, error(nil)
		if selected != side {
			b, err = loadBody(ctx, repo, rev, path)
		}
		switch {
		case errors.Is(err, os.ErrNotExist) && (rev == "" || rev == repo.EmptyTree):
			values = append(values, rev, path, "absent")
		case err != nil:
			return "", err
		default:
			values = append(values, rev, path, b.mode, b.object, collaboration.Hash(string(b.data)))
		}
	}
	encoded, _ := json.Marshal(values)
	return collaboration.Hash(string(encoded)), nil
}

func comparisonFile(ctx context.Context, repo *gitread.Repo, c gitread.Comparison, t Target, r Result, around int) (Result, error) {
	files, err := changedFiles(ctx, repo, c)
	if err != nil {
		return r, err
	}
	f, found, err := selectFile(files, t.Path)
	if err != nil {
		return r, err
	}
	if !found {
		if t.Anchor.Kind == "line" && c.Old != c.New || t.Expected != "" {
			return r, problem{"source_changed"}
		}
		if c.Scope != "" || t.Patch {
			return r, os.ErrNotExist
		}
		f = gitread.File{Path: t.Path, OldPath: t.Path}
	}
	if c.Scope == "conflicts" {
		return r, problem{"capability_unavailable"}
	}
	if t.Patch {
		return patchFile(ctx, repo, c, t, r, f)
	}
	side := t.Side
	if side == "" {
		side = "new"
	}
	rev, path := sideTarget(r, f, side)
	b, err := loadBody(ctx, repo, rev, path)
	if err != nil {
		return r, err
	}
	if c.Scope != "" {
		fp, err := fileFingerprint(ctx, repo, r, f, side, b)
		if err != nil {
			return r, err
		}
		if t.Expected != "" && fp != t.Expected {
			return r, problem{"source_changed"}
		}
		t.Expected = fp
		r.ContentDigest = collaboration.Hash(string(b.data))
	}
	start, end := t.Start, t.End
	if t.Anchor.Kind == "line" {
		start, end = t.Anchor.Line, t.Anchor.EndLine
		if t.Anchor.Worktree != "" && !t.PinLine {
			location := workingcommentread.Read(ctx, repo, map[string]collaboration.Anchor{"line": t.Anchor})["line"]
			switch location.Status {
			case "current":
				start, end = location.Line, location.End
			case "history":
				return r, fmt.Errorf("%w: %s", problem{"source_changed"}, location.Reason)
			case "pending":
				return r, fmt.Errorf("%w: %s", problem{"source_unavailable"}, location.Reason)
			default:
				return r, problem{"source_unavailable"}
			}
		}
	}
	lines, err := textLines(b.data)
	if err != nil {
		return r, err
	}
	hash := lineHash(lines, start, end)
	if t.Anchor.Kind == "line" && (hash == "" || hash != t.Anchor.Context) {
		return r, problem{"source_changed"}
	}
	r.Path, r.Side, r.Version, r.Object = path, side, rev, b.object
	r.Line, r.EndLine = start, end
	r.Reading = &ReadingFile{File: f, SourceOnly: !found || r.Old == r.New || f.Status == "?", fingerprint: t.Expected}
	if err := t.projectFileLines(&r, lines, start, end, around); err != nil {
		return r, err
	}
	sourceLine := !t.RequiresDiffLine()
	t.Path, t.Anchor = f.Path, collaboration.Anchor{}
	if found || c.Scope == "" {
		r.FileRef = &Reference{Target: t}
	}
	if c.Scope == "" && hash != "" {
		old, new := c.Old, c.New
		if !found {
			old, new, side = rev, rev, "new"
		}
		r.RootRef = lineReference(f.Path, side, old, new, rev, hash, start, end)
		r.RootRef.Target.SourceLine = sourceLine
	}
	return r, nil
}

func selectFile(files []gitread.File, path string) (gitread.File, bool, error) {
	var alias gitread.File
	matches := 0
	for _, file := range files {
		if file.Path == path {
			return file, true, nil
		}
		if file.OldPath == path {
			alias, matches = file, matches+1
		}
	}
	if matches > 1 {
		return alias, false, problem{"ambiguous_path"}
	}
	return alias, matches == 1, nil
}

func patchFile(ctx context.Context, repo *gitread.Repo, c gitread.Comparison, t Target, r Result, f gitread.File) (Result, error) {
	if f.Status == "?" {
		return r, problem{"capability_unavailable"}
	}
	if c.Scope != "" {
		before, err := fingerprint(ctx, repo, r, f)
		if err != nil {
			return r, err
		}
		if t.Expected != "" && before != t.Expected {
			return r, problem{"source_changed"}
		}
		t.Expected = before
	}
	data, err := repo.PatchContextWithin(ctx, c, f, false, readBudget)
	if err != nil {
		return r, err
	}
	if c.Scope != "" {
		after, err := fingerprint(ctx, repo, r, f)
		if err != nil {
			return r, err
		}
		if after != t.Expected {
			return r, problem{"source_changed"}
		}
	}
	if _, err := textLines(data); err != nil {
		return r, err
	}
	r.Path = f.Path
	r.Reading = &ReadingFile{File: f, fingerprint: t.Expected}
	if t.PagePatch {
		r.PatchData = data
		t.Patch, t.PagePatch = false, false
		r.FileRef = &Reference{Target: t}
		return r, nil
	}
	r.Patch = boundedText(string(data), automation.CLISourceBytes)
	remaining := r.Patch
	for i := 0; i < automation.CLISourceLines; i++ {
		_, tail, ok := strings.Cut(remaining, "\n")
		if !ok {
			remaining = ""
			break
		}
		remaining = tail
	}
	r.Patch = r.Patch[:len(r.Patch)-len(remaining)]
	r.Truncated = len(r.Patch) < len(data)
	t.Patch = false
	r.FileRef = &Reference{Target: t}
	return r, nil
}

// ValidateReading compares the complete mutable file identity after the
// reader has built its payload. The unchanged old side alone cannot verify
// a patch against a concurrently modified index or working tree.
func (r Result) ValidateReading(ctx context.Context, repo *gitread.Repo) error {
	if r.Scope == "" || r.Reading == nil || r.Reading.fingerprint == "" {
		return nil
	}
	if repo.Location() != r.Worktree || repo.Head != r.Head {
		return problem{"source_changed"}
	}
	c := gitread.Comparison{Old: r.Old, New: r.New, Scope: r.Scope}
	files, err := changedFiles(ctx, repo, c)
	if err != nil {
		return err
	}
	f, found, err := selectFile(files, r.Reading.File.Path)
	if err != nil || !found || f.Path != r.Reading.File.Path {
		return problem{"source_changed"}
	}
	actual, err := fingerprint(ctx, repo, r, f)
	if err != nil {
		return err
	}
	if actual != r.Reading.fingerprint {
		return problem{"source_changed"}
	}
	return verifyHead(ctx, repo)
}

func versionFile(ctx context.Context, repo *gitread.Repo, t Target, around int) (Result, error) {
	r := Result{Kind: "file", Path: t.Path, Version: strings.ToUpper(t.Version), Worktree: repo.Location(), Head: repo.Head,
		Line: t.Start, EndLine: t.End}
	if repo.Bare && t.Version != "head" {
		return r, problem{"capability_unavailable"}
	}
	rev := r.Version
	if t.Version == "head" {
		rev = repo.Head
		if t.FixedVersion != "" {
			rev = t.FixedVersion
		}
		r.Head = rev
	}
	if t.Version == "worktree" {
		if err := visibleWorktreeFile(ctx, repo, t.Path); err != nil {
			return r, err
		}
	}
	b, err := loadBody(ctx, repo, rev, t.Path)
	if err != nil {
		return r, err
	}
	if t.SourceDigest != "" && collaboration.Hash(string(b.data)) != t.SourceDigest {
		return r, problem{"source_changed"}
	}
	fp := collaboration.Hash(rev + "\x00" + b.mode + "\x00" + b.object + "\x00" + string(b.data))
	if t.Expected != "" && fp != t.Expected {
		return r, problem{"source_changed"}
	}
	r.Object = b.object
	if t.Version != "head" {
		r.ContentDigest = collaboration.Hash(string(b.data))
	}
	lines, err := textLines(b.data)
	if err == nil {
		err = t.projectFileLines(&r, lines, t.Start, t.End, around)
	}
	if err != nil {
		return r, err
	}
	if t.Version == "head" {
		t.FixedVersion = rev
		t.Worktree = repo.Location()
		if hash := lineHash(lines, t.Start, t.End); hash != "" {
			r.RootRef = lineReference(t.Path, "new", rev, rev, rev, hash, t.Start, t.End)
			r.RootRef.Target.SourceLine = true
		}
	} else {
		t.Expected, t.Worktree = fp, repo.Location()
	}
	r.FileRef = &Reference{Target: t}
	r.Reading = &ReadingFile{File: gitread.File{Path: t.Path, OldPath: t.Path}, SourceOnly: true}
	return r, nil
}

func lineReference(path, side, old, new, version, hash string, start, end int) *Reference {
	return &Reference{Anchor: collaboration.Anchor{Kind: "line", Path: path, Old: old, New: new, OID: version,
		Side: side, Line: start, EndLine: end, Context: hash}}
}

func visibleWorktreeFile(ctx context.Context, repo *gitread.Repo, path string) error {
	entry, err := repo.FileEntry(ctx, "INDEX", path)
	if err == nil {
		if entry.Mode != "100644" && entry.Mode != "100755" {
			return problem{"capability_unavailable"}
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	files, err := repo.Untracked(ctx)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Path == path {
			return nil
		}
	}
	return os.ErrNotExist
}

func textLines(data []byte) ([]string, error) {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, problem{"binary_or_non_utf8"}
	}
	if len(data) == 0 {
		return nil, nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n"), nil
}

func lineHash(lines []string, start, end int) string {
	if start < 1 || end < start || end > len(lines) || end-start >= automation.CLISourceLines {
		return ""
	}
	return collaboration.Hash(strings.Join(lines[start-1:end], "\n") + "\n")
}

func (t Target) projectFileLines(r *Result, lines []string, start, end, around int) error {
	r.TotalLines = len(lines)
	if t.LineLimit > 0 && start == 0 {
		return r.pageLines(lines, t.page())
	}
	return projectLines(r, lines, start, end, around)
}

func projectLines(r *Result, lines []string, start, end, around int) error {
	if start == 0 {
		start, end = 1, min(len(lines), automation.CLISourceLines)
		r.Truncated = end < len(lines)
	} else if start > len(lines) || end > len(lines) {
		return problem{"lines_unavailable"}
	}
	from, to := max(1, start-around), min(len(lines), end+around)
	if to-from+1 > automation.CLISourceLines {
		// Keep the requested lines first when trimming the surrounding window.
		extra := automation.CLISourceLines - (end - start + 1)
		from = max(from, start-extra/2)
		to = min(to, from+automation.CLISourceLines-1)
		r.Truncated = true
	}
	budget := automation.CLISourceBytes
	// A long neighbor must not consume the budget needed for the anchor.
	if from < start {
		room := budget
		for i := start; i <= end && room > 0; i++ {
			room -= len(lines[i-1]) + 1
		}
		first := start
		for first > from && room > len(lines[first-2]) {
			room -= len(lines[first-2]) + 1
			first--
		}
		r.Truncated = r.Truncated || first != from
		from = first
	}
	for i := from; i <= to; i++ {
		text := boundedText(lines[i-1], max(0, budget-1))
		r.Lines = append(r.Lines, Line{Number: i, Text: text})
		budget -= len(text) + 1
		r.PartialLine = len(text) < len(lines[i-1])
		if r.PartialLine || budget <= 0 && i < to {
			r.Truncated = true
			break
		}
	}
	return nil
}

func boundedText(value string, size int) string {
	if len(value) <= size {
		return value
	}
	for size > 0 && !utf8.RuneStart(value[size]) {
		size--
	}
	return value[:size]
}

// LineFingerprint uses the same Git line representation as a published anchor.
func LineFingerprint(text string, start, end int) string {
	lines, err := textLines([]byte(text))
	if err != nil {
		return ""
	}
	return lineHash(lines, start, end)
}
