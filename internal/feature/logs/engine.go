package logs

import (
	"context"
	"reflect"
	"slices"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/logconsole"
	"xggit/internal/logui"
	"xggit/internal/readingcontrol"
)

// Engine is the console and what it has read.
type Engine struct {
	State   State
	content content
	record  record

	// Derived from the state and the content.
	view     viewCache
	archived archiveFilter

	task   cmdexec.Slot // reading or cleaning, for a command or a restored window
	follow cmdexec.Slot // reading what is new
	watch  *watch
	polled time.Time // last time the console followed the store

	component Component
	scene     string // console that the component was last drawn for
	drawn     bool
	mounted   mounted
}

// content is one reading of a store. Its lists are replaced, never changed.
type content struct {
	run      string // of the store
	version  uint64
	complete bool // the archive could be read
	failure  string
	captured time.Time
	archive  []diagnostic.Entry
	read     time.Time // when the archive was
	policy   diagnostic.Config
	dirty    bool // the store has moved on since the archive was read
	live     liveCache
	entries  []diagnostic.Entry
}

// record is the opened record, a copy that later readings do not change.
type record struct {
	entry  diagnostic.Entry
	loaded bool
	texts  map[string]*readingcontrol.Text
	notes  map[string]string
}

// viewCache is the list under the conditions it was made for.
type viewCache struct {
	valid   bool
	key     conditions
	entries []diagnostic.Entry
	rows    []row
}

// Component reports where its user has scrolled and selected.
type Component interface {
	ConsoleReading() (scene string, reading logui.Reading, ok bool)
	BodyReading(identity string) (logui.BodyReading, bool)
}

// mounted is the text that the component last drew.
type mounted struct {
	identity, section, record string
	version                   uint64
}

// Mount gives the console the component that draws it.
func (l *Engine) Mount(c Component) { l.component = c }

// Slots are the reading of a command and the one that follows the store.
func (l *Engine) Slots() (task, follow *cmdexec.Slot) { return &l.task, &l.follow }

// Stop ends all reading, when the application closes or restores a window.
func (l *Engine) Stop() {
	l.release()
	l.task.Stop()
	l.follow.Stop()
}

// StopReading ends what is being read, because another panel takes the place of
// the console.
func (l *Engine) StopReading() {
	l.release()
	for _, slot := range []*cmdexec.Slot{&l.task, &l.follow} {
		if slot.Busy {
			slot.Stop()
		}
	}
}

// Restore installs a saved window. It starts nothing.
func (l *Engine) Restore(v Saved) {
	l.Stop()
	before := l.State.console.Detail.Epoch
	l.State = l.State.restored(v)
	if l.State.console.Detail.Epoch != before {
		run, id := splitKey(l.State.console.Detail.Key)
		l.record = record{entry: diagnostic.Entry{Run: run, ID: id}}
		l.mounted = mounted{}
	}
}

// Save is the window as it is now, with what the component reports.
func (l *Engine) Save() Saved {
	s, seen := l.State, l.reading()
	s.position, s.anchor = seen.Position, seen.Anchor
	if rows := l.rows(); s.anchor == "" && s.position.Row >= 0 && s.position.Row < len(rows) {
		s.anchor = Key(rows[s.position.Row].entry)
	}
	for section := range l.record.texts {
		s = s.withReading(section, l.textReading(section))
	}
	return s.Save()
}

// Console is the state of the console together with what its record offers.
func (l *Engine) Console() logconsole.State {
	c, defaults := l.State.console, logconsole.Defaults()
	for _, field := range []struct {
		value *string
		unset string
	}{{&c.Source, defaults.Source}, {&c.Kind, defaults.Kind}, {&c.Result, defaults.Result}, {&c.Level, defaults.Level}, {&c.Detail.Section, defaults.Detail.Section}} {
		if *field.value == "" {
			*field.value = field.unset
		}
	}
	c.Detail.Loaded = l.record.loaded
	c.Detail.HasOutput = l.record.loaded && l.record.entry.Detail != nil
	return c
}

// Token changes with everything a command about the console may depend on.
func (l *Engine) Token(run string) string {
	return "log-console:" + run + ":" + cmdkernel.Key(l.Console())
}

// PanelSummary describes the console among the panels of the application.
func (l *Engine) PanelSummary() feature.PanelSummary {
	return feature.PanelSummary{Panel: "diagnostics", Visible: l.State.Open(), DetailVisible: l.State.DetailOpen(), Session: l.State.Session()}
}

// Close hides the console for another panel. The caller stops its reading.
func (l *Engine) Close() { l.State = l.State.Closed() }

// install applies a decision of the console. A decision about another record
// brings that record.
func (l *Engine) install(plan logconsole.Transition, chosen diagnostic.Entry) {
	l.State = l.State.withConsole(plan.After)
	if plan.ResetDetail {
		l.State = l.State.withoutReadings()
		l.record = record{entry: diagnostic.CloneEntry(chosen), loaded: true}
	}
}

// shown are the records that meet the conditions.
func (l *Engine) shown() []diagnostic.Entry {
	key := conditionsOf(l.State.console, l.content.entries, l.content.run)
	if l.view.valid && l.view.key == key {
		return l.view.entries
	}
	out, incremental := l.incremental(key)
	if !incremental {
		out = filter(l.content.entries, key, diagnostic.ArchiveCapacity, false)
	}
	l.view = viewCache{valid: true, key: key, entries: out, rows: tree(out)}
	return out
}

func (l *Engine) rows() []row {
	l.shown()
	return l.view.rows
}

// find returns a record of the last reading.
func (l *Engine) find(key string) (diagnostic.Entry, bool) {
	i := slices.IndexFunc(l.content.entries, func(e diagnostic.Entry) bool { return Key(e) == key })
	if i < 0 {
		return diagnostic.Entry{}, false
	}
	return l.content.entries[i], true
}

// open loads the record that a restored window names, once it has been read.
func (l *Engine) open() {
	if !l.State.DetailOpen() || l.record.loaded {
		return
	}
	if e, ok := l.find(l.State.console.Detail.Key); ok {
		l.record = record{entry: diagnostic.CloneEntry(e), loaded: true}
	}
}

// Snapshot is one reading of a store.
type Snapshot struct {
	run      string
	complete bool // the archive could be read
	archive  []diagnostic.Entry
	live     liveCache
	policy   diagnostic.Config
	dirty    bool
	captured time.Time
}

// NewSnapshot joins the records that a run has in memory with the archive.
func NewSnapshot(run string, archive, memory []diagnostic.Entry) Snapshot {
	return Snapshot{run: run, complete: true, archive: archive, live: merge(liveCache{}, archive, memory, nil, run), captured: time.Now()}
}

// read belongs to a worker. It takes everything from the store it was given.
func read(ctx context.Context, store *diagnostic.Store) (Snapshot, error) {
	policy, before := store.Config(), store.Snapshot()
	archive, err := store.Archive(ctx)
	memory := store.Snapshot()
	v := NewSnapshot(store.Run(), archive, memory)
	v.complete, v.policy = err == nil, policy
	v.dirty = err != nil || !reflect.DeepEqual(before, memory) || policy != store.Config()
	return v, err
}

// Adopt shows what was read instead of what the console had.
func (l *Engine) Adopt(v Snapshot) {
	c := content{run: v.run, version: l.content.version + 1, complete: v.complete, captured: v.captured, archive: v.archive, read: v.captured, policy: v.policy, dirty: v.dirty, live: v.live, entries: v.live.entries}
	if !v.complete {
		c.failure = "archive-read-failed"
	}
	l.content, l.archived = c, archiveFilter{}
	l.open()
}
