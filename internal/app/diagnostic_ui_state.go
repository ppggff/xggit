package app

import "xggit/internal/stdreader"

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"xggit/internal/diagnostic"
)

type UIDiagnosticRecord struct {
	Key        string `json:"key"`
	Parent     string `json:"parent,omitempty"`
	Repository string `json:"repository"`
	Kind       string `json:"kind"`
	Operation  string `json:"operation"`
	Action     string `json:"action,omitempty"`
	Level      string `json:"level"`
	Result     string `json:"result"`
	HasDetail  bool   `json:"hasDetail"`
}
type UIDiagnosticFind struct {
	Open          bool   `json:"open"`
	Query         string `json:"query"`
	CaseSensitive bool   `json:"caseSensitive"`
	WholeWord     bool   `json:"wholeWord"`
	Regexp        bool   `json:"regexp"`
	InSelection   bool   `json:"inSelection"`
	Matches       int    `json:"matches"`
	Current       int    `json:"current"`
	Error         string `json:"error,omitempty"`
}
type UIDiagnosticDetail struct {
	Open      bool             `json:"open"`
	Key       string           `json:"key,omitempty"`
	Loaded    bool             `json:"loaded"`
	HasDetail bool             `json:"hasDetail"`
	Section   string           `json:"section"`
	Wrap      bool             `json:"wrap"`
	Find      UIDiagnosticFind `json:"find"`
}
type UIDiagnosticState struct {
	Watching          bool                  `json:"watching"`
	ReadCancelToken   string                `json:"readCancelToken"`
	ExportCancelToken string                `json:"exportCancelToken"`
	Snapshot          UIDiagnosticSnapshot  `json:"snapshot"`
	Token             string                `json:"token"`
	Open              bool                  `json:"open"`
	Source            string                `json:"source"`
	Kind              string                `json:"kind"`
	Result            string                `json:"result"`
	Level             string                `json:"level"`
	Query             string                `json:"query"`
	Repository        string                `json:"repository"`
	Operation         string                `json:"operation"`
	Action            string                `json:"action"`
	Task              string                `json:"task"`
	FromOperations    bool                  `json:"fromOperations"`
	Follow            bool                  `json:"follow"`
	Following         bool                  `json:"following"`
	Loading           bool                  `json:"loading"`
	Exporting         bool                  `json:"exporting"`
	Error             string                `json:"error,omitempty"`
	Retained          int                   `json:"retainedCount"`
	Visible           int                   `json:"visibleCount"`
	Limit             int                   `json:"visibleLimit"`
	Records           []UIDiagnosticRecord  `json:"records"`
	Detail            UIDiagnosticDetail    `json:"detail"`
	Policy            diagnostic.Config     `json:"policy"`
	Storage           diagnostic.DiskStatus `json:"storage"`
}

// Snapshot describes actual installed reading, independently of a pending job.
// It contains no record bodies or writable Store capability.
type UIDiagnosticSnapshot struct {
	StoreRun string `json:"storeRun"`
	Version  uint64 `json:"version"`
	Complete bool   `json:"complete"`
	Captured string `json:"captured"`
}

func (a *App) diagnosticUIState() UIDiagnosticState {
	d := &a.diagnostic
	v := UIDiagnosticState{Token: a.diagnosticConsoleToken(), Open: d.open, Source: diagnosticSourceID(d.source), Kind: diagnosticKindID(d.kind), Result: diagnosticResultID(d.filter), Level: diagnosticLevelID(d.level), Query: d.query, Repository: d.repository, Operation: d.operation, Action: d.actionID, FromOperations: d.fromOperations, Follow: d.follow, Following: d.follow, Loading: d.job.busy || d.liveJob.busy, Exporting: a.diagnosticExportOwned(), Error: d.failure, Retained: len(d.entries), Limit: diagnostic.ArchiveCapacity, Records: []UIDiagnosticRecord{}, Policy: diagnostic.Default.Config(), Storage: diagnostic.Default.Status()}
	v.Watching = a.diagnosticLifetimeCurrent(d.lifetime)
	v.ReadCancelToken, v.ExportCancelToken = a.diagnosticCancelToken("read"), a.diagnosticCancelToken("export")
	v.Snapshot = UIDiagnosticSnapshot{StoreRun: d.snapshotRun, Version: d.snapshotEpoch, Complete: d.snapshotComplete}
	if !d.captured.IsZero() {
		v.Snapshot.Captured = d.captured.Format(time.RFC3339Nano)
	}
	if d.listDrawn {
		v.Following = a.diagnosticConsoleReadingValue().Position.Following
	}
	if d.taskID != 0 {
		v.Task = fmt.Sprintf("%s/%d", d.taskRun, d.taskID)
	}
	entries := a.filteredDiagnostics()
	v.Visible = len(entries)
	for _, e := range entries {
		r := UIDiagnosticRecord{Key: diagnosticKey(e), Repository: diagnosticRepoKey(e), Kind: e.Kind, Operation: e.Operation, Action: e.ActionID, Level: diagnostic.Level(e), Result: e.Result, HasDetail: e.Detail != nil}
		if e.Parent != 0 {
			r.Parent = fmt.Sprintf("%s/%d", e.Run, e.Parent)
		}
		v.Records = append(v.Records, r)
	}
	v.Detail = UIDiagnosticDetail{Open: d.detailOpen, Loaded: d.detailLoaded, HasDetail: d.detailLoaded && d.detail.Detail != nil, Section: diagnosticSectionID(d.detailSection), Wrap: d.detailWrap}
	if d.detail.ID != 0 {
		v.Detail.Key = diagnosticKey(d.detail)
	}
	var reading stdreader.ReadingState
	ed := d.detailTexts[diagnosticSectionKey(d.detailSection)]
	if ed != nil {
		reading = a.diagnosticBodyReadingValue(diagnosticSectionKey(d.detailSection))
	} else {
		reading = d.detailReading[diagnosticSectionKey(d.detailSection)]
	}
	v.Detail.Find = UIDiagnosticFind{Open: reading.FindOpen, Query: reading.Find, CaseSensitive: reading.CaseSensitive, WholeWord: reading.WholeWord, Regexp: reading.Regex, InSelection: reading.InSelection}
	if ed != nil && reading.FindOpen {
		view := ed.View(reading)
		v.Detail.Find.Matches, v.Detail.Find.Current, v.Detail.Find.Error = view.Matches, view.Current, view.FindError
	}
	return v
}
func (a *App) diagnosticPanelValues(id string, panels ...*uiCommandPanel) {
	if !strings.HasPrefix(id, "diagnostics.") {
		return
	}
	d := &a.diagnostic
	v := a.diagnosticUIState()
	p := &a.commands.panel
	if len(panels) > 0 {
		p = panels[0]
	}
	p.values["query"] = d.query
	p.values["source"] = v.Source
	p.values["kind"] = v.Kind
	p.values["result"] = v.Result
	p.values["level"] = v.Level
	p.values["repository"] = v.Repository
	p.values["operation"] = v.Operation
	p.values["task"] = v.Task
	p.values["action"] = v.Action
	p.values["section"] = v.Detail.Section
	p.values["target"] = v.Detail.Key
	if id == "diagnostics.cancel" {
		p.values["target"] = "read"
		if v.Exporting {
			p.values["target"] = "export"
		}
	}
	p.values["direction"] = "next"
	p.values["scope"] = "filtered"
	p.values["mode"] = "expired"
	p.values["enabled"] = strconv.FormatBool(v.Follow)
	if id == "diagnostics.wrap" {
		p.values["enabled"] = strconv.FormatBool(d.detailWrap)
	}
	if id == "diagnostics.find" {
		f := v.Detail.Find
		p.values["query"] = f.Query
		p.values["caseSensitive"] = strconv.FormatBool(f.CaseSensitive)
		p.values["wholeWord"] = strconv.FormatBool(f.WholeWord)
		p.values["regexp"] = strconv.FormatBool(f.Regexp)
		p.values["inSelection"] = strconv.FormatBool(f.InSelection)
	}
}
func (a *App) diagnosticSuggestions(id, name string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, e := range a.filteredDiagnostics() {
		v := ""
		switch name {
		case "target":
			if id == "diagnostics.select" || id == "diagnostics.task" && e.Kind == "app" {
				v = diagnosticKey(e)
			}
		case "task":
			if e.Kind == "app" {
				v = diagnosticKey(e)
			}
		case "repository":
			v = diagnosticRepoKey(e)
		case "operation":
			if e.Kind == "app" {
				v = e.Operation
			}
		case "action":
			v = e.ActionID
		}
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
