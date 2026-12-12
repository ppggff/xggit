package gitread

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
)

// Both bounded log pages and streaming walks use historyRecordFormat.
// Every retained field must own its bytes before the next scanner read.
const historyFieldCount = 9

type historyFields struct {
	ids      []string // Optional fixed order for --no-walk reads.
	slot     int
	recent   [64]string // Bounded candidates from earlier parent fields.
	row      Commit
	identity CommitIdentity
}

// A date-order walk often interleaves short runs from different branches.
// Use two prefix bytes only to find a candidate. A collision costs a copy.
func (f *historyFields) parentSlot(a, b byte) int {
	return (int(a)*31 + int(b)) % len(f.recent)
}

func (f *historyFields) read(i int, raw []byte, names historyIdentities) {
	switch i {
	case 0:
		id := bytes.TrimSpace(raw)
		// Decode mismatches normally. Git's failure takes precedence over
		// the final order and length checks after the stream finishes.
		if f.slot < len(f.ids) && string(id) == f.ids[f.slot] {
			f.row.OID = f.ids[f.slot]
			break
		}
		if len(id) == 40 || len(id) == 64 {
			if prev := f.recent[f.parentSlot(id[0], id[1])]; string(id) == prev {
				f.row.OID = prev
				break
			}
		}
		f.row.OID = string(id)
	case 1:
		if f.slot+1 < len(f.ids) {
			if string(raw) == f.ids[f.slot+1] {
				f.row.Parents = []string{f.ids[f.slot+1]}
				break
			}
			// An arbitrary selection may have no local parent edges.
			const ahead = 4
			if p := findIndexedParent(raw, f.ids[:min(len(f.ids), f.slot+1+ahead)], f.slot); p != "" {
				f.row.Parents = []string{p}
				break
			}
		}
		f.row.Parents = strings.Fields(string(raw))
		// A retained row must not pin a very wide merge through its ID.
		if len(raw) <= 2*64+1 {
			for _, id := range f.row.Parents {
				if len(id) == 40 || len(id) == 64 {
					f.recent[f.parentSlot(id[0], id[1])] = id
				}
			}
		}
	case 2:
		f.row.Author = names.intern(raw)
	case 3:
		f.identity.Email = names.intern(raw)
	case 4:
		// Full records historically keep ParseInt's value even for malformed
		// or out-of-range stamps. Summary validation is separate.
		f.row.Time, _ = strconv.ParseInt(string(raw), 10, 64)
	case 5:
		f.identity.Committer = names.intern(raw)
	case 6:
		f.identity.CommitTime, _ = strconv.ParseInt(string(raw), 10, 64)
	case 7:
		f.identity.CommitterEmail = names.intern(raw)
	case 8:
		f.row.Message = string(bytes.TrimRight(raw, "\n"))
	}
}

func (f *historyFields) finish(pool historyIdentityPool) (Commit, error) {
	if !validOID(f.row.OID) {
		return Commit{}, errors.New("提交 ID 格式错误")
	}
	f.row.setIdentity(f.identity, pool)
	return f.row, nil
}

func parseCommits(b []byte) ([]Commit, error) {
	if len(b) == 0 {
		return nil, nil
	}
	// The bounded page also accepts a final unterminated field. Validate
	// the shape before decoding, without a slice header for every field.
	n := bytes.Count(b, []byte{0})
	if b[len(b)-1] != 0 {
		n++
	}
	if n%historyFieldCount != 0 {
		return nil, errors.New("提交数据格式错误")
	}
	out := make([]Commit, 0, min(n/historyFieldCount, 1000))
	names := make(historyIdentities)
	var f historyFields
	for range n / historyFieldCount {
		for i := range historyFieldCount {
			var raw []byte
			raw, b, _ = bytes.Cut(b, []byte{0})
			f.read(i, raw, names)
		}
		c, err := f.finish(nil)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}
