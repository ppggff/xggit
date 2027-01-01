package cmdkernel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"slices"
)

// Cancellation is a task contract, independent of command routing. Reads drop
// canceled results; a transaction must publish its actual verification/rollback
// outcome before the original task and execution settle.
type TaskCancellationPolicy uint8

const (
	DiscardCanceledRead TaskCancellationPolicy = iota + 1
	SettleCanceledTransaction
)

// Related identifies a consequence published by an admitted coordinator.
// A name in this list is never a direct capability of the original action.
type Related struct {
	Source      string
	Effect      string
	AfterCommit bool
}

type ResultContract struct {
	command      string
	related      []Related
	ID           string   `json:"id"`
	Effects      []string `json:"effects"`
	TaskPolicies []string `json:"taskPolicies"`
	Tasks        string   `json:"tasks"`
	Notification string   `json:"notification"`
}

// ResultSpec is the immutable registration. Resolving a menu item, a
// target, or a schema copies the handle without copying permission lists.
// A caller that needs the public contract or an executing copy gets its
// own mutable slices. Related effects remain private to the kernel.
type ResultSpec struct{ contract ResultContract }

func (r ResultContract) Freeze() ResultSpec {
	return ResultSpec{contract: r.detached()}
}
func (s ResultSpec) Snapshot() ResultContract    { return s.contract.detached() }
func (s ResultSpec) BoundTo(command string) bool { return s.contract.BoundTo(command) }
func (r ResultContract) detached() ResultContract {
	r.Effects = slices.Clone(r.Effects)
	r.TaskPolicies = slices.Clone(r.TaskPolicies)
	return r
}

// Bind installs one command's exact publications. The private list can be
// shared between immutable specifications without exposing writable storage.
func (r ResultContract) Bind(command string, related []Related) ResultContract {
	r.command = command
	r.related = slices.Clone(related)
	return r
}

// WithRelatedEffect extends only the current invocation (for example one
// started in a still-visible command picker). It never mutates a sibling.
func (r ResultContract) WithRelatedEffect(v Related) ResultContract {
	if !slices.Contains(r.related, v) {
		r.related = append(slices.Clip(r.related), v)
	}
	return r
}
func (r ResultContract) Related() []Related { return slices.Clone(r.related) }

// BoundTo is checked alongside the registered route. An anonymous contract
// used by a fixture can never be installed as a built-in command.
func (r ResultContract) BoundTo(command string) bool {
	return command != "" && r.command == command
}

func (r ResultContract) Allows(command, source, kind string, committed bool) bool {
	if kind == "" || r.command != "" && command != r.command {
		return false
	}
	if source == "" {
		return slices.Contains(r.Effects, kind)
	}
	for _, rule := range r.related {
		if rule.Source == source && rule.Effect == kind && (!rule.AfterCommit || committed) {
			return true
		}
	}
	return false
}

func (r ResultContract) AllowsTask(policy TaskCancellationPolicy) bool {
	if policy != DiscardCanceledRead && policy != SettleCanceledTransaction {
		return false
	}
	mode := "read"
	if policy == SettleCanceledTransaction {
		mode = "transaction"
	}
	return slices.Contains(r.TaskPolicies, mode)
}

func Key(v any) string {
	sum := StateFingerprint(v)
	return hex.EncodeToString(sum[:])
}

type StateToken struct {
	Run      string `json:"run"`
	Revision uint64 `json:"revision"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Hash the same deterministic JSON as json.Marshal without materializing a
// second copy of every page and command. Discard partial output on errors.
func StateFingerprint(v any) [sha256.Size]byte {
	h := sha256.New()
	if err := jsonv2.MarshalWrite(h, v, json.DefaultOptionsV1()); err != nil {
		return sha256.Sum256(nil)
	}
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

// AllowsAsync excludes a sequence barrier without a read or transaction.
func (r ResultContract) AllowsAsync() bool {
	return slices.Contains(r.TaskPolicies, "read") || slices.Contains(r.TaskPolicies, "transaction")
}
