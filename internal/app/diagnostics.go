package app

import "xggit/internal/stdreader"

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
	"xggit/internal/readingcontrol"
)

type diagnosticState struct {
	follow                                                   bool
	position                                                 stdwidgets.ListPosition
	readingVersion                                           uint64
	readingScene                                             string
	readerVersion, bodyFocusSerial                           uint64
	readerReveal                                             bool
	nativeReaderKey, nativeReaderSection, nativeReaderRecord string
	nativeReaderVersion                                      uint64

	lifetime                                    *diagnosticReadLifetime
	snapshotRun                                 string
	snapshotEpoch                               uint64
	snapshotComplete                            bool
	consoleEpoch, detailEpoch, followEpoch      uint64
	services                                    ui.Services
	servicesReady                               bool
	exportGeneration                            uint64
	liveJob                                     cmdexec.Slot
	restoreAnchor                               string
	listInitialized, listDrawn                  bool
	scroll                                      struct{ X, Y float32 }
	archived                                    []diagnostic.Entry
	lastPoll                                    time.Time
	lastArchivePoll                             time.Time
	archiveDirty                                bool
	archivePolicy                               diagnostic.Config
	query, taskRun                              string
	level                                       string
	taskID                                      uint64
	fromOperations                              bool
	detailSection                               string
	detailWrap                                  bool
	detailTexts                                 map[string]*readingcontrol.Text
	detailNotes                                 map[string]string
	viewCache                                   diagnosticViewCache
	archiveFilter                               diagnosticArchiveFilter
	liveCache                                   diagnosticLiveCache
	detailReading                               map[string]stdreader.ReadingState
	detailLoaded                                bool
	actionID                                    string
	detailOpen                                  bool
	detail                                      diagnostic.Entry
	open                                        bool
	entries                                     []gitread.Diagnostic
	captured                                    time.Time
	filter, source, repository, kind, operation string
	job                                         cmdexec.Slot
	failure                                     string
}

func diagnosticEntries(entries []gitread.Diagnostic, filter string) []gitread.Diagnostic {
	if filter != "仅异常" && filter != "正在运行" {
		return entries
	}
	var out []gitread.Diagnostic
	for _, e := range entries {
		if diagnosticResultMatches(e, filter) {
			out = append(out, e)
		}
	}
	return out
}
func diagnosticResultMatches(e diagnostic.Entry, filter string) bool {
	if filter == "正在运行" {
		return e.Result == "running"
	}
	if filter != "仅异常" {
		return true
	}
	return e.Result != "ok" && e.Result != "running" && e.Result != "canceled" && e.Result != "shutdown" && !(e.Kind != "app" && e.Result == "exit" && e.ExitCode == 1)
}
func diagnosticRepoKey(e diagnostic.Entry) string { return e.Repository + " @" + shortRun(e.Run) }
func shortRun(run string) string {
	if len(run) > 6 {
		return run[:6]
	}
	return run
}
func (a *App) filteredDiagnostics() []diagnostic.Entry {
	d := &a.diagnostic
	key := currentDiagnosticFilterKey(d)
	if d.viewCache.valid && d.viewCache.key == key {
		return d.viewCache.entries
	}
	out, incremental := a.incrementalDiagnostics(key)
	if !incremental {
		out = filterDiagnosticEntries(d.entries, key, diagnostic.ArchiveCapacity, false)
	}
	d.viewCache = diagnosticViewCache{valid: true, key: key, entries: out, rows: diagnosticTree(out)}
	return out
}

func currentDiagnosticFilterKey(d *diagnosticState) diagnosticFilterKey {
	return diagnosticFilterKey{input: diagnosticSliceIdentity(d.entries), count: len(d.entries), run: diagnostic.Default.Run(), filter: d.filter, source: d.source, repository: d.repository, kind: d.kind, operation: d.operation, query: d.query, level: d.level, action: d.actionID, taskRun: d.taskRun, taskID: d.taskID}
}

func filterDiagnosticEntries(entries []diagnostic.Entry, key diagnosticFilterKey, limit int, normalize bool) []diagnostic.Entry {
	return filterDiagnosticEntriesWithLookup(entries, key, limit, normalize, nil)
}

type diagnosticLookup func(diagnosticIdentity) (diagnostic.Entry, bool)

func filterDiagnosticEntriesWithLookup(entries []diagnostic.Entry, key diagnosticFilterKey, limit int, normalize bool, lookup diagnosticLookup) []diagnostic.Entry {
	run := key.run
	previous := key.previous
	for i := len(entries) - 1; key.source == "上次运行" && !key.previousSet && i >= 0; i-- {
		if entries[i].Run != run {
			previous = entries[i].Run
			break
		}
	}
	byID := map[diagnosticIdentity]diagnostic.Entry{}
	if lookup == nil && (key.operation != "" || key.taskID != 0) {
		for _, e := range entries {
			byID[diagnosticIdentity{e.Run, e.ID}] = e
		}
		lookup = func(id diagnosticIdentity) (diagnostic.Entry, bool) { e, ok := byID[id]; return e, ok }
	}
	belongs := func(e diagnostic.Entry) bool {
		// An operation filter includes its descendant Git calls and preview tasks.
		for depth := 0; depth < 32; depth++ {
			if key.taskID != 0 && e.ID == key.taskID && e.Run == key.taskRun || key.taskID == 0 && e.Kind == "app" && e.Operation == key.operation {
				return true
			}
			if e.Parent == 0 {
				break
			}
			parent, ok := lookup(diagnosticIdentity{e.Run, e.Parent})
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
		if key.level != "" && key.level != "全部级别" && diagnostic.Level(e) != key.level {
			continue
		}
		if key.action != "" && e.ActionID != key.action {
			continue
		}
		if key.source == "本次运行" && e.Run != run || key.source == "上次运行" && e.Run != previous {
			continue
		}
		if key.repository != "" && diagnosticRepoKey(e) != key.repository {
			continue
		}
		if key.kind == "应用任务" && e.Kind != "app" || key.kind == "Git 调用" && e.Kind != "git" {
			continue
		}
		if (key.operation != "" || key.taskID != 0) && !belongs(e) {
			continue
		}
		if needle != "" {
			var matches bool
			matches, scratch = diagnosticTextMatches(e, needle, scratch)
			if !matches {
				continue
			}
		}
		if !diagnosticResultMatches(e, key.filter) {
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
func (a *App) diagnosticCapabilities() string {
	s := a.current()
	if s == nil || s.repo == nil {
		return a.tr("尚无仓库能力信息")
	}
	r := s.repo
	partial := fmt.Sprint(r.Capabilities.PartialClone)
	if !r.Capabilities.PartialCloneKnown {
		partial = "unknown"
	}
	token := gitread.DiagnosticRepository(r.Path)
	if token == "" {
		token = "unrecorded"
	}
	return fmt.Sprintf("%s · %s · %s · bare=%t · shallow=%t · partial=%s", token, r.Capabilities.GitVersion, r.Capabilities.ObjectFormat, r.Bare, r.Shallow, partial)
}
func (a *App) diagnosticReport() string {
	return a.diagnosticReportHeader() + diagnostic.ExportText(a.filteredDiagnostics(), a.diagnostic.captured)
}
func (a *App) diagnosticReportHeader() string {
	return fmt.Sprintf("xggit diagnostics / %s %s / %s\nCurrent session: %s\nCurrent repository: %s\nPolicy: %+v; latest %d spans in console. Best effort; detailed records may contain Git arguments and content. Exit 1 may mean no match. Older unfinished spans are interrupted, not proof of a crash.\nStorage: %+v\n\n", runtime.GOOS, runtime.GOARCH, a.diagnostic.captured.Format(time.RFC3339), diagnostic.Default.Run(), a.diagnosticCapabilities(), diagnostic.Default.Config(), diagnostic.ArchiveCapacity, diagnostic.Default.Status())
}
