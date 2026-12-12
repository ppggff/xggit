package diagnostic

import "slices"

// Bytes retain exact output, including NUL/non-UTF8; JSON uses base64 for them.
// Environment variables are deliberately never recorded.
type Detail struct {
	Executable                                                        string
	Args                                                              []string
	Stdin, Stdout, Stderr                                             []byte
	InputBytes, OutputBytes, ErrorBytes                               int64
	CommandTruncated, InputTruncated, OutputTruncated, ErrorTruncated bool
	Incomplete                                                        bool
	Omitted                                                           string `json:",omitempty"`
}

// CloneEntry transfers a fixed record snapshot without sharing mutable output
// or argument buffers with a console, reader, or accepted export.
func CloneEntry(e Entry) Entry {
	e.Detail = cloneDetail(e.Detail)
	return e
}

func cloneDetail(d *Detail) *Detail {
	if d == nil {
		return nil
	}
	v := *d
	v.Args = slices.Clone(d.Args)
	v.Stdin = slices.Clone(d.Stdin)
	v.Stdout = slices.Clone(d.Stdout)
	v.Stderr = slices.Clone(d.Stderr)
	return &v
}
func detailSize(d *Detail) int {
	if d == nil {
		return 0
	}
	size := 128 + 16*len(d.Args) + len(d.Executable) + len(d.Stdin) + len(d.Stdout) + len(d.Stderr)
	for _, a := range d.Args {
		size += len(a)
	}
	return size
}
func (s *Store) trimDetailsLocked() {
	size := 0
	// The ring and active spans overlap. A conservative first pass avoids
	// constructing an ID set for every Git operation, even without details.
	for i := range s.entries {
		size += detailSize(s.entries[i].Detail)
	}
	for _, e := range s.active {
		size += detailSize(e.Detail)
	}
	if size <= DetailBudget {
		return
	}
	// Each ID has at most one ring slot. Only active spans outside the
	// ring count separately, including spans that have aged out of it.
	for i := range s.entries {
		if active, ok := s.active[s.entries[i].ID]; ok {
			size -= detailSize(active.Detail)
		}
	}
	for i := range s.entries {
		if size <= DetailBudget {
			break
		}
		e := s.entries[i]
		size -= detailSize(e.Detail)
		s.entries[i].Detail = nil
		if v, ok := s.active[e.ID]; ok {
			v.Detail = nil
			s.active[e.ID] = v
		}
	}
	if size > DetailBudget {
		for id, e := range s.active {
			if size <= DetailBudget {
				break
			}
			size -= detailSize(e.Detail)
			e.Detail = nil
			s.active[id] = e
		}
	}
}
