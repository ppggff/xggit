package cli

import (
	"fmt"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

const ContextBytes = 32 << 10

const ContextLines = 200

func ContextUTF8(text string) string { return strings.ToValidUTF8(text, "?") }

func ContextLabel(text string) string {
	if len(text) > 1024 {
		text = ContextUTF8(text[:1024])
	}
	return text
}

func ContextStringWindow(text string, start, count int) (string, int, int, bool) {
	total := 1
	from, to := -1, len(text)
	line := 1
	if start == 1 {
		from = 0
	}
	for i := 0; i < len(text); i++ {
		if text[i] != '\n' {
			continue
		}
		total++
		line++
		if line == start {
			from = i + 1
		}
		if line == start+count {
			to = i
		}
	}
	if from < 0 {
		return "", total, start - 1, false
	}
	limit := min(to, from+ContextBytes)
	part := ContextUTF8(text[from:limit])
	return part, total, start + strings.Count(part, "\n"), limit < to
}

// Text is a read-only view of a snapshot which the host has already installed.
type Text interface {
	LineCount() int
	LineStart(int) int
	LineEnd(int) int
	Slice(int, int) string
}
type Side struct{ Revision, Path string }
type Context struct {
	Instance, File, Revision, Path, Scope    string
	Ready, ContentRead                       bool
	Old, New                                 Side
	Version, History, Detail, FileGeneration uint64
	Comparison                               gitread.Comparison
	Commit                                   gitread.Commit
}

// A summary may name published sources with content access switched off.
// Never include the selected text until permission, readiness and revision match.
func ProjectContext(req automation.Request, v Context, buffer func(string) Text) automation.Response {
	available := []string{}
	ready := v.Ready
	buffers := []any{}
	if ready {
		if v.Commit.OID != "" {
			available = append(available, "commit")
		}
		for _, kind := range []string{"file", "diff-old", "diff-new"} {
			if b := buffer(kind); b != nil {
				available = append(available, kind)
				buffers = append(buffers, struct {
					Kind, Identity string
					Version        uint64
				}{kind, fmt.Sprintf("body:%d:%s", v.Version, kind), 0})
			}
		}
	}
	sources := map[string]any{"commit": map[string]string{"revision": v.Commit.OID}, "file": map[string]string{"revision": v.Revision, "path": v.Path}}
	sources["diff-old"] = map[string]string{"revision": v.Old.Revision, "path": v.Old.Path}
	sources["diff-new"] = map[string]string{"revision": v.New.Revision, "path": v.New.Path}
	key := cmdkernel.Key(map[string]any{"run": req.Run, "repository": req.Repository, "page": req.Page, "pageInstance": v.Instance, "commit": v.Commit.OID, "file": v.File, "sources": sources, "scope": v.Scope, "comparison": v.Comparison, "history": v.History, "detail": v.Detail, "fileGeneration": v.FileGeneration, "ready": ready, "buffers": buffers})

	descriptor := map[string]any{"run": req.Run, "repository": req.Repository, "page": req.Page, "revision": key, "ready": ready, "commit": v.Commit.OID, "file": v.File, "sourceRevision": v.Revision, "sourcePath": v.Path, "comparison": v.Comparison, "textIsUntrusted": true, "sources": sources, "snapshotOnly": true, "available": available, "contentRead": v.ContentRead, "maxLines": ContextLines, "maxBytes": ContextBytes, "readOnly": true}
	if req.Kind == "summary" {
		return Response(descriptor, true)
	}
	if !v.ContentRead {
		return Error("context_disabled")
	}
	if !ready {
		return Error("context_not_ready")
	}
	if req.Revision != key {
		return Error("stale_context")
	}
	start, count := req.StartLine, req.LineCount
	if start == 0 {
		start = 1
	}
	if count == 0 {
		count = 80
	}
	descriptor["kind"] = req.Kind
	source := sources[req.Kind].(map[string]string)
	descriptor["sourceRevision"], descriptor["sourcePath"] = source["revision"], source["path"]
	if req.Kind == "commit" {
		if v.Commit.OID == "" {
			return Error("context_unavailable")
		}
		// The message is windowed too: no unbounded metadata copied into the result.
		text, total, last, limited := ContextStringWindow(v.Commit.Message, start, count)
		if start > total {
			return Error("line_out_of_range")
		}
		id := v.Commit.Identity()
		descriptor["commitInfo"] = map[string]any{"oid": v.Commit.OID, "author": ContextLabel(v.Commit.Author), "email": ContextLabel(id.Email), "committer": ContextLabel(id.Committer), "committerEmail": ContextLabel(id.CommitterEmail), "authorTime": v.Commit.Time, "commitTime": id.CommitTime}
		descriptor["text"], descriptor["totalLines"], descriptor["startLine"], descriptor["endLine"], descriptor["truncated"] = text, total, start, last, limited
		descriptor["hasMore"] = last < total || limited
		return Response(descriptor, true)
	}
	snapshot := buffer(req.Kind)
	if snapshot == nil {
		return Error("context_unavailable")
	}

	total := snapshot.LineCount()
	if start > total {
		return Error("line_out_of_range")
	}
	end := min(total, start+count-1)
	from := snapshot.LineStart(start - 1)
	to := snapshot.LineEnd(end - 1)
	limit := min(to, from+ContextBytes)
	text := ContextUTF8(snapshot.Slice(from, limit))
	truncated := limit < to
	last := start + strings.Count(text, "\n")
	descriptor["text"], descriptor["totalLines"], descriptor["startLine"], descriptor["endLine"], descriptor["truncated"] = text, total, start, last, truncated
	descriptor["hasMore"] = last < total || truncated
	descriptor["normalizedLineEndings"] = true
	return Response(descriptor, true)
}

func CheckContext(req automation.Request, run func() string) automation.Response {
	if err := automation.Validate(req); err != nil {
		return Error("invalid_arguments")
	}
	if req.Run != run() {
		return Error("stale_run")
	}
	return automation.Response{}
}

func ContextReady(selected, loading bool, history, detail, file cmdexec.LoadStatus, restoring func() bool) bool {
	return !selected && !loading && !history.Busy && !detail.Busy && !file.Busy && history.Err == "" && detail.Err == "" && file.Err == "" && !restoring()
}
