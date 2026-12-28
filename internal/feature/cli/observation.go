package cli

import (
	"slices"
	"xggit/internal/cmdexec"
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
	Builtins    [][4]string
}

// Revision belongs to a single run on the UI thread. Display-only additions
// must be made after Observe, even when the command itself displays a query.
type Revision struct {
	number      uint64
	fingerprint [32]byte
	initialized bool
}

func (r Revision) Observe(run string, snapshot any) (Revision, cmdkernel.StateToken) {
	fingerprint := cmdkernel.StateFingerprint(snapshot)
	if !r.initialized || fingerprint != r.fingerprint {
		r = Revision{number: r.number + 1, fingerprint: fingerprint, initialized: true}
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

func LoadState(j cmdexec.LoadStatus, loaded, pending bool) string {
	if j.Busy {
		return "loading"
	}
	if j.Err != "" {
		return "error"
	}
	if pending {
		return "unloaded"
	}
	if loaded || j.Completed {
		return "loaded"
	}
	if j.Result == "canceled" {
		return "canceled"
	}
	return "unloaded"
}
