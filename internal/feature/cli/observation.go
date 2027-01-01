package cli

import (
	"encoding/json/jsontext"
	"slices"
	"xggit/internal/automation"
	"xggit/internal/cmdkernel"
)

// Mode controls which non-revision details the caller needs.
type Mode uint8

const (
	TokenOnly Mode = iota
	ForPanel
	PublicState
)

// Do not reorder these fields. Public state and the confirmation token use the
// same wire contract, with the large page collections fingerprinted separately.
type Collections struct{ Query, Selected string }
type Observation[S any] struct {
	State       S
	Collections []Collections
	Builtins    builtinRows
}

// Each row is always [ID, title, kind, disabled reason]. Stream the exact
// array through the caller's JSON encoder without retaining another copy.
// State, command menus and gestures still share the current observation.
type builtinRows [][4]string

func (rows builtinRows) MarshalJSONTo(e *jsontext.Encoder) error {
	if rows == nil {
		return e.WriteToken(jsontext.Null)
	}
	// Stop writing at the first error, including failures inside a row.
	var err error
	emit := func(token jsontext.Token) {
		if err == nil {
			err = e.WriteToken(token)
		}
	}
	emit(jsontext.BeginArray)
	for i := range rows {
		emit(jsontext.BeginArray)
		for _, field := range rows[i] {
			emit(jsontext.String(field))
		}
		emit(jsontext.EndArray)
		if err != nil {
			return err
		}
	}
	return e.WriteToken(jsontext.EndArray)
}

// Revision belongs to a single run on the UI thread. Display-only additions
// must be made after Observe, even when the command itself displays a query.
type Revision struct {
	number      uint64
	fingerprint [32]byte
	report      automation.ReportVersion
	initialized bool
}

// A full report can replace a call without changing the visible counts.
// Compare its private identity separately so it never enters the wire data.
func (r Revision) Observe(run string, snapshot any, report automation.ReportVersion) (Revision, cmdkernel.StateToken) {
	fingerprint := cmdkernel.StateFingerprint(snapshot)
	if !r.initialized || fingerprint != r.fingerprint || report != r.report {
		r = Revision{number: r.number + 1, fingerprint: fingerprint, report: report, initialized: true}
	}
	return r, cmdkernel.StateToken{Run: run, Revision: r.number}
}

// Table is immutable. Each summary operates on the caller's short-lived frame.
// Its order is explicit, including multiple stages for the same feature.
type Table[T any] struct{ entries []Entry[T] }
type Entry[T any] struct {
	Owner string
	Fill  func(*T)
}

func Register[T any](entries ...Entry[T]) Table[T] {
	if len(entries) == 0 {
		panic("missing state summaries")
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if e.Owner == "" || e.Fill == nil || seen[e.Owner] {
			panic("invalid state summary: " + e.Owner)
		}
		seen[e.Owner] = true
	}
	return Table[T]{entries: slices.Clone(entries)}
}
func (t Table[T]) Fill(frame *T) {
	for _, e := range t.entries {
		e.Fill(frame)
	}
}
