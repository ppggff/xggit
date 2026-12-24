package app

import "xggit/internal/stdreader"

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/commanddefs"
	"xggit/internal/feature"
	"xggit/internal/operation"
)

const definitionDraftLimit = 32
const definitionDraftBytes = 128 << 10

type definitionInputDraft struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Options  string `json:"options"`
	Required bool   `json:"required"`
}
type definitionBindingDraft struct {
	ID       string `json:"id"`
	Argument string `json:"argument"`
	Source   string `json:"source"`
	Input    string `json:"input"`
	Step     string `json:"step"`
	Field    string `json:"field"`
}
type definitionStepDraft struct {
	Raw       bool                     `json:"raw"`
	ID        string                   `json:"id"`
	Command   string                   `json:"command"`
	Version   string                   `json:"version"`
	Arguments string                   `json:"arguments"`
	Bindings  []definitionBindingDraft `json:"bindings"`
}
type definitionDraft struct {
	ID                 string                  `json:"id"`
	Name               string                  `json:"name"`
	Kind               string                  `json:"kind"`
	BaseKey            string                  `json:"baseKey"`
	SelectedStep       string                  `json:"selectedStep"`
	BaseRevision       uint64                  `json:"baseRevision"`
	Inputs             []definitionInputDraft  `json:"inputs"`
	Steps              []definitionStepDraft   `json:"steps"`
	Source             *string                 `json:"source,omitempty"`
	Reading            *stdreader.ReadingState `json:"reading,omitempty"`
	epoch              uint64
	readerEpoch        uint64
	bodyFocusSerial    uint64
	bodyReveal         bool
	nativeRejectSerial uint64
}
type definitionRuntime struct {
	revision    uint64
	store       *commanddefs.Store
	entries     []definitionEntry
	key, status string
	drafts      map[string]*definitionDraft
	editing     string
	texts       map[string]*commandText
}
type savedDefinitionDrafts struct {
	Editing string
	Drafts  map[string]*definitionDraft
}
type UIDefinitionSummary struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Kind     string            `json:"kind"`
	Revision uint64            `json:"revision"`
	Archived bool              `json:"archived"`
	Opaque   bool              `json:"opaque"`
	Issues   []definitionIssue `json:"issues"`
	UsedBy   []string          `json:"usedBy"`
}
type UIDefinitionDraft struct {
	ID           string                  `json:"id"`
	Name         string                  `json:"name"`
	Kind         string                  `json:"kind"`
	Dirty        bool                    `json:"dirty"`
	Token        string                  `json:"token"`
	BaseRevision uint64                  `json:"baseRevision"`
	SelectedStep string                  `json:"selectedStep"`
	Inputs       []definitionInputDraft  `json:"inputs"`
	Steps        []definitionStepDraft   `json:"steps"`
	Issues       []definitionIssue       `json:"issues"`
	Source       string                  `json:"source"`
	Reading      *stdreader.ReadingState `json:"reading,omitempty"`
}
type UICommandDefinitionsState struct {
	Available bool                   `json:"available"`
	Status    string                 `json:"status,omitempty"`
	Token     string                 `json:"token"`
	Entries   []UIDefinitionSummary  `json:"entries"`
	DraftIDs  []string               `json:"draftIds"`
	Editing   string                 `json:"editing"`
	Draft     *UIDefinitionDraft     `json:"draft,omitempty"`
	Selected  *userCommandDefinition `json:"selected,omitempty"`
}

func cloneDefinitionDraft(d *definitionDraft) *definitionDraft {
	if d == nil {
		return nil
	}
	x := *d
	if d.Source != nil {
		source := *d.Source
		x.Source = &source
	}
	x.Reading = cloneCommandReading(d.Reading)
	x.Inputs = slices.Clone(d.Inputs)
	x.Steps = slices.Clone(d.Steps)
	for i := range x.Steps {
		x.Steps[i].Bindings = slices.Clone(d.Steps[i].Bindings)
	}
	return &x
}
func cloneUserDefinition(d *userCommandDefinition) *userCommandDefinition {
	if d == nil {
		return nil
	}
	b, _ := json.Marshal(d)
	var x userCommandDefinition
	_ = json.Unmarshal(b, &x)
	return &x
}
func (a *App) loadCommandDefinitions() {
	r := &a.commands.definitions
	if a.resume == nil || a.resume.blocked || prefPath() == "" {
		r.status = "会话状态不可用，用户定义未加载"
		return
	}
	s, e := commanddefs.Open(filepath.Join(filepath.Dir(prefPath()), "commands"))
	if e != nil {
		r.status = e.Error()
		return
	}
	r.store = s
	raw, key := s.Snapshot()
	r.entries = validateDefinitionCatalog(decodeDefinitionEntries(raw))
	r.key = key
}
func (r *definitionRuntime) entry(id string) *definitionEntry {
	for i := range r.entries {
		if r.entries[i].id == id {
			return &r.entries[i]
		}
	}
	return nil
}
func (r *definitionRuntime) usedBy(id string) []string {
	out := []string{}
	for _, e := range r.entries {
		if e.record == nil || e.record.Archived {
			continue
		}
		for _, s := range e.record.Steps {
			if s.Command == id {
				out = append(out, e.id)
				break
			}
		}
	}
	slices.Sort(out)
	return out
}
func (a *App) definitionDraftToken(d *definitionDraft) string {
	draft := cloneDefinitionDraft(d)
	reading := stdreader.ReadingState{}
	if draft.Reading != nil {
		reading = *draft.Reading
		reading.Selections = nil
		reading.X, reading.Y, reading.AnchorLine, reading.AnchorOffset = 0, 0, 0, 0
	}
	draft.Reading = nil
	return fmt.Sprintf("definition:%s:%p:%d:%s", a.commandRun(), a.commands.definitions.store, d.epoch, cmdkernel.Key(struct {
		Draft   *definitionDraft
		Reading stdreader.ReadingState
	}{draft, reading}))
}
func (d *definitionDraft) compile() (*userCommandDefinition, []definitionIssue) {
	if d.Source != nil {
		return compileDefinitionSource(d)
	}
	return d.compileStructured()
}
func (d *definitionDraft) compileStructured() (*userCommandDefinition, []definitionIssue) {
	out := &userCommandDefinition{Version: definitionVersion, ID: d.ID, Name: d.Name, Kind: d.Kind, Revision: d.BaseRevision + 1, Steps: []definitionStep{}}
	issues := []definitionIssue{}
	for _, p := range d.Inputs {
		options := []string{}
		for _, v := range strings.Split(p.Options, "\n") {
			if v != "" {
				options = append(options, v)
			}
		}
		out.Parameters = append(out.Parameters, definitionParameter{p.Name, p.Type, p.Required, options})
	}
	for i, s := range d.Steps {
		version, e := strconv.Atoi(s.Version)
		if e != nil {
			issues = append(issues, definitionIssue{fmt.Sprintf("steps[%d]", i+1), "命令版本需要整数"})
		}
		step := definitionStep{ID: s.ID, Command: s.Command, Version: version, Arguments: json.RawMessage(s.Arguments)}
		for _, b := range s.Bindings {
			step.Bindings = append(step.Bindings, definitionBinding{b.Argument, b.Source, b.Input, b.Step, b.Field})
		}
		out.Steps = append(out.Steps, step)
	}
	return out, issues
}
func (a *App) checkDefinitionDraft(d *definitionDraft) (*userCommandDefinition, []definitionIssue) {
	out, issues := d.compile()
	if e := a.commands.definitions.entry(d.ID); e != nil && (e.record == nil || d.BaseKey != cmdkernel.Key(e.record) || d.BaseRevision != e.record.Revision) {
		issues = append(issues, definitionIssue{"revision", "已保存定义已变化，请保留草稿或丢弃后重新编辑"})
	}
	catalog := definitionCatalog(a.commands.definitions.entries)
	catalog[out.ID] = out
	issues = append(issues, validateDefinition(out, catalog)...)
	// Dependencies must themselves be semantically valid, not merely present.
	candidate := []definitionEntry{}
	for _, e := range a.commands.definitions.entries {
		if e.id != out.ID {
			candidate = append(candidate, e)
		}
	}
	candidate = append(candidate, definitionEntry{id: out.ID, record: out})
	checked := validateDefinitionCatalog(candidate)
	for _, e := range checked {
		if e.id == out.ID {
			issues = append(issues, e.issues...)
			break
		}
	}
	unique := []definitionIssue{}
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
func (a *App) definitionDirty(d *definitionDraft) bool {
	e := a.commands.definitions.entry(d.ID)
	if e == nil || e.record == nil {
		return true
	}
	value, issues := d.compile()
	if len(issues) > 0 {
		return true
	}
	value.Revision = e.record.Revision
	return cmdkernel.Key(value) != cmdkernel.Key(e.record)
}
func draftFromDefinition(d *userCommandDefinition) *definitionDraft {
	out := &definitionDraft{ID: d.ID, Name: d.Name, Kind: d.Kind, BaseRevision: d.Revision, BaseKey: cmdkernel.Key(d), Inputs: []definitionInputDraft{}, Steps: []definitionStepDraft{}}
	for _, p := range d.Parameters {
		out.Inputs = append(out.Inputs, definitionInputDraft{operation.Token(), p.Name, p.Type, strings.Join(p.Enum, "\n"), p.Required})
	}
	for _, s := range d.Steps {
		step := definitionStepDraft{ID: s.ID, Command: s.Command, Version: strconv.Itoa(s.Version), Arguments: string(s.Arguments), Bindings: []definitionBindingDraft{}}
		for _, b := range s.Bindings {
			step.Bindings = append(step.Bindings, definitionBindingDraft{operation.Token(), b.Argument, b.Source, b.Input, b.Step, b.Field})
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
func (a *App) definitionState() UICommandDefinitionsState {
	r := &a.commands.definitions
	out := UICommandDefinitionsState{Available: r.store != nil, Status: r.status, Token: r.key, Entries: []UIDefinitionSummary{}, DraftIDs: []string{}, Editing: r.editing}
	for _, e := range r.entries {
		v := UIDefinitionSummary{ID: e.id, Name: e.name, Kind: e.kind, Opaque: e.record == nil, Issues: a.definitionIssues(e.issues), UsedBy: r.usedBy(e.id)}
		if e.record != nil {
			v.Revision, v.Archived = e.record.Revision, e.record.Archived
		}
		out.Entries = append(out.Entries, v)
	}
	for id := range r.drafts {
		out.DraftIDs = append(out.DraftIDs, id)
	}
	slices.Sort(out.DraftIDs)
	if d := r.drafts[r.editing]; d != nil {
		x := cloneDefinitionDraft(d)
		_, issues := a.checkDefinitionDraft(d)
		out.Draft = &UIDefinitionDraft{ID: x.ID, Name: x.Name, Kind: x.Kind, Dirty: a.definitionDirty(d), Token: a.definitionDraftToken(d), BaseRevision: x.BaseRevision, SelectedStep: x.SelectedStep, Inputs: x.Inputs, Steps: x.Steps, Issues: a.definitionIssues(issues), Source: definitionSource(d), Reading: cloneCommandReading(d.Reading)}
	}
	if e := r.entry(a.commands.library.selected); e != nil {
		out.Selected = cloneUserDefinition(e.record)
	}
	return out
}
func (r *definitionRuntime) snapshotDrafts() savedDefinitionDrafts {
	out := savedDefinitionDrafts{Editing: r.editing, Drafts: map[string]*definitionDraft{}}
	for id, d := range r.drafts {
		x := cloneDefinitionDraft(d)
		x.epoch = 0
		x.readerEpoch, x.bodyFocusSerial, x.nativeRejectSerial = 0, 0, 0
		x.bodyReveal = false
		out.Drafts[id] = x
	}
	return out
}
func validDefinitionDraft(d *definitionDraft) bool {
	if d == nil || !userDefinitionID(d.ID) || len(d.Inputs) > definitionInputs || len(d.Steps) > definitionSteps || d.Source != nil && len(*d.Source) > definitionSourceBytes {
		return false
	}
	b, e := json.Marshal(d)
	if e != nil || len(b) > definitionDraftBytes {
		return false
	}
	ids := map[string]bool{}
	for _, p := range d.Inputs {
		if !undoIdentity(p.ID, 80) || ids[p.ID] {
			return false
		}
		ids[p.ID] = true
	}
	for _, s := range d.Steps {
		if !undoIdentity(s.ID, 80) || ids[s.ID] || len(s.Arguments) > definitionLiteralBytes || len(s.Bindings) > definitionBindings {
			return false
		}
		ids[s.ID] = true
		for _, b := range s.Bindings {
			if !undoIdentity(b.ID, 80) || ids[b.ID] {
				return false
			}
			ids[b.ID] = true
		}
	}
	return true
}
func (r *definitionRuntime) restoreDrafts(v savedDefinitionDrafts) {
	r.revision++
	r.drafts = map[string]*definitionDraft{}
	r.texts = map[string]*commandText{}
	ids := slices.Sorted(maps.Keys(v.Drafts))
	for _, id := range ids {
		if len(r.drafts) >= definitionDraftLimit {
			break
		}
		d := v.Drafts[id]
		if d != nil && d.ID == id && validDefinitionDraft(d) {
			x := cloneDefinitionDraft(d)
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
}
func (a *App) userCommandSpecs() []UICommandSpec {
	r := &a.commands.definitions
	out := make([]UICommandSpec, 0, len(r.entries))
	for _, e := range r.entries {
		spec := UICommandSpec{ID: e.id, Title: e.name, Definition: UICommandDefinitionInfo{Contract: contract(availableUserSequence, stateDefinitions, feature.ResultSequence).info(), Version: 1, Kind: e.kind, Origin: "user", Undo: UICommandUndoPolicy{Mode: "none"}}, Disabled: a.sequenceDisabled(e.id)}
		if len(e.issues) > 0 {
			spec.Disabled = a.tr(e.issues[0].Message)
		}
		if e.record != nil {
			if e.record.Undo == "group" {
				spec.Definition.Undo = UICommandUndoPolicy{Mode: "group", Condition: a.tr("仅对实际保留的逆向载荷成组撤销")}
			}
			spec.Definition.Shortcut = e.record.Shortcut
			spec.Definition.Version = e.record.Version
			spec.Definition.Revision = e.record.Revision
			spec.Parameters = definitionParameters(e.record.Parameters)
			if e.record.Archived {
				spec.Disabled = a.tr("定义已归档")
			}
		}
		out = append(out, spec)
	}
	return out
}

type UIDefinitionValidation struct {
	ID         string                 `json:"id"`
	Valid      bool                   `json:"valid"`
	Issues     []definitionIssue      `json:"issues"`
	Definition *userCommandDefinition `json:"definition,omitempty"`
}

func (a *App) definitionValidation(target string) (UIDefinitionValidation, bool) {
	if target == "" {
		target = a.commands.definitions.editing
	}
	out := UIDefinitionValidation{ID: target, Issues: []definitionIssue{}}
	if d := a.commands.definitions.drafts[target]; d != nil {
		value, issues := a.checkDefinitionDraft(d)
		out.Issues = a.definitionIssues(issues)
		out.Valid = len(issues) == 0
		if out.Valid {
			out.Definition = value
		}
		return out, true
	}
	if e := a.commands.definitions.entry(target); e != nil {
		out.Issues = a.definitionIssues(e.issues)
		out.Valid = len(e.issues) == 0
		out.Definition = cloneUserDefinition(e.record)
		return out, true
	}
	return out, false
}
