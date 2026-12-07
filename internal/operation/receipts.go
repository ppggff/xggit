package operation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

const (
	ReceiptVersion       = 1
	MaxReceiptBytes      = 16 << 10
	MaxReceiptHistory    = 32 << 10
	MaxReceiptPayload    = 24 << 10
	MaxReceipts          = 64
	MaxReceiptExecutions = 16
)

// Receipts are observations of committed effects, never executable commands or
// undo payloads. Targets are versioned kernel JSON; no app/runtime dependency.
type ReceiptToken struct {
	Run      string `json:"run"`
	Revision uint64 `json:"revision"`
}
type Effect struct {
	Kind   string          `json:"kind"`
	Before json.RawMessage `json:"before"`
	After  json.RawMessage `json:"after"`
}
type Receipt struct {
	ExecutionID    string       `json:"executionId"`
	Sequence       uint64       `json:"sequence"`
	CommittedToken ReceiptToken `json:"committedToken"`
	Effects        []Effect     `json:"effects"`
}
type ReceiptExecution struct {
	ID      string `json:"executionId"`
	Command string `json:"commandId"`
	Route   string `json:"route"`
	Through uint64 `json:"through"`
	Omitted uint64 `json:"omitted"`
}
type ReceiptHistory struct {
	Version    int                `json:"version"`
	Executions []ReceiptExecution `json:"executions"`
	Items      []Receipt          `json:"items"`
	Untracked  bool               `json:"untracked,omitempty"`
}
type ReceiptSummary struct {
	Available bool   `json:"available"`
	Count     int    `json:"count"`
	Omitted   uint64 `json:"omitted"`
	Untracked bool   `json:"untracked"`
}

func (h *ReceiptHistory) Summary() ReceiptSummary {
	if h == nil {
		return ReceiptSummary{}
	}
	v := ReceiptSummary{Available: true, Count: len(h.Items), Untracked: h.Untracked}
	for _, e := range h.Executions {
		v.Omitted = addCount(v.Omitted, e.Omitted)
	}
	return v
}
func addCount(a, b uint64) uint64 {
	if ^uint64(0)-a < b {
		return ^uint64(0)
	}
	return a + b
}
func receiptIdentity(s string, limit int) bool {
	if s == "" || len(s) > limit {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_' || c == ':') {
			return false
		}
	}
	return true
}
func cloneReceipts(h *ReceiptHistory) *ReceiptHistory {
	if h == nil {
		return nil
	}
	v := *h
	v.Executions = slices.Clone(h.Executions)
	v.Items = slices.Clone(h.Items)
	for i := range v.Items {
		v.Items[i].Effects = slices.Clone(v.Items[i].Effects)
		for j := range v.Items[i].Effects {
			e := &v.Items[i].Effects[j]
			e.Before = slices.Clone(e.Before)
			e.After = slices.Clone(e.After)
		}
	}
	return &v
}
func validReceipt(r Receipt) bool {
	if !receiptIdentity(r.ExecutionID, 80) || r.Sequence == 0 || !receiptIdentity(r.CommittedToken.Run, 80) || len(r.Effects) == 0 || len(r.Effects) > 64 {
		return false
	}
	for _, e := range r.Effects {
		if !receiptIdentity(e.Kind, 128) {
			return false
		}
		for _, raw := range []json.RawMessage{e.Before, e.After} {
			raw = bytes.TrimSpace(raw)
			if len(raw) == 0 || raw[0] != '{' || !json.Valid(raw) {
				return false
			}
		}
	}
	return true
}

// Capture registers instrumentation, including a command that commits no
// effect. Legacy records without this field retain their unknown coverage.
func (s *Store) Capture(id, execution, command, route string) bool {
	if !receiptIdentity(execution, 80) || !receiptIdentity(command, 128) || route != "dedicated" && route != "compatibility" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := s.captureLocked(id, execution, command, route)
	s.changedLocked(id)
	return ok
}

func (s *Store) captureLocked(id, execution, command, route string) bool {
	for _, r := range s.entries {
		if r.ID != id && r.Receipts != nil {
			for _, e := range r.Receipts.Executions {
				if e.ID == execution {
					return false
				}
			}
		}
	}
	for i := range s.entries {
		r := &s.entries[i]
		if r.ID != id {
			continue
		}
		if r.Receipts == nil {
			r.Receipts = &ReceiptHistory{Version: ReceiptVersion, Items: []Receipt{}}
		}
		h := r.Receipts
		for _, e := range h.Executions {
			if e.ID == execution {
				return e.Command == command && e.Route == route
			}
		}
		if len(h.Executions) == MaxReceiptExecutions {
			if !h.Untracked {
				h.Untracked = true
			}
			return false
		}
		h.Executions = append(h.Executions, ReceiptExecution{ID: execution, Command: command, Route: route})
		return true
	}
	return false // Cleared/evicted records must never be re-created.
}

// AppendReceipt receives owner-thread, increasing sequences. The high-water
// mark advances even when the payload is omitted, so duplicates never inflate
// omission counts or reinsert previously skipped effects.
func (s *Store) AppendReceipt(id string, receipt Receipt) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.appendReceiptLocked(id, receipt) {
		return false
	}
	s.changedLocked(id)
	return true
}

func (s *Store) appendReceiptLocked(id string, receipt Receipt) bool {
	for i := range s.entries {
		r := &s.entries[i]
		if r.ID != id || r.Receipts == nil {
			continue
		}
		return appendHistoryReceipt(r.Receipts, receipt)
	}
	return false
}

func appendHistoryReceipt(h *ReceiptHistory, receipt Receipt) bool {
	index := slices.IndexFunc(h.Executions, func(e ReceiptExecution) bool { return e.ID == receipt.ExecutionID })
	if index < 0 || receipt.Sequence == 0 || receipt.Sequence <= h.Executions[index].Through {
		return false
	}
	e := &h.Executions[index]
	e.Omitted = addCount(e.Omitted, receipt.Sequence-e.Through-1)
	e.Through = receipt.Sequence
	encoded, err := json.Marshal(receipt)
	size := 0
	for _, item := range h.Items {
		b, _ := json.Marshal(item)
		size += len(b)
	}
	if err != nil || !validReceipt(receipt) || len(encoded) > MaxReceiptBytes || size+len(encoded) > MaxReceiptPayload || len(h.Items) == MaxReceipts {
		e.Omitted = addCount(e.Omitted, 1)
	} else {
		v := cloneReceipts(&ReceiptHistory{Items: []Receipt{receipt}})
		h.Items = append(h.Items, v.Items[0])
	}
	return true
}

// ReceiptSnapshot does not copy the descriptive before/after state payloads.
func (s *Store) ReceiptSnapshot(id string) (*ReceiptHistory, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.entries {
		if r.ID == id {
			return s.receiptProjectionLocked(r), true
		}
	}
	return nil, false
}

func validateReceipts(h *ReceiptHistory) error {
	if h == nil {
		return nil
	}
	b, err := json.Marshal(h)
	if err != nil || h.Version != ReceiptVersion || len(b) > MaxReceiptHistory || len(h.Executions) == 0 || len(h.Executions) > MaxReceiptExecutions || len(h.Items) > MaxReceipts {
		return fmt.Errorf("invalid receipt history")
	}
	cursors := map[string]ReceiptExecution{}
	counts := map[string]uint64{}
	last := map[string]uint64{}
	size := 0
	for _, e := range h.Executions {
		if !receiptIdentity(e.ID, 80) || !receiptIdentity(e.Command, 128) || e.Route != "dedicated" && e.Route != "compatibility" || e.Omitted > e.Through {
			return fmt.Errorf("invalid receipt execution")
		}
		if _, exists := cursors[e.ID]; exists {
			return fmt.Errorf("duplicate receipt execution")
		}
		cursors[e.ID] = e
	}
	for _, r := range h.Items {
		e, found := cursors[r.ExecutionID]
		b, err := json.Marshal(r)
		if !found || !validReceipt(r) || r.Sequence <= last[r.ExecutionID] || r.Sequence > e.Through || err != nil || len(b) > MaxReceiptBytes {
			return fmt.Errorf("invalid or duplicate receipt")
		}
		last[r.ExecutionID] = r.Sequence
		counts[r.ExecutionID]++
		size += len(b)
	}
	if size > MaxReceiptPayload {
		return fmt.Errorf("receipt payload exceeds limit")
	}
	for id, e := range cursors {
		if counts[id] != e.Through-e.Omitted {
			return fmt.Errorf("inconsistent receipt coverage")
		}
	}
	return nil
}
