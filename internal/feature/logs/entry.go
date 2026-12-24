package logs

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"xggit/internal/diagnostic"
	"xggit/internal/logconsole"
)

// Key names one record in commands and answers.
func Key(e diagnostic.Entry) string { return fmt.Sprintf("%s/%d", e.Run, e.ID) }

type identity struct {
	run string
	id  uint64
}

func identify(e diagnostic.Entry) identity { return identity{e.Run, e.ID} }

func repositoryKey(e diagnostic.Entry) string { return e.Repository + " @" + shortRun(e.Run) }

func shortRun(run string) string {
	if len(run) > 6 {
		return run[:6]
	}
	return run
}

// first identifies a published list, which is replaced and never changed.
func first(entries []diagnostic.Entry) *diagnostic.Entry {
	if len(entries) == 0 {
		return nil
	}
	return &entries[0]
}

// abnormal leaves out the exit code that Git uses for "nothing found".
func abnormal(e diagnostic.Entry) bool {
	return e.Result != "ok" && e.Result != "running" && e.Result != "canceled" && e.Result != "shutdown" && !(e.Kind != "app" && e.Result == "exit" && e.ExitCode == 1)
}

func resultMatches(e diagnostic.Entry, result string) bool {
	switch result {
	case "running":
		return e.Result == "running"
	case "abnormal":
		return abnormal(e)
	}
	return true
}

// row is one line of the list. A record whose parent is no longer kept or not
// shown is a root.
type row struct {
	entry diagnostic.Entry
	depth int
}

// tree orders records below their parents. Each is shown once, even when an
// archive has been damaged and parents form a circle.
func tree(entries []diagnostic.Entry) []row {
	byKey := map[string]bool{}
	children := map[string][]diagnostic.Entry{}
	for _, e := range entries {
		byKey[Key(e)] = true
	}
	roots := []diagnostic.Entry{}
	for _, e := range entries {
		parent := Key(diagnostic.Entry{Run: e.Run, ID: e.Parent})
		if e.Parent != 0 && e.Parent != e.ID && byKey[parent] {
			children[parent] = append(children[parent], e)
		} else {
			roots = append(roots, e)
		}
	}
	rows := []row{}
	seen := map[string]bool{}
	var visit func(diagnostic.Entry, int)
	visit = func(e diagnostic.Entry, depth int) {
		key := Key(e)
		if seen[key] {
			return
		}
		seen[key] = true
		rows = append(rows, row{e, min(depth, 8)})
		for _, child := range children[key] {
			visit(child, depth+1)
		}
	}
	for _, e := range roots {
		visit(e, 0)
	}
	for _, e := range entries {
		visit(e, 0)
	}
	return rows
}

func duration(e diagnostic.Entry, now time.Time) string {
	if e.Result == "interrupted" || e.Result == "unobserved" {
		return "—"
	}
	d := e.Duration
	if e.Result == "running" {
		d = max(0, now.Sub(e.Started))
	}
	return diagnostic.DurationText(d)
}

func status(e diagnostic.Entry, t func(string) string) string {
	if e.Result == "exit" {
		return fmt.Sprintf("exit %d", e.ExitCode)
	}
	labels := map[string]string{"ok": "已完成", "running": "进行中", "canceled": "已取消", "timeout": "读取超时", "interrupted": "中断", "shutdown": "中断", "unobserved": "完成情况未知", "error": "失败"}
	if text := labels[e.Result]; text != "" {
		return t(text)
	}
	return e.Result
}

// conditions are what a list of records is chosen by. The list they were
// applied to is part of them, so equal conditions give equal results.
type conditions struct {
	input                                                                  *diagnostic.Entry
	count                                                                  int
	run, result, source, repository, kind, operation, query, level, action string
	task                                                                   identity
	previous                                                               string
	previousSet                                                            bool
}

func conditionsOf(c logconsole.State, entries []diagnostic.Entry, run string) conditions {
	k := conditions{input: first(entries), count: len(entries), run: run, result: c.Result, source: c.Source, repository: c.Repository, kind: c.Kind, operation: c.Operation, query: c.Query, level: c.Level, action: c.Action}
	k.task.run, k.task.id = splitKey(c.Task)
	return k
}

type lookup func(identity) (diagnostic.Entry, bool)

func filter(entries []diagnostic.Entry, key conditions, limit int, normalize bool) []diagnostic.Entry {
	return filterWithLookup(entries, key, limit, normalize, nil)
}

func filterWithLookup(entries []diagnostic.Entry, key conditions, limit int, normalize bool, find lookup) []diagnostic.Entry {
	run := key.run
	previous := key.previous
	for i := len(entries) - 1; key.source == "previous" && !key.previousSet && i >= 0; i-- {
		if entries[i].Run != run {
			previous = entries[i].Run
			break
		}
	}
	if find == nil && (key.operation != "" || key.task.id != 0) {
		byID := map[identity]diagnostic.Entry{}
		for _, e := range entries {
			byID[identify(e)] = e
		}
		find = func(id identity) (diagnostic.Entry, bool) { e, ok := byID[id]; return e, ok }
	}
	belongs := func(e diagnostic.Entry) bool {
		// An operation filter includes its descendant Git calls and preview tasks.
		for depth := 0; depth < 32; depth++ {
			if key.task.id != 0 && identify(e) == key.task || key.task.id == 0 && e.Kind == "app" && e.Operation == key.operation {
				return true
			}
			if e.Parent == 0 {
				break
			}
			parent, ok := find(identity{e.Run, e.Parent})
			if !ok {
				break
			}
			e = parent
		}
		return false
	}
	out := make([]diagnostic.Entry, 0, min(limit, len(entries)))
	needle := strings.ToLower(strings.TrimSpace(key.query))
	var scratch []byte
	// Apply every predicate before counting a match, including old rare matches.
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if normalize && e.Result == "running" {
			if e.Run != run {
				e.Result = "interrupted"
			} else {
				e.Result = "unobserved"
			}
		}
		if key.level != "" && key.level != "all" && diagnostic.Level(e) != key.level {
			continue
		}
		if key.action != "" && e.ActionID != key.action {
			continue
		}
		if key.source == "current" && e.Run != run || key.source == "previous" && e.Run != previous {
			continue
		}
		if key.repository != "" && repositoryKey(e) != key.repository {
			continue
		}
		if key.kind == "app" && e.Kind != "app" || key.kind == "git" && e.Kind != "git" {
			continue
		}
		if (key.operation != "" || key.task.id != 0) && !belongs(e) {
			continue
		}
		if needle != "" {
			var matches bool
			matches, scratch = textMatches(e, needle, scratch)
			if !matches {
				continue
			}
		}
		if !resultMatches(e, key.result) {
			continue
		}
		out = append(out, e)
		if len(out) == limit {
			break
		}
	}
	slices.Reverse(out)
	return out
}
