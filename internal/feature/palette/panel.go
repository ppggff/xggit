package palette

import (
	"fmt"
	"maps"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandview"
	"xggit/internal/feature"
	"xggit/internal/stdreader"
)

type State struct {
	pageTarget                                    uint64
	pageChosen                                    bool
	panelSession, readingVersion, bodyFocusSerial uint64
	bodyReveal                                    bool
	open                                          bool
	id                                            string
	values                                        map[string]string

	resultJSON     string
	resultKey      string
	outputLimited  bool
	outputExpanded bool
	formRevision   uint64
	inputSession   uint64

	outputReading *stdreader.ReadingState
	scroll        commandview.Reading
}

type SavedPanel struct {
	OutputExpanded bool
	Open           bool
	ID             string
	Values         map[string]string
	Reading        *stdreader.ReadingState
	ScrollY        float32
}

type FormSummary struct {
	ID     string `json:"id"`
	Token  string `json:"token"`
	Key    string `json:"key"`
	Fields int    `json:"fieldCount"`
	Bytes  int    `json:"bytes"`
}

func formState(id string, values map[string]string) FormSummary {
	v := FormSummary{ID: id, Key: cmdkernel.Key(values), Fields: len(values)}
	for k, s := range values {
		v.Bytes += len(k) + len(s)
	}
	return v
}

// A form application describes the existing panel immediately before and
// after changing its values. Only a window transition changes the session.
func (p State) formFact(id string, values map[string]string) *feature.PanelSummary {
	v := formState(id, values)
	return &feature.PanelSummary{Panel: "commands", Visible: p.open, Session: p.panelSession, CommandID: v.ID, Key: v.Key, Fields: v.Fields, Bytes: v.Bytes}
}

func (p State) Summary(run string) FormSummary {

	v := formState(p.id, p.values)
	v.Token = fmt.Sprintf("form:%s:%d:%s", run, p.formRevision, cmdkernel.Key(struct{ ID, Key string }{v.ID, v.Key}))
	return v
}

func (p State) Save() SavedPanel {

	v := SavedPanel{OutputExpanded: p.outputExpanded, Open: p.open, ID: p.id, Values: map[string]string{}, ScrollY: p.scroll.Y}
	for key, value := range p.values {
		v.Values[key] = value
	}
	v.Reading = CloneReading(p.outputReading)
	return v
}

func (p State) Fact() *feature.PanelSummary {
	return p.formFact(p.id, p.values)
}
func (p State) Open() bool                       { return p.open }
func (p State) ID() string                       { return p.id }
func (p State) Value(name string) string         { return p.values[name] }
func (p State) Values() map[string]string        { return maps.Clone(p.values) }
func (p State) Session() uint64                  { return p.panelSession }
func (p State) Revision() uint64                 { return p.formRevision }
func (p State) InputSession() uint64             { return p.inputSession }
func (p State) ReadingVersion() uint64           { return p.readingVersion }
func (p State) FocusSerial() uint64              { return p.bodyFocusSerial }
func (p State) Reveal() bool                     { return p.bodyReveal }
func (p State) PageTarget() uint64               { return p.pageTarget }
func (p State) Expanded() bool                   { return p.outputExpanded }
func (p State) Limited() bool                    { return p.outputLimited }
func (p State) OutputKey() string                { return p.resultKey }
func (p State) JSON() string                     { return p.resultJSON }
func (p State) Reading() *stdreader.ReadingState { return CloneReading(p.outputReading) }
func (p State) Scroll() commandview.Reading      { return p.scroll }

func (p State) WithReading(v *stdreader.ReadingState) State {
	p.outputReading = CloneReading(v)
	return p
}
func (p State) WithScroll(v commandview.Reading) State { p.scroll = v; return p }
func (p State) WithReaderAction(v stdreader.ReadingState, reveal, focus bool) State {
	p = p.WithReading(&v)
	p.readingVersion++
	p.bodyReveal = reveal
	if focus {
		p.bodyFocusSerial++
	}
	return p
}

// An unresolved explicit address cannot acquire a later page with the
// same saved ID. A new selection or a fresh restore captures a new lifetime.
func (p State) WithPageTarget(id uint64) State {
	p.pageTarget, p.pageChosen = id, id != 0 || p.Value("page") != ""
	return p
}
func (p State) MatchesPage(id uint64) bool {
	return !p.pageChosen || p.pageTarget != 0 && id == p.pageTarget
}
func (p State) WithVisibility(open bool, session uint64) State {
	if open && !p.open {
		p.inputSession++
	}
	p.open, p.panelSession = open, session
	return p
}
func (p State) Closed() State {
	if p.open {
		p.panelSession++
	}
	p.open = false
	return p
}
func (p State) Select(id string, values map[string]string) State {
	p.inputSession++
	p.id = id
	p.pageTarget, p.pageChosen = 0, false
	p.values = maps.Clone(values)
	p.formRevision++
	return p
}
func (p State) Restore(v SavedPanel, values map[string]string) State {
	p = p.Select(v.ID, values)
	p.panelSession++
	p.readingVersion++
	p.bodyFocusSerial = 0
	p.bodyReveal = false
	p.open = v.Open
	p.scroll.Y = v.ScrollY
	p.outputReading = CloneReading(v.Reading)
	p.outputExpanded = v.OutputExpanded
	return p
}

// Restoring a panel refreshes the read-only snapshot. Apply the saved reading
// to that result only when the saved workspace actually provided one.
func (p State) RestoreReading(v SavedPanel) State {
	if v.OutputExpanded && p.outputLimited {
		p.outputExpanded = true
	}
	if v.Reading != nil {
		p.outputReading = CloneReading(v.Reading)
	}
	return p
}
func (l Library) Fact() *feature.PanelSummary {
	x := libraryAux(l.Save())
	x.Session = l.panelSession
	return x
}
func (l Library) Closed() Library {
	if l.open {
		l.open = false
		l.panelSession++
		l.revision++
	}
	return l
}
func (l Library) Close(session uint64) Library {
	l.open = false
	l.panelSession = session
	l.revision++
	return l
}

// WithForm copies the submitted values. A caller cannot retain a writable
// reference to a form returned by the panel or given to it.
func (p State) WithForm(id string, values map[string]string) State {
	p.id, p.values = id, maps.Clone(values)
	return p
}
func (p State) WithField(name, value string) State {
	p.values = maps.Clone(p.values)
	if p.values == nil {
		p.values = map[string]string{}
	}
	p.values[name] = value
	return p
}
func (l Library) WithSelected(id string) Library   { l.selected = id; return l }
func (l Library) WithQuery(query string) Library   { l.query = query; return l }
func (l Library) WithSource(source string) Library { l.source = source; return l }
func (l Library) WithFilter(source, kind, query string) Library {
	l.source, l.kind, l.query = source, kind, query
	return l
}
func (l Library) Revision() uint64 { return l.revision }
