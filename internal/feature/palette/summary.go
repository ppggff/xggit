package palette

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

type DefinitionSummary struct {
	ID       string                `json:"id"`
	Name     string                `json:"name"`
	Kind     string                `json:"kind"`
	Revision uint64                `json:"revision"`
	Archived bool                  `json:"archived"`
	Opaque   bool                  `json:"opaque"`
	Issues   []commandschema.Issue `json:"issues"`
	UsedBy   []string              `json:"usedBy"`
}

type DraftSummary struct {
	ID           string                  `json:"id"`
	Name         string                  `json:"name"`
	Kind         string                  `json:"kind"`
	Dirty        bool                    `json:"dirty"`
	Token        string                  `json:"token"`
	BaseRevision uint64                  `json:"baseRevision"`
	SelectedStep string                  `json:"selectedStep"`
	Inputs       []InputDraft            `json:"inputs"`
	Steps        []StepDraft             `json:"steps"`
	Issues       []commandschema.Issue   `json:"issues"`
	Source       string                  `json:"source"`
	Reading      *stdreader.ReadingState `json:"reading,omitempty"`
}

type Definitions struct {
	Available bool                      `json:"available"`
	Status    string                    `json:"status,omitempty"`
	Token     string                    `json:"token"`
	Entries   []DefinitionSummary       `json:"entries"`
	DraftIDs  []string                  `json:"draftIds"`
	Editing   string                    `json:"editing"`
	Draft     *DraftSummary             `json:"draft,omitempty"`
	Selected  *commandschema.Definition `json:"selected,omitempty"`
}

type Validation struct {
	ID         string                    `json:"id"`
	Valid      bool                      `json:"valid"`
	Issues     []commandschema.Issue     `json:"issues"`
	Definition *commandschema.Definition `json:"definition,omitempty"`
}

func (w Window) Definitions() Definitions {
	r := &w.Book
	out := Definitions{Available: w.Stored, Status: r.status, Token: r.key, Entries: []DefinitionSummary{}, DraftIDs: []string{}, Editing: r.editing}
	for _, e := range r.entries {
		v := DefinitionSummary{ID: e.ID, Name: e.Name, Kind: e.Kind, Opaque: e.Record == nil, Issues: w.Issues(e.Issues), UsedBy: r.UsedBy(e.ID)}
		if e.Record != nil {
			v.Revision, v.Archived = e.Record.Revision, e.Record.Archived
		}
		out.Entries = append(out.Entries, v)
	}
	for id := range r.drafts {
		out.DraftIDs = append(out.DraftIDs, id)
	}
	slices.Sort(out.DraftIDs)
	if d := r.drafts[r.editing]; d != nil {
		x := cloneDraft(d)
		_, issues := w.Book.Check(d, w.Registry)
		out.Draft = &DraftSummary{ID: x.ID, Name: x.Name, Kind: x.Kind, Dirty: w.Book.Dirty(d), Token: w.DraftToken(d), BaseRevision: x.BaseRevision, SelectedStep: x.SelectedStep, Inputs: x.Inputs, Steps: x.Steps, Issues: w.Issues(issues), Source: Source(d), Reading: CloneReading(d.Reading)}
	}
	if e := r.entry(w.Library.selected); e != nil {
		out.Selected = commandschema.Clone(e.Record)
	}
	return out
}

func (w Window) Validate(target string) (Validation, bool) {
	if target == "" {
		target = w.Book.editing
	}
	out := Validation{ID: target, Issues: []commandschema.Issue{}}
	if d := w.Book.drafts[target]; d != nil {
		value, issues := w.Book.Check(d, w.Registry)
		out.Issues = w.Issues(issues)
		out.Valid = len(issues) == 0
		if out.Valid {
			out.Definition = value
		}
		return out, true
	}
	if e := w.Book.entry(target); e != nil {
		out.Issues = w.Issues(e.Issues)
		out.Valid = len(e.Issues) == 0
		out.Definition = commandschema.Clone(e.Record)
		return out, true
	}
	return out, false
}

func (w Window) IssueText(message string) string {
	translated := w.Text(message)
	if translated != message {
		return translated
	}
	if prefix, rest, ok := strings.Cut(message, "："); ok {
		if prefix == "缺少参数" {
			return fmt.Sprintf(w.Text("缺少参数：%s"), rest)
		}
		if prefix == "此步骤不支持组合撤销" {
			return fmt.Sprintf(w.Text("此步骤不支持组合撤销：%s"), rest)
		}
		if prefix == "此命令暂不支持组合执行" {
			return fmt.Sprintf(w.Text("此命令暂不支持组合执行：%s"), rest)
		}
		if prefix == "未知参数" {
			return fmt.Sprintf(w.Text("未知参数：%s"), rest)
		}
		if tail := w.Text(rest); tail != rest {
			return prefix + ": " + tail
		}
	}
	return message
}

func (w Window) IssueLocation(location string) string {
	if strings.HasPrefix(location, "steps[") {
		number := strings.TrimSuffix(strings.TrimPrefix(location, "steps["), "]")
		if n, e := strconv.Atoi(number); e == nil {
			return fmt.Sprintf(w.Text("步骤 %d"), n)
		}
	}
	key := map[string]string{"name": "名称", "kind": "类型", "parameters": "输入参数", "steps": "步骤", "dependencies": "引用", "definition": "定义", "revision": "版本"}[location]
	if key != "" {
		return w.Text(key)
	}
	return location
}

func (w Window) Issues(issues []commandschema.Issue) []commandschema.Issue {
	out := slices.Clone(issues)
	for i := range out {
		out[i].Message = w.IssueText(out[i].Message)
	}
	return out
}

func (w Window) RunDisabled(d *Draft, disabled func(string) string) string {
	if current := w.Book.drafts[d.ID]; current != nil {
		d = current
	}
	if e := w.Book.entry(d.ID); e != nil && e.Record != nil && e.Record.Archived {
		return w.Text("定义已归档")
	}
	if w.Book.entry(d.ID) == nil || w.Book.Dirty(d) {
		return w.Text("请先保存定义后再运行")
	}
	return disabled(d.ID)
}

func (w Window) ShortcutLabel(id string) string {
	e := w.Book.entry(id)
	if e == nil || e.Record == nil || e.Record.Archived || len(e.Issues) > 0 {
		return ""
	}
	chord, _, err := commandschema.ParseChord(e.Record.Shortcut)
	if err != nil || chord == "" {
		return ""
	}
	return "⌘⌥⇧" + strings.ToUpper(chord[len(chord)-1:])
}

func (w Window) UserSpecs(contract func() feature.CommandContract, disabled func(string) string) []feature.CommandSpec {
	r := &w.Book
	out := make([]feature.CommandSpec, 0, len(r.entries))
	for _, e := range r.entries {
		spec := feature.CommandSpec{ID: e.ID, Title: e.Name, Definition: feature.CommandDefinitionInfo{Contract: contract(), Version: 1, Kind: e.Kind, Origin: "user", Undo: feature.CommandUndoPolicy{Mode: "none"}}, Disabled: disabled(e.ID)}
		if len(e.Issues) > 0 {
			spec.Disabled = w.IssueText(e.Issues[0].Message)
		}
		if e.Record != nil {
			if e.Record.Undo == "group" {
				spec.Definition.Undo = feature.CommandUndoPolicy{Mode: "group", Condition: w.Text("仅对实际保留的逆向载荷成组撤销")}
			}
			spec.Definition.Shortcut = e.Record.Shortcut
			spec.Definition.Version = e.Record.Version
			spec.Definition.Revision = e.Record.Revision
			spec.Parameters = commandschema.Parameters(e.Record.Parameters)
			if e.Record.Archived {
				spec.Disabled = w.Text("定义已归档")
			}
		}
		out = append(out, spec)
	}
	return out
}

func (w Window) CommandsByID(specs []feature.CommandSpec) map[string]feature.CommandSpec {
	byID := make(map[string]feature.CommandSpec, len(specs)+len(w.Book.drafts))
	for _, s := range specs {
		byID[s.ID] = s
	}
	for id, d := range w.Book.drafts {
		if e := w.Book.entry(id); e != nil && (e.Record != nil && e.Record.Archived || !w.Book.Dirty(d)) {
			continue
		}
		name := d.Name
		if strings.TrimSpace(name) == "" {
			name = w.Text("未命名命令")
		}
		byID[id] = feature.CommandSpec{ID: id, Title: name + " · " + w.Text("草稿"), Definition: feature.CommandDefinitionInfo{Version: 1, Origin: "draft", Kind: d.Kind, Undo: feature.CommandUndoPolicy{Mode: "none"}}, Disabled: w.Text("请先保存定义后再运行")}
	}
	return byID
}

func (w Window) Knows(id string) bool {
	return w.Registry.Exists(id) || w.Book.entry(id) != nil || w.Book.drafts[id] != nil
}

// Window contains the three current values and a read-only description of
// this run. Storage identifies the active store without granting write access.
type Window struct {
	OutputID string
	Output   *readingcontrol.Text

	Book         Book
	Library      Library
	Panel        State
	Registry     commandschema.Registry
	Adjustment   func(string) FormAdjustment
	Text         func(string) string
	Run, Storage string
	Stored       bool
}

func (w Window) DraftToken(d *Draft) string { return DraftToken(w.Run, w.Storage, d) }
