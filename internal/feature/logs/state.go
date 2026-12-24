// Package logs shows the diagnostic records of the application: the console,
// its conditions, one opened record, and the commands that copy, export and
// clean them.
package logs

import (
	"maps"
	"strconv"
	"strings"

	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/logconsole"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
)

// State is what the user has chosen in the console and where they read. Methods
// that change something return a copy.
type State struct {
	// console leaves out what the opened record says about itself: whether it
	// is loaded and has output. A condition nobody has set is empty.
	console     logconsole.State
	initialized bool // the list has been opened or restored before

	position stdwidgets.ListPosition
	anchor   string // record to scroll to once the list has been read
	version  uint64 // of the list position; a report about an older one is late

	readings    map[string]stdreader.ReadingState // of each section of the record
	bodyVersion uint64
	reveal      bool
	focused     uint64 // counts the requests to focus the text

	// The position of a list that older versions had. They still find it.
	oldX, oldY float32
}

// Saved is the state in the workspace file.
type Saved struct {
	Logs                                                                                                            SavedConsole
	DiagnosticX, DiagnosticY                                                                                        float32
	Diagnostics                                                                                                     bool
	DiagnosticFilter, DiagnosticSource, DiagnosticRepository, DiagnosticKind, DiagnosticOperation, DiagnosticAction string
}

// SavedConsole names the opened record but never holds its output, which stays
// in the diagnostic store under the rules that apply there.
type SavedConsole struct {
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

// The workspace file has always held conditions by their Chinese names.
var (
	savedSources  = names{"current": "本次运行", "previous": "上次运行", "all": "全部运行"}
	savedKinds    = names{"all": "全部类型", "app": "应用任务", "git": "Git 调用"}
	savedResults  = names{"all": "全部", "abnormal": "仅异常", "running": "正在运行"}
	savedLevels   = names{"all": "全部级别", "INFO": "INFO", "WARN": "WARN", "ERROR": "ERROR"}
	savedSections = names{"command": "命令", "stdin": "stdin", "stdout": "stdout", "stderr": "stderr"}
)

type names map[string]string

func (n names) id(saved string) string {
	for id, name := range n {
		if name == saved {
			return id
		}
	}
	return ""
}

func splitKey(key string) (run string, id uint64) {
	if i := strings.LastIndex(key, "/"); i >= 0 {
		run = key[:i]
		id, _ = strconv.ParseUint(key[i+1:], 10, 64)
	}
	return run, id
}

func joinKey(run string, id uint64) string {
	if id == 0 {
		return ""
	}
	return Key(diagnostic.Entry{Run: run, ID: id})
}

func (s State) Save() Saved {
	c := s.console
	v := SavedConsole{Present: true, Level: savedLevels[c.Level], Query: c.Query, FromOperations: c.FromOperations, Position: s.position, Anchor: s.anchor, Follow: c.Follow, DetailOpen: c.Detail.Open, Section: savedSections[c.Detail.Section], Wrap: c.Detail.Wrap, Reading: map[string]stdreader.ReadingState{}}
	v.TaskRun, v.TaskID = splitKey(c.Task)
	v.DetailRun, v.DetailID = splitKey(c.Detail.Key)
	for section, reading := range s.readings {
		v.Reading[savedSections[section]] = readingcontrol.CloneReading(reading)
	}
	return Saved{Logs: v, DiagnosticX: s.oldX, DiagnosticY: s.oldY, Diagnostics: c.Open, DiagnosticFilter: savedResults[c.Result], DiagnosticSource: savedSources[c.Source], DiagnosticRepository: c.Repository, DiagnosticKind: savedKinds[c.Kind], DiagnosticOperation: c.Operation, DiagnosticAction: c.Action}
}

// Restore starts a session with a saved state.
func Restore(v Saved) State { return State{}.restored(v) }

// restored takes over what was saved, as another session of the console.
func (s State) restored(v Saved) State {
	c := &s.console
	s.oldX, s.oldY = v.DiagnosticX, v.DiagnosticY
	c.Open = v.Diagnostics
	c.Result, c.Source, c.Kind = savedResults.id(v.DiagnosticFilter), savedSources.id(v.DiagnosticSource), savedKinds.id(v.DiagnosticKind)
	c.Repository, c.Operation, c.Action = v.DiagnosticRepository, v.DiagnosticOperation, v.DiagnosticAction
	l := v.Logs
	if !l.Present {
		return s
	}
	c.Epoch++
	c.Level, c.Query, c.Task = savedLevels.id(l.Level), l.Query, joinKey(l.TaskRun, l.TaskID)
	c.FromOperations, c.Follow = l.FromOperations, l.Follow
	c.Detail = logconsole.Detail{Open: l.DetailOpen, Epoch: c.Detail.Epoch + 1, Key: joinKey(l.DetailRun, l.DetailID), Section: savedSections.id(l.Section), Wrap: l.Wrap}
	s.initialized = true
	s.position, s.anchor = l.Position, l.Anchor
	s.version++
	s.bodyVersion++
	s.reveal, s.focused = false, 0
	s.readings = map[string]stdreader.ReadingState{}
	for section, reading := range l.Reading {
		if id := savedSections.id(section); id != "" {
			s.readings[id] = readingcontrol.CloneReading(reading)
		}
	}
	return s
}

var saved = feature.NewPart("AppSavedPanels", Restore)

func (s State) Open() bool       { return s.console.Open }
func (s State) DetailOpen() bool { return s.console.Detail.Open }
func (s State) Shown() bool      { return s.console.Open || s.console.Detail.Open }
func (s State) Session() uint64  { return s.console.Epoch }
func (s State) Query() string    { return s.console.Query }

// Level is the condition by the name that ui.state has always given it.
func (s State) Level() string { return savedLevels[s.console.Level] }

// Section is the shown part of the record by the name that is saved.
func (s State) Section() string { return savedSections[s.section()] }

func (s State) section() string {
	if s.console.Detail.Section == "" {
		return "command"
	}
	return s.console.Detail.Section
}

// withConsole installs what a command decided about the console.
func (s State) withConsole(c logconsole.State) State {
	c.Detail.Loaded, c.Detail.HasOutput = false, false
	s.console = c
	return s
}

// opened is the console that a command has opened.
func (s State) opened() State {
	s.initialized = true
	return s
}

// withPosition follows the list. The record to scroll to has been reached
// unless its reading still runs.
func (s State) withPosition(at stdwidgets.ListPosition, loading bool) State {
	s.position = at
	if !loading {
		s.anchor = ""
	}
	return s
}

// Closed hides the console and the record. What was read in them stays.
func (s State) Closed() State {
	if s.Shown() {
		s.console.Epoch++
	}
	s.console.Open, s.console.Detail.Open = false, false
	return s
}

// withoutRecords forgets the conditions and the record that a clearing of the
// store has made meaningless.
func (s State) withoutRecords() State {
	c := &s.console
	c.Repository, c.Operation, c.Action, c.Task = "", "", "", ""
	c.Detail.Open, c.Detail.Key = false, ""
	c.Detail.Epoch++
	return s.withoutReadings()
}

func (s State) withoutReadings() State {
	s.readings = nil
	return s
}

func (s State) reading(section string) stdreader.ReadingState {
	return readingcontrol.CloneReading(s.readings[section])
}

func (s State) withReading(section string, v stdreader.ReadingState) State {
	s.readings = maps.Clone(s.readings)
	if s.readings == nil {
		s.readings = map[string]stdreader.ReadingState{}
	}
	s.readings[section] = readingcontrol.CloneReading(v)
	return s
}

// WithReaderCommand keeps the reading that a command gave the text of the
// record, which then has to follow it. focus also moves the keyboard there.
func (s State) WithReaderCommand(v stdreader.ReadingState, reveal, focus bool) State {
	s = s.withReading(s.section(), v)
	s.bodyVersion++
	s.reveal = reveal
	if focus {
		s.focused++
	}
	return s
}
