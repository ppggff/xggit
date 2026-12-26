package cli

import (
	"strings"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/sourceread"
)

func (s TodoScope) FindTodoItem(todo collaboration.Todo, ref string) (collaboration.TodoItem, bool) {
	if s.State.Todos[todo.ID].Space != todo.Space || todo.ID == "" {
		return collaboration.TodoItem{}, false
	}
	value := ref
	if strings.Contains(ref, ":") {
		var ok bool
		value, ok = strings.CutPrefix(ref, "xggit:"+s.Instance+":"+todo.Space+":todo-item:")
		if !ok {
			return collaboration.TodoItem{}, false
		}
	}
	n := MarkNumber(value)
	for _, item := range todo.Items {
		if n != 0 && item.PublicNumber == n {
			return item, true
		}
	}
	return collaboration.TodoItem{}, false
}

func TodoSource(identity string, t sourceread.Target) collaboration.TodoSource {
	anchor := t.Anchor
	anchor.Patch, anchor.Snapshot, anchor.Todo = "", "", ""
	q := collaboration.TodoSource{Anchor: anchor, Identity: identity, Commit: t.Commit, Old: t.Old, New: t.New,
		Path: t.Path, Side: t.Side, Scope: t.Scope, Version: t.Version, Worktree: t.Worktree,
		Expected: t.Expected, FixedVersion: t.FixedVersion, SourceDigest: t.SourceDigest, PinLine: t.PinLine,
		Parent: t.Parent, Start: t.Start, End: t.End}
	if t.WorktreeHead != nil {
		q.HasWorktreeHead, q.WorktreeHead = true, *t.WorktreeHead
	}
	return q
}

func SavedTodoTarget(q collaboration.TodoSource) sourceread.Target {
	t := sourceread.Target{GitRequest: automation.GitRequest{Commit: q.Commit, Old: q.Old, New: q.New, Path: q.Path,
		Side: q.Side, Scope: q.Scope, Version: q.Version, Worktree: q.Worktree, Parent: q.Parent, Start: q.Start, End: q.End},
		Anchor: q.Anchor, Expected: q.Expected, FixedVersion: q.FixedVersion, SourceDigest: q.SourceDigest, PinLine: q.PinLine}
	if q.HasWorktreeHead {
		t.WorktreeHead = &q.WorktreeHead
	}
	return t
}
