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
	row      Commit
	identity CommitIdentity
}

func (f *historyFields) read(i int, raw []byte, names historyIdentities) {
	switch i {
	case 0:
		f.row.OID = string(bytes.TrimSpace(raw))
	case 1:
		f.row.Parents = strings.Fields(string(raw))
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
