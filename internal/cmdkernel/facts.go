package cmdkernel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"slices"
	"strings"
)

// Cancellation is a task contract, independent of command routing. Reads drop
// canceled results; a transaction must publish its actual verification/rollback
// outcome before the original task and execution settle.
type TaskCancellationPolicy uint8

const (
	DiscardCanceledRead TaskCancellationPolicy = iota + 1
	SettleCanceledTransaction
)

type ResultContract struct {
	ID           string   `json:"id"`
	Effects      []string `json:"effects"`
	TaskPolicies []string `json:"taskPolicies"`
	Tasks        string   `json:"tasks"`
	Notification string   `json:"notification"`
}

func (r ResultContract) allowsEffect(kind string) bool {

	for _, rule := range r.Effects {
		if rule == kind || strings.HasSuffix(rule, ".*") && strings.HasPrefix(kind, strings.TrimSuffix(rule, "*")) {
			return true
		}
	}
	return false
}
func (r ResultContract) AllowsTask(policy TaskCancellationPolicy) bool {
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
