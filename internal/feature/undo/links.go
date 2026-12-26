package undo

import (
	"encoding/json"
	"strings"
	"xggit/internal/cmdkernel"
)

// Reference is provenance only. It is not an instruction to run an effect.
type Reference struct {
	Version     int                  `json:"version"`
	OperationID string               `json:"operationId,omitempty"`
	ExecutionID string               `json:"executionId"`
	CommandID   string               `json:"commandId"`
	Sequence    uint64               `json:"sequence"`
	Effect      string               `json:"effect"`
	Token       cmdkernel.StateToken `json:"committedToken"`
	PayloadKey  string               `json:"payloadKey"`
}

func CloneReference(v *Reference) *Reference {
	if v == nil {
		return nil
	}
	c := *v
	return &c
}
func Identity(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(".-_:", c)) {
			return false
		}
	}
	return true
}
func (v *Reference) Valid(key string) bool {
	return v == nil || v.Version == 1 && Identity(v.ExecutionID, 80) && Identity(v.CommandID, 128) && Identity(v.Effect, 128) && Identity(v.Token.Run, 80) && v.Sequence > 0 && (v.OperationID == "" || Identity(v.OperationID, 80)) && v.PayloadKey == key
}
func Key[T Record[T]](v T) string { return cmdkernel.Key(v.InversePayload()) }
func SamePayload[T Record[T]](a, b T) bool {
	return a.Metadata().ID == b.Metadata().ID && Key(a) == Key(b)
}

func Fits[T Record[T]](v T) bool {
	payload, err := json.Marshal(v.InversePayload())
	if err != nil || len(payload) > PayloadLimit {
		return false
	}
	m := v.Metadata()
	b, err := json.Marshal(struct {
		ID             string
		Origin, Latest *Reference
		Group          *Group
	}{m.ID, m.Origin, m.Latest, m.Group})
	return err == nil && len(b) <= ProvenanceLimit
}

// Normalize removes unsupported associations but preserves the stored
// inverse where a legacy record has no usable receipt.
func Normalize[T Record[T]](v T, origin string) T {
	m := v.Metadata()
	if !ValidGroup(m.Group) {
		m.Group = nil
	}
	if !Identity(m.ID, 80) {
		return v.WithMetadata(Metadata{Kind: m.Kind})
	}
	key := ""
	if m.Origin != nil || m.Latest != nil {
		key = Key(v)
	}
	if m.Origin != nil && (!m.Origin.Valid(key) || m.Origin.Effect != origin) {
		m.Origin = nil
	}
	if m.Origin == nil {
		m.Group = nil
	}
	if latest := m.Latest; latest != nil && (!latest.Valid(key) || !((latest.CommandID == "history.undo" && latest.Effect == "undo.applied") || (latest.CommandID == "history.redo" && latest.Effect == "redo.applied"))) {
		m.Latest = nil
	}
	return v.WithMetadata(m)
}

// Entry is the bounded public projection. The payload never escapes in it.
type Entry struct {
	GroupRemaining int        `json:"groupRemaining,omitempty"`
	Group          *Group     `json:"group,omitempty"`
	ID             string     `json:"id,omitempty"`
	Kind           string     `json:"kind"`
	PayloadKey     string     `json:"payloadKey"`
	Linked         bool       `json:"linked"`
	Origin         *Reference `json:"origin,omitempty"`
	Latest         *Reference `json:"latest,omitempty"`
}

func Describe[T Record[T]](stack []T) *Entry {
	if len(stack) == 0 {
		return nil
	}
	top := stack[len(stack)-1]
	m := top.Metadata()
	out := &Entry{Group: CloneGroup(m.Group), ID: m.ID, Kind: m.Kind, PayloadKey: Key(top), Linked: m.Origin != nil, Origin: CloneReference(m.Origin), Latest: CloneReference(m.Latest)}
	out.GroupRemaining = groupRemaining(stack)
	return out
}

func groupRemaining[T Record[T]](stack []T) int {
	n := len(stack)
	if n == 0 {
		return 0
	}
	g := stack[n-1].Metadata().Group
	if g == nil {
		return 0
	}
	i := n - 1
	for i > 0 && SameGroup(g, stack[i-1].Metadata().Group) {
		i--
	}
	return n - i
}

// Decode keeps the last Capacity stored values before rejecting unknown or
// malformed payloads. An empty origin means that the owner refused the entry.
// Older entries cannot slip back into a truncated stack after a restart.
func Decode[S any, T Record[T]](xs []S, read func(S) (T, string)) []T {
	if len(xs) > Capacity {
		xs = xs[len(xs)-Capacity:]
	}
	var out []T
	for _, raw := range xs {
		entry, origin := read(raw)
		if origin == "" {
			continue
		}
		entry = Normalize(entry, origin)
		if Fits(entry) {
			out = append(out, entry)
		}
	}
	return out
}
