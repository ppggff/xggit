package navigator

import (
	"encoding/json"
	"iter"
	"slices"
	"xggit/internal/pagekind"
)

// Recents is the settings value. Page descriptors are copied on ingestion
// and observation so that neither a query nor a later load can rewrite them.
type Recents struct{ rows []Record }

func Records(rows []Record) Recents {
	r := Recents{rows: slices.Clone(rows)}
	for i := range r.rows {
		r.rows[i].PageTarget = CloneTarget(r.rows[i].PageTarget)
	}
	return r
}
func (r Recents) Save() []Record  { return Records(r.rows).rows }
func (r Recents) Len() int        { return len(r.rows) }
func (r Recents) At(i int) Record { v := r.rows[i]; v.PageTarget = CloneTarget(v.PageTarget); return v }
func (r Recents) All() iter.Seq2[int, Record] {
	return func(yield func(int, Record) bool) {
		for i := range r.rows {
			if !yield(i, r.At(i)) {
				return
			}
		}
	}
}
func (r Recents) SameEntries(other Recents) bool { return slices.Equal(r.rows, other.rows) }
func (r Recents) MarshalJSON() ([]byte, error)   { return json.Marshal(r.rows) }
func (r *Recents) UnmarshalJSON(raw []byte) error {
	var rows []Record
	if err := json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	*r = Recents{rows: rows}
	return nil
}

func (r Recents) Remember(b Record) Recents {
	b.PageTarget = CloneTarget(b.PageTarget)
	out := []Record{b}
	for _, old := range r.rows {
		if (old.Common != b.Common || (old.SourceID != "" && old.SourceID != b.SourceID) || old.Worktree != b.Worktree || old.Kind != b.Kind || old.Target != b.Target || old.Path != b.Path || old.PageKind != b.PageKind || old.TargetVersion != b.TargetVersion) && len(out) < 100 {
			out = append(out, old)
		}
	}
	return Recents{rows: out}
}

// Pending binds a still-unconfirmed activation to one candidate. Only a
// matching arrival may turn it into a recent location.
type Pending[O, P comparable] struct{ item *Candidate[O, P] }

func WaitingFor[O, P comparable](v Candidate[O, P]) Pending[O, P] { return Pending[O, P]{item: &v} }
func (p Pending[O, P]) Current() (Candidate[O, P], bool) {
	if p.item == nil {
		return Candidate[O, P]{}, false
	}
	return *p.item, true
}
func (p Pending[O, P]) Arrived(owner O, kind, target, worktree string) (Candidate[O, P], bool) {
	v, ok := p.Current()
	if !ok || v.Owner != owner || v.Kind != kind || v.Target != target {
		return Candidate[O, P]{}, false
	}
	if kind == "worktree" {
		if target != worktree {
			return Candidate[O, P]{}, false
		}
		v.Worktree = target
	} else if v.Worktree != worktree {
		return Candidate[O, P]{}, false
	}
	return v, true
}

// RecentLabel formats only the requested immutable entry. The title
// formatter never receives the stored query or the saved target.
func RecentLabel(r Recents, value string, title func(pagekind.Kind, string) string, short, tr func(string) string) string {
	for _, v := range r.rows {
		if v.Kind != "page" || RecordID(v) != value {
			continue
		}
		label := title(v.PageKind, v.Label)
		if v.PageTarget != nil {
			if rev := v.PageTarget.Revision; rev != "" {
				label += " · " + short(rev)
			}
			if v.PageTarget.Regexp {
				label += " · " + tr("正则表达式")
			}
		} else if v.TargetVersion == 0 {
			label += " · " + short(v.Target)
		}
		return label
	}
	return value
}
