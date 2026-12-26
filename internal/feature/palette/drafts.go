package palette

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
	"xggit/internal/operation"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

const draftLimit = 32

const draftBytes = 128 << 10

type InputDraft struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Options  string `json:"options"`
	Required bool   `json:"required"`
}

type BindingDraft struct {
	ID       string `json:"id"`
	Argument string `json:"argument"`
	Source   string `json:"source"`
	Input    string `json:"input"`
	Step     string `json:"step"`
	Field    string `json:"field"`
}

type StepDraft struct {
	Raw       bool           `json:"raw"`
	ID        string         `json:"id"`
	Command   string         `json:"command"`
	Version   string         `json:"version"`
	Arguments string         `json:"arguments"`
	Bindings  []BindingDraft `json:"bindings"`
}

type Draft struct {
	ID                 string                  `json:"id"`
	Name               string                  `json:"name"`
	Kind               string                  `json:"kind"`
	BaseKey            string                  `json:"baseKey"`
	SelectedStep       string                  `json:"selectedStep"`
	BaseRevision       uint64                  `json:"baseRevision"`
	Inputs             []InputDraft            `json:"inputs"`
	Steps              []StepDraft             `json:"steps"`
	Source             *string                 `json:"source,omitempty"`
	Reading            *stdreader.ReadingState `json:"reading,omitempty"`
	stamp              *byte
	epoch              uint64
	readerEpoch        uint64
	bodyFocusSerial    uint64
	bodyReveal         bool
	nativeRejectSerial uint64
}

type SavedDrafts struct {
	Editing string
	Drafts  map[string]*Draft
}

func cloneDraft(d *Draft) *Draft {
	if d == nil {
		return nil
	}
	x := *d
	if d.Source != nil {
		source := *d.Source
		x.Source = &source
	}
	x.Reading = CloneReading(d.Reading)
	x.Inputs = slices.Clone(d.Inputs)
	x.Steps = slices.Clone(d.Steps)
	for i := range x.Steps {
		x.Steps[i].Bindings = slices.Clone(d.Steps[i].Bindings)
	}
	return &x
}

func CloneReading(v *stdreader.ReadingState) *stdreader.ReadingState {
	if v == nil {
		return nil
	}
	x := *v
	x.Selections = slices.Clone(v.Selections)
	x.FindScope = slices.Clone(v.FindScope)
	x.Folds = slices.Clone(v.Folds)
	if v.GoToOrigin != nil {
		origin := *v.GoToOrigin
		x.GoToOrigin = &origin
	}
	return &x
}

func ReadingValue(value *stdreader.ReadingState) stdreader.ReadingState {
	if value == nil {
		return stdreader.ReadingState{}
	}
	return readingcontrol.CloneReading(*value)
}

func DraftToken(run string, store string, d *Draft) string {
	draft := cloneDraft(d)
	reading := stdreader.ReadingState{}
	if draft.Reading != nil {
		reading = *draft.Reading
		reading.Selections = nil
		reading.X, reading.Y, reading.AnchorLine, reading.AnchorOffset = 0, 0, 0, 0
	}
	draft.Reading = nil
	return fmt.Sprintf("definition:%s:%s:%d:%s", run, store, d.epoch, cmdkernel.Key(struct {
		Draft   *Draft
		Reading stdreader.ReadingState
	}{draft, reading}))
}

func (d *Draft) compile() (*commandschema.Definition, []commandschema.Issue) {
	if d.Source != nil {
		return compileDefinitionSource(d)
	}
	return d.compileStructured()
}

func (d *Draft) compileStructured() (*commandschema.Definition, []commandschema.Issue) {
	out := &commandschema.Definition{Version: commandschema.Version, ID: d.ID, Name: d.Name, Kind: d.Kind, Revision: d.BaseRevision + 1, Steps: []commandschema.Step{}}
	issues := []commandschema.Issue{}
	for _, p := range d.Inputs {
		options := []string{}
		for _, v := range strings.Split(p.Options, "\n") {
			if v != "" {
				options = append(options, v)
			}
		}
		out.Parameters = append(out.Parameters, commandschema.Input{Name: p.Name, Type: p.Type, Required: p.Required, Enum: options})
	}
	for i, s := range d.Steps {
		version, e := strconv.Atoi(s.Version)
		if e != nil {
			issues = append(issues, commandschema.Issue{Location: fmt.Sprintf("steps[%d]", i+1), Message: "命令版本需要整数"})
		}
		step := commandschema.Step{ID: s.ID, Command: s.Command, Version: version, Arguments: json.RawMessage(s.Arguments)}
		for _, b := range s.Bindings {
			step.Bindings = append(step.Bindings, commandschema.Binding{Argument: b.Argument, Source: b.Source, Input: b.Input, Step: b.Step, Field: b.Field})
		}
		out.Steps = append(out.Steps, step)
	}
	return out, issues
}

func (b Book) Check(d *Draft, reg commandschema.Registry) (*commandschema.Definition, []commandschema.Issue) {
	out, issues := d.compile()
	if e := b.entry(d.ID); e != nil && (e.Record == nil || d.BaseKey != cmdkernel.Key(e.Record) || d.BaseRevision != e.Record.Revision) {
		issues = append(issues, commandschema.Issue{Location: "revision", Message: "已保存定义已变化，请保留草稿或丢弃后重新编辑"})
	}
	catalog := definitionCatalog(b.entries)
	catalog[out.ID] = out
	issues = append(issues, reg.Validate(out, catalog)...)
	// Dependencies must themselves be semantically valid, not merely present.
	candidate := []Entry{}
	for _, e := range b.entries {
		if e.ID != out.ID {
			candidate = append(candidate, e)
		}
	}
	candidate = append(candidate, Entry{ID: out.ID, Record: out})
	checked := validateDefinitionCatalog(candidate, reg)
	for _, e := range checked {
		if e.ID == out.ID {
			issues = append(issues, e.Issues...)
			break
		}
	}
	unique := []commandschema.Issue{}
	for _, v := range issues {
		if !slices.Contains(unique, v) {
			unique = append(unique, v)
		}
		if len(unique) >= 24 {
			break
		}
	}
	return out, unique
}

func (b Book) Dirty(d *Draft) bool {
	e := b.entry(d.ID)
	if e == nil || e.Record == nil {
		return true
	}
	value, issues := d.compile()
	if len(issues) > 0 {
		return true
	}
	value.Revision = e.Record.Revision
	return cmdkernel.Key(value) != cmdkernel.Key(e.Record)
}

func draftFromDefinition(d *commandschema.Definition) *Draft {
	out := &Draft{ID: d.ID, Name: d.Name, Kind: d.Kind, BaseRevision: d.Revision, BaseKey: cmdkernel.Key(d), Inputs: []InputDraft{}, Steps: []StepDraft{}}
	for _, p := range d.Parameters {
		out.Inputs = append(out.Inputs, InputDraft{operation.Token(), p.Name, p.Type, strings.Join(p.Enum, "\n"), p.Required})
	}
	for _, s := range d.Steps {
		step := StepDraft{ID: s.ID, Command: s.Command, Version: strconv.Itoa(s.Version), Arguments: string(s.Arguments), Bindings: []BindingDraft{}}
		for _, b := range s.Bindings {
			step.Bindings = append(step.Bindings, BindingDraft{operation.Token(), b.Argument, b.Source, b.Input, b.Step, b.Field})
		}
		out.Steps = append(out.Steps, step)
	}
	if len(out.Steps) > 0 {
		out.SelectedStep = out.Steps[0].ID
	}
	// The structured draft predates these fields. Materialize a complete JSON
	// source when reopening a definition whose metadata it cannot represent.
	if d.Shortcut != "" || d.Undo != "" {
		source := encodeDefinitionSource(d)
		out.Source = &source
	}
	return out
}

func (r Book) Save() SavedDrafts {
	out := SavedDrafts{Editing: r.editing, Drafts: map[string]*Draft{}}
	for id, d := range r.drafts {
		x := cloneDraft(d)
		x.stamp = nil
		x.epoch = 0
		x.readerEpoch, x.bodyFocusSerial, x.nativeRejectSerial = 0, 0, 0
		x.bodyReveal = false
		out.Drafts[id] = x
	}
	return out
}

func validDraft(d *Draft) bool {
	if d == nil || !commandschema.UserID(d.ID) || len(d.Inputs) > commandschema.Inputs || len(d.Steps) > commandschema.Steps || d.Source != nil && len(*d.Source) > SourceBytes {
		return false
	}
	b, e := json.Marshal(d)
	if e != nil || len(b) > draftBytes {
		return false
	}
	ids := map[string]bool{}
	for _, p := range d.Inputs {
		if !commandschema.Identity(p.ID, 80) || ids[p.ID] {
			return false
		}
		ids[p.ID] = true
	}
	for _, s := range d.Steps {
		if !commandschema.Identity(s.ID, 80) || ids[s.ID] || len(s.Arguments) > commandschema.LiteralBytes || len(s.Bindings) > commandschema.Bindings {
			return false
		}
		ids[s.ID] = true
		for _, b := range s.Bindings {
			if !commandschema.Identity(b.ID, 80) || ids[b.ID] {
				return false
			}
			ids[b.ID] = true
		}
	}
	return true
}

func (r Book) Restore(v SavedDrafts) Book {
	r.revision++
	r.drafts = map[string]*Draft{}

	ids := slices.Sorted(maps.Keys(v.Drafts))
	for _, id := range ids {
		if len(r.drafts) >= draftLimit {
			break
		}
		d := v.Drafts[id]
		if d != nil && d.ID == id && validDraft(d) {
			x := cloneDraft(d)
			x.stamp = new(byte)
			x.epoch++
			x.readerEpoch, x.bodyFocusSerial, x.nativeRejectSerial = 0, 0, 0
			x.bodyReveal = false
			r.drafts[id] = x
		}
	}
	r.editing = v.Editing
	if r.drafts[r.editing] == nil {
		r.editing = ""
	}
	return r
}

func (d *Draft) ReaderEpoch() uint64  { return d.readerEpoch }
func (d *Draft) FocusSerial() uint64  { return d.bodyFocusSerial }
func (d *Draft) Reveal() bool         { return d.bodyReveal }
func (d *Draft) RejectSerial() uint64 { return d.nativeRejectSerial }
