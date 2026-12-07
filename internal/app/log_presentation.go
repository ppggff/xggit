package app

import "xggit/internal/stdreader"

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/diagnostic"
)

func diagnosticKey(e diagnostic.Entry) string { return fmt.Sprintf("%s/%d", e.Run, e.ID) }

// Parents may have rotated out. Only attach to retained parents in this view;
// a visited set protects malformed archives from cycles and duplicate rows.
type diagnosticRow struct {
	entry diagnostic.Entry
	depth int
}

type diagnosticIdentity struct {
	run string
	id  uint64
}
type diagnosticFilterKey struct {
	input                                                                           *diagnostic.Entry
	count                                                                           int
	run, filter, source, repository, kind, operation, query, level, action, taskRun string
	taskID                                                                          uint64
	previous                                                                        string
	previousSet                                                                     bool
}
type diagnosticViewCache struct {
	valid   bool
	key     diagnosticFilterKey
	entries []diagnostic.Entry
	rows    []diagnosticRow
}

// An unchanged live poll must not reconstruct the retained archive or reset UI
// caches. Only one immutable memory snapshot and merged result are retained.
type diagnosticLiveCache struct {
	base            *diagnosticArchiveBase
	archive         *diagnostic.Entry
	archiveCount    int
	run             string
	previous        string
	memory, entries []diagnostic.Entry
}

func diagnosticSliceIdentity(entries []diagnostic.Entry) *diagnostic.Entry {
	if len(entries) == 0 {
		return nil
	}
	return &entries[0]
}

// Published diagnostic snapshots are immutable and replaced, never modified in
// place. This caches only one derived view; filter edits and each live snapshot
// invalidate it. It never enters preferences, session JSON or the state token.
func (a *App) diagnosticRows() []diagnosticRow {
	a.filteredDiagnostics()
	return a.diagnostic.viewCache.rows
}

func diagnosticTree(entries []diagnostic.Entry) []diagnosticRow {
	byKey := map[string]bool{}
	children := map[string][]diagnostic.Entry{}
	for _, e := range entries {
		byKey[diagnosticKey(e)] = true
	}
	roots := []diagnostic.Entry{}
	for _, e := range entries {
		parent := diagnosticKey(diagnostic.Entry{Run: e.Run, ID: e.Parent})
		if e.Parent != 0 && e.Parent != e.ID && byKey[parent] {
			children[parent] = append(children[parent], e)
		} else {
			roots = append(roots, e)
		}
	}
	rows := []diagnosticRow{}
	seen := map[string]bool{}
	var visit func(diagnostic.Entry, int)
	visit = func(e diagnostic.Entry, depth int) {
		key := diagnosticKey(e)
		if seen[key] {
			return
		}
		seen[key] = true
		rows = append(rows, diagnosticRow{e, min(depth, 8)})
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
func diagnosticDuration(e diagnostic.Entry, now time.Time) string {
	if e.Result == "interrupted" || e.Result == "unobserved" {
		return "—"
	}
	duration := e.Duration
	if e.Result == "running" {
		duration = max(0, now.Sub(e.Started))
	}
	if duration >= time.Second {
		return fmt.Sprintf("%.2f s", duration.Seconds())
	}
	return fmt.Sprintf("%.1f ms", float64(duration.Microseconds())/1000)
}
func diagnosticStatus(e diagnostic.Entry, locale string) string {
	if e.Result == "exit" {
		return fmt.Sprintf("exit %d", e.ExitCode)
	}
	labels := map[string]string{"ok": "已完成", "running": "进行中", "canceled": "已取消", "timeout": "读取超时", "interrupted": "中断", "shutdown": "中断", "unobserved": "完成情况未知", "error": "失败"}
	if text := labels[e.Result]; text != "" {
		return localize(locale, text)
	}
	return e.Result
}
func logColor(t *ui.Theme, kind string) ui.Color {
	light := map[string]string{"info": "#124570", "success": "#0c5028", "warn": "#653600", "error": "#81202e"}
	dark := map[string]string{"info": "#add4ff", "success": "#98e9be", "warn": "#ffdc9c", "error": "#ffb4bb"}
	colors := light
	if t.Dark {
		colors = dark
	}
	if color := colors[kind]; color != "" {
		return ui.Hex(color)
	}
	return t.TextMuted
}
func diagnosticColor(c *ui.Context, e diagnostic.Entry) ui.Color {
	switch diagnostic.Level(e) {
	case "ERROR":
		return logColor(c.Theme(), "error")
	case "WARN":
		return logColor(c.Theme(), "warn")
	}
	if e.Result == "running" {
		return logColor(c.Theme(), "info")
	}
	if e.Result == "ok" {
		return logColor(c.Theme(), "success")
	}
	return c.Theme().TextMuted
}

// Only identities and reading state are persisted; command bodies remain in the
// diagnostic store under its existing retention and capture policy.
type savedLogView struct {
	Present        bool
	Query, TaskRun string
	Level          string
	TaskID         uint64
	FromOperations bool
	Position       stdwidgets.ListPosition
	Anchor         string
	Follow         bool
	DetailOpen     bool
	DetailRun      string
	DetailID       uint64
	Section        string
	Wrap           bool
	Reading        map[string]stdreader.ReadingState
}

func (a *App) snapshotLogView() savedLogView {
	d := &a.diagnostic
	native := a.diagnosticConsoleReadingValue()
	v := savedLogView{Level: d.level, Present: true, Query: d.query, TaskRun: d.taskRun, TaskID: d.taskID, FromOperations: d.fromOperations, Position: native.Position, Anchor: native.Anchor, Follow: d.follow, DetailOpen: d.detailOpen, DetailRun: d.detail.Run, DetailID: d.detail.ID, Section: d.detailSection, Wrap: d.detailWrap, Reading: map[string]stdreader.ReadingState{}}
	rows := a.diagnosticRows()
	if v.Anchor == "" && v.Position.Row >= 0 && v.Position.Row < len(rows) {
		v.Anchor = diagnosticKey(rows[v.Position.Row].entry)
	}
	for key, state := range d.detailReading {
		v.Reading[key] = *cloneCommandReading(&state)
	}
	for key := range d.detailTexts {
		reading := a.diagnosticBodyReadingValue(key)
		v.Reading[key] = *cloneCommandReading(&reading)
	}
	return v
}
func (a *App) restoreLogView(v savedLogView) {
	if !v.Present {
		return
	}
	d := &a.diagnostic
	d.consoleEpoch++
	d.detailEpoch++
	d.detailTexts, d.detailNotes = nil, nil
	d.detailLoaded = false
	d.level = v.Level
	d.query = v.Query
	d.taskRun = v.TaskRun
	d.taskID = v.TaskID
	d.fromOperations = v.FromOperations
	d.listInitialized = true
	d.follow = v.Follow
	d.position = v.Position
	d.readingVersion++
	d.readerVersion++
	d.readerReveal = false
	d.bodyFocusSerial = 0
	d.nativeReaderKey = ""
	d.restoreAnchor = v.Anchor
	d.detailOpen = v.DetailOpen
	d.detail = diagnostic.Entry{ID: v.DetailID, Run: v.DetailRun}
	d.detailSection = v.Section
	d.detailWrap = v.Wrap
	d.detailReading = map[string]stdreader.ReadingState{}
	for key, state := range v.Reading {
		d.detailReading[key] = *cloneCommandReading(&state)
	}
}
