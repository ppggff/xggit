package catalog

import (
	"errors"

	"xggit/internal/repocatalog"
)

// OpeningSource freezes the identity that a user request must discover.
// Delivery resolves the path again. An explicit open may register a new
// source, whereas startup reads must retain their original binding.
type OpeningSource struct {
	location        string
	ref             repocatalog.Reference
	known, archived bool
	expected        string
}

func CaptureOpening(store *repocatalog.Store, location string, lookup func(string) (repocatalog.Reference, bool)) OpeningSource {
	ref, ok := lookup(location)
	v := OpeningSource{location: location, ref: ref, known: ok}
	if ok {
		entry := store.Snapshot().Entries[ref.EntryID]
		v.expected = entry.Sources[ref.SourceID].CanonicalIdentity
		v.archived = entry.Archived
	}
	return v
}
func (v OpeningSource) ClosedReading(automatic bool) (repocatalog.Reference, bool) {
	return v.ref, v.known && !automatic
}
func (v OpeningSource) ExpectedIdentity() (string, error) {
	if v.archived {
		return "", errors.New("请先恢复已归档条目")
	}
	return v.expected, nil
}
func (v OpeningSource) Check(store *repocatalog.Store, lookup func(string) (repocatalog.Reference, bool)) error {
	if ref, ok := lookup(v.location); ok {
		entry := store.Snapshot().Entries[ref.EntryID]
		if entry.Archived || v.expected != "" && entry.Sources[ref.SourceID].CanonicalIdentity != v.expected {
			return errors.New("仓库来源已变化，请重新选择")
		}
	}
	return nil
}
