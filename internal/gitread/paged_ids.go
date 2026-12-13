package gitread

import (
	"bytes"
	"context"
	"encoding/hex"
	"math"
	"slices"
)

// A local paged view retains the fixed traversal but only needs a small
// subset of its textual IDs at a time. Keep the full object names in Git
// order, never abbreviated. The original index can remain published.
type packedHistoryIDs struct {
	raw   []byte
	width int // bytes per object ID
}

func decodeOID(dst []byte, id string) bool {
	if len(id) != len(dst)*2 {
		return false
	}
	for i := range dst {
		a, b := lowerHexDigit[id[2*i]], lowerHexDigit[id[2*i+1]]
		if a == 0 || b == 0 {
			return false
		}
		dst[i] = (a-1)<<4 | (b - 1)
	}
	return true
}

// CompactForPaging returns a snapshot with the same IDs and execution
// binding. Ineligible or cancelled conversions leave the original intact.
func (h *HistoryIndex) CompactForPaging(ctx context.Context) *HistoryIndex {
	if !h.TotalKnown() || h.endpoint.Host != "" || !h.query.BranchTraversal() || h.query.Follow || len(h.ids) == 0 || ctx.Err() != nil {
		return h
	}
	width := len(h.ids[0])
	if width != 40 && width != 64 || len(h.ids) > math.MaxInt/(width/2) {
		return h
	}
	raw := make([]byte, len(h.ids)*(width/2))
	dst := raw
	for i, id := range h.ids {
		if i%1024 == 0 && ctx.Err() != nil {
			return h
		}
		if !decodeOID(dst[:width/2], id) {
			return h
		}
		dst = dst[width/2:]
	}
	if ctx.Err() != nil {
		return h
	}
	next := *h
	next.ids = nil
	next.packed = &packedHistoryIDs{raw, width / 2}
	return &next
}

// HasPackedIDs distinguishes a compact backing store from the original
// textual index when deciding whether to cache an entire paged traversal.
func (h *HistoryIndex) HasPackedIDs() bool { return h != nil && h.packed != nil }

func (h *HistoryIndex) Len() int {
	if h.packed == nil {
		return len(h.ids)
	}
	return len(h.packed.raw) / h.packed.width
}

func (h *HistoryIndex) Position(id string) int {
	p := h.packed
	if p == nil {
		return slices.Index(h.ids, id)
	}
	var tmp [32]byte
	if !decodeOID(tmp[:p.width], id) {
		return -1
	}
	for i := 0; i < len(p.raw); i += p.width {
		if p.raw[i] == tmp[0] && bytes.Equal(p.raw[i:i+p.width], tmp[:p.width]) {
			return i / p.width
		}
	}
	return -1
}

// Decode exactly the requested range in small independent blocks. A row
// may retain a block of text, never the whole traversal's binary storage.
func (h *HistoryIndex) idRange(start, end int) []string {
	p := h.packed
	if p == nil {
		return h.ids[start:end]
	}
	width := 2 * p.width
	ids := make([]string, 0, end-start)
	var scratch [historyIDBlockBytes]byte
	for start < end {
		stop := min(end, start+len(scratch)/width)
		n := hex.Encode(scratch[:], p.raw[start*p.width:stop*p.width])
		block := string(scratch[:n])
		for len(block) > 0 {
			ids = append(ids, block[:width])
			block = block[width:]
		}
		start = stop
	}
	return ids
}
