package cli

import (
	"slices"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filelist"
	"xggit/internal/workspacesnapshot"
)

// PageDirectory borrows only positions and identities. The host keeps the
// actual native workspace and resolves both indices on the same UI turn.
type PageDirectory struct {
	Repositories int
	Selected     int
	Current      func(int) int
	Allowed      func(int) bool
	Count        func(int) int
	ID           func(int, int) string
}

// Do not inspect page identities until their repository is permitted.
func (d PageDirectory) ResolvePage(id string) (int, int, string) {
	if id == "" {
		i := d.Selected
		if i < 0 || i >= d.Repositories {
			return -1, -1, "unavailable"
		}
		if j := d.Current(i); j >= 0 && d.Allowed(i) {
			return i, j, "ready"
		}
		return -1, -1, "inaccessible"
	}
	for i := range d.Repositories {
		if !d.Allowed(i) {
			continue
		}
		for j := range d.Count(i) {
			if d.ID(i, j) == id {
				return i, j, "ready"
			}
		}
	}
	return -1, -1, "inaccessible"
}

type ViewVersion struct {
	Scene, Document                   string
	Preview                           int
	Side, Commit                      string
	Selection                         uint64
	Row                               int
	File, Detail, History             JobVersion
	Pending                           bool
	Generation                        uint64
	Options                           filelist.Options
	Todo                              string
	Steering                          uint64
	DetailsHidden, FilesHidden, Modal bool
}
type JobVersion struct {
	Seq  uint64
	Busy bool
}

func VersionOf(s cmdexec.LoadStatus) JobVersion { return JobVersion{s.Seq, s.Busy} }

// Relative navigation must not survive a table-only change. File generation
// and options include folder arrivals. Scrolling keeps the existing order.
func (v ViewVersion) Token(rows string) string {
	return cmdkernel.Key([]any{v.Scene, v.Document, v.Preview, v.Side, v.Commit, v.Selection, rows, v.Row,
		v.File.Seq, v.File.Busy, v.Detail.Seq, v.Detail.Busy, v.History.Seq, v.History.Busy, v.Pending,
		v.Generation, v.Options, v.Todo, v.Steering, v.DetailsHidden, v.FilesHidden, v.Modal})
}

// Use the table the user sees. A temporary comparison on a history page
// takes precedence and must not read the hidden graph.
func ViewRows(comparison, history bool, compareKey, historyKey func() string) string {
	if comparison {
		return compareKey()
	}
	if history {
		return historyKey()
	}
	return ""
}

func ComparisonRows(rows string, find workspacesnapshot.AppListFind, visiting bool) string {
	return cmdkernel.Key([]any{rows, find, visiting})
}

func NewView[W any](req automation.Request, status string) View[W] {
	return View[W]{SchemaVersion: 1, Instance: req.Instance, Run: req.Run, Readiness: status, Selection: []ViewTarget{}}
}

type ViewReading struct {
	Pending, Loading, Source, Diff, Hidden, Todo bool
	DisplayPath, DisplayCommit                   string
	Commit, Old, New, Scope                      string
}

// The displayed document can lag behind the highlighted list row. Never use
// the path of one as the identity of the other.
func (v *View[W]) ProjectReading(r ViewReading, displayed func() ViewTarget, highlighted func() string) {
	if (!r.Pending || r.Loading) && (r.Source || r.Diff || r.DisplayPath != "" || r.DisplayCommit != "") && !r.Hidden {
		target := displayed()
		v.Displayed = &target
	}
	if !r.Todo {
		v.Selected = &ViewTarget{Kind: "file", Path: highlighted(), Commit: r.Commit, Old: r.Old, New: r.New, Scope: r.Scope}
	}
}
func (v *View[W]) ProjectDiscussion(selected string, number func(string, string, string) uint64) {
	kind, id := "todo", selected
	if thread := ThreadIDFromEntry(selected); thread != "" {
		kind, id = "thread", thread
	}
	if n := number(v.Repository, kind, id); n != 0 {
		v.Selected = &ViewTarget{Kind: kind, Ref: (Object{Kind: kind, Space: v.Repository, ID: id, Number: n}).Ref(v.Instance)}
	}
	v.Displayed = v.Selected
}

func (v *View[W]) ProjectStatus(unavailable, pending bool, history, detail, file cmdexec.LoadStatus, refreshing, restoring func() bool) {
	flags := Readiness{Unavailable: unavailable,
		Pending:   history.Busy || detail.Busy || file.Busy || pending || refreshing(),
		Failed:    history.Err != "" || detail.Err != "" || file.Err != "",
		Restoring: restoring(),
	}
	v.Readiness, v.Reason = flags.Status(v.Readiness)
}

func (v *View[W]) ProjectSelection(include []string, enabled, hidden bool, selection, regions func() []ViewTarget) {
	if v.CanReadSelection(enabled, hidden) {
		v.Selection = selection()
	}
	if v.CanReadTargets(include) {
		v.Targets = append(regions(), v.Selection...)
	}
}
func (v *View[W]) ProjectPanels(include []string, filesHidden, detailsHidden, todo, discussion bool) {
	if slices.Contains(include, "panels") {
		v.Panels = map[string]bool{"fileList": !filesHidden && !detailsHidden && !todo, "details": !detailsHidden, "todo": todo, "discussion": discussion}
	}
}
func Focus(modal bool, reader func() (string, bool)) string {
	if modal {
		return "panel"
	}
	if kind, focused := reader(); focused {
		return kind
	}
	return ""
}
func (v *View[W]) ProjectFocus(include []string, focus func() string) {
	if slices.Contains(include, "focus") && v.View != "" {
		v.Focus = focus()
	}
}

// ContextPage uses the first repository with this exact identity. A
// context ticket cannot fall through to the same page ID in another tab.
func (d PageDirectory) ContextPage(id string) (int, int) {
	for i := range d.Repositories {
		if !d.Allowed(i) {
			continue
		}
		for j := range d.Count(i) {
			if d.ID(i, j) == id {
				return i, j
			}
		}
		break
	}
	return -1, -1
}
