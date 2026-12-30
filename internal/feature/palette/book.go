// Package palette owns command forms, the library and user-editable definitions.
package palette

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
	"xggit/internal/commandschema"
	"xggit/internal/stdreader"
)

type Entry struct {
	ID, Name, Kind string
	Record         *commandschema.Definition
	Raw            json.RawMessage
	Issues         []commandschema.Issue
	operands       []commandschema.Operand
}

func decodeDefinitionEntries(raw []json.RawMessage) []Entry {
	out := make([]Entry, 0, len(raw))
	counts := map[string]int{}
	for _, r := range raw {
		var h struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(r, &h)
		counts[h.ID]++
	}
	for i, r := range raw {
		var d commandschema.Definition
		e := Entry{ID: fmt.Sprintf("unavailable.%d", i), Name: "不可用定义", Kind: "preset", Raw: bytes.Clone(r)}
		var header struct{ ID, Name, Kind string }
		_ = json.Unmarshal(r, &header)
		if commandschema.UserID(header.ID) && counts[header.ID] == 1 {
			e.ID = header.ID
		}
		if utf8.ValidString(header.Name) && len(header.Name) <= 128 && strings.TrimSpace(header.Name) != "" {
			e.Name = header.Name
		}
		if header.Kind == "composite" {
			e.Kind = header.Kind
		}
		if err := commandschema.StrictJSON(r, &d); err != nil || d.Version != commandschema.Version || d.Revision == 0 || !commandschema.UserID(d.ID) || counts[d.ID] != 1 {
			e.Issues = []commandschema.Issue{{Location: "definition", Message: "定义格式、版本或身份不可用；原数据已保留"}}
		} else {
			e.Record = &d
			e.Name, e.Kind = d.Name, d.Kind
		}
		out = append(out, e)
	}
	return out
}

func definitionCatalog(entries []Entry) map[string]*commandschema.Definition {
	out := map[string]*commandschema.Definition{}
	for _, e := range entries {
		if e.Record != nil {
			out[e.ID] = e.Record
		}
	}
	return out
}

func validateDefinitionCatalog(entries []Entry, reg commandschema.Registry) []Entry {
	catalog := definitionCatalog(entries)
	for i := range entries {
		if entries[i].Record != nil {
			entries[i].Issues = reg.Validate(entries[i].Record, catalog)
		}
	}
	for pass := 0; pass < len(entries); pass++ {
		invalid := map[string]bool{}
		for _, e := range entries {
			invalid[e.ID] = len(e.Issues) > 0 || e.Record == nil || e.Record.Archived
		}
		changed := false
		for i := range entries {
			if entries[i].Record == nil || len(entries[i].Issues) > 0 {
				continue
			}
			for _, s := range entries[i].Record.Steps {
				if invalid[s.Command] {
					entries[i].Issues = []commandschema.Issue{{Location: "dependencies", Message: "引用定义不可用，请先修正依赖"}}
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
	return withOperands(entries, catalog)
}

func withOperands(entries []Entry, catalog map[string]*commandschema.Definition) []Entry {
	for i := range entries {
		e := &entries[i]
		if e.Record != nil && !e.Record.Archived && len(e.Issues) == 0 {
			e.operands = e.Record.Operands(catalog)
		}
	}
	return entries
}

func (b Book) Operands(id string, visit func(commandschema.Operand)) {
	if e := b.entry(id); e != nil {
		for _, op := range e.operands {
			visit(op)
		}
	}
}

func (r *Book) entry(id string) *Entry {
	for i := range r.entries {
		if r.entries[i].ID == id {
			return &r.entries[i]
		}
	}
	return nil
}

func (r *Book) UsedBy(id string) []string {
	out := []string{}
	for _, e := range r.entries {
		if e.Record == nil || e.Record.Archived {
			continue
		}
		for _, s := range e.Record.Steps {
			if s.Command == id {
				out = append(out, e.ID)
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

func (r *Book) rawRecords() []json.RawMessage {
	out := make([]json.RawMessage, len(r.entries))
	for i, e := range r.entries {
		out[i] = slices.Clone(e.Raw)
	}
	return out
}

// Book is a value. Clones are only needed at the snapshot boundary and for
// the one draft being edited. Entries carry opaque records without rewriting
// invalid or future formats.
type Book struct {
	revision    uint64
	entries     []Entry
	key, status string
	drafts      map[string]*Draft
	editing     string
}

func (b Book) Unavailable(message string) Book { b.status = message; return b }
func (b Book) Load(raw []json.RawMessage, key string, reg commandschema.Registry) Book {
	b.entries = validateDefinitionCatalog(decodeDefinitionEntries(raw), reg)
	b.key = key
	return b
}
func (b Book) WithCatalog(other Book) Book { b.entries = other.entries; return b }
func (b Book) Key() string                 { return b.key }
func (b Book) Status() string              { return b.status }
func (b Book) Revision() uint64            { return b.revision }
func (b Book) Editing() string             { return b.editing }
func (b Book) HasDraft(id string) bool     { return b.drafts[id] != nil }
func (b Book) HasEntry(id string) bool     { return b.entry(id) != nil }
func (b Book) Draft(id string) *Draft      { return cloneDraft(b.drafts[id]) }
func (b Book) DraftCount() int             { return len(b.drafts) }
func (b Book) Drafts() map[string]*Draft {
	if b.drafts == nil {
		return nil
	}
	copies := make(map[string]*Draft, len(b.drafts))
	for id, v := range b.drafts {
		copies[id] = cloneDraft(v)
	}
	return copies
}
func (b Book) EntryCount() int { return len(b.entries) }

func (v Entry) clone() Entry {
	v.operands = nil
	v.Record = commandschema.Copy(v.Record)
	v.Issues = slices.Clone(v.Issues)
	v.Raw = slices.Clone(v.Raw)
	return v
}
func (b Book) Entries() []Entry {
	values := slices.Clone(b.entries)
	for i := range values {
		values[i] = values[i].clone()
	}
	return values
}
func (b Book) Entry(id string) *Entry {
	e := b.entry(id)
	if e == nil {
		return nil
	}
	x := e.clone()
	return &x
}
func (b Book) Ready(id string) *commandschema.Definition {
	e := b.entry(id)
	if e == nil || e.Record == nil || e.Record.Archived || len(e.Issues) > 0 {
		return nil
	}
	return commandschema.Copy(e.Record)
}

// A reader report preserves the identity of this editing session. Replacing
// a draft after a command creates a new one, even for identical document text.
func (b Book) updated(id string, update func(*Draft)) Book {
	d := b.drafts[id]
	if d == nil {
		return b
	}
	x := *d
	update(&x)
	b.drafts = maps.Clone(b.drafts)
	b.drafts[id] = &x
	return b
}
func (b Book) WithReading(id string, v stdreader.ReadingState) Book {
	return b.updated(id, func(d *Draft) { d.Reading = CloneReading(&v) })
}
func (b Book) WithReaderAction(id string, v stdreader.ReadingState, reveal, focus bool) Book {
	return b.updated(id, func(d *Draft) {
		d.Reading = CloneReading(&v)
		d.readerEpoch++
		d.bodyReveal = reveal
		if focus {
			d.bodyFocusSerial++
		}
	})
}
func (b Book) WithRejectedEdit(id string) Book {
	return b.updated(id, func(d *Draft) { d.nativeRejectSerial++ })
}

func (b Book) SameDraft(id string, d *Draft) bool {
	curr := b.drafts[id]
	return curr != nil && d != nil && curr.stamp == d.stamp
}

// WithEntries installs a detached copy of an already checked in-memory catalog.
// Files and workspace snapshots go through the validating loaders.
func (b Book) WithEntries(values []Entry) Book {
	entries := Book{entries: values}.Entries()
	b.entries = withOperands(entries, definitionCatalog(entries))
	return b
}

// WithDrafts takes a detached in-memory value, preserving a draft's current
// version. Workspace restore resets native references and starts a new version.
func (b Book) WithDrafts(drafts map[string]*Draft) Book {
	b.drafts = Book{drafts: drafts}.Drafts()
	for _, d := range b.drafts {
		if d != nil {
			d.stamp = new(byte)
		}
	}
	return b
}
