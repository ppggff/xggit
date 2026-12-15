package filebodyui

// Source is a read-only report handle. It exposes neither native editors nor
// callbacks, and cannot submit commands or install business state.
type Source struct {
	runtime *Runtime
	scene   string
	mount   uint64
}

func (r *Runtime) Source(scene string) Source {
	n := r.readers[scene]
	if n == nil {
		return Source{}
	}
	return Source{runtime: r, scene: scene, mount: n.mountID}
}
func (s Source) Read() (Report, bool) {
	if !s.Owns(s.mount) {
		return Report{}, false
	}
	return s.runtime.Reading(s.scene)
}

func (s Source) Owns(mount uint64) bool {
	if s.runtime == nil || mount != s.mount {
		return false
	}
	n := s.runtime.readers[s.scene]
	return n != nil && n.mountID == mount
}

// ViewportRows is sampled only on request from the last mounted reader.
// A detached reader or an unmeasured frame cannot confirm visibility.
func (s Source) ViewportRows(side string, limit int) []int {
	if !s.Owns(s.mount) || limit < 1 {
		return nil
	}
	n := s.runtime.readers[s.scene]
	if n.kind == "diff" && n.diff != nil && (side == "old" || side == "new") {
		return n.diff.ViewportRows(side == "old", limit)
	}
	if n.kind != "source" || side != "source" || n.code == nil || n.code.ViewportHeight() <= 0 {
		return nil
	}
	first, last := n.code.VisibleLines()
	folds := n.code.SnapshotReading().Folds
	var rows []int
	for i := max(first, 0); i <= last && len(rows) < limit; i++ {
		hidden := false
		for _, span := range folds {
			if i > span[0] && i <= span[1] {
				i = span[1]
				hidden = true
				break
			}
		}
		if !hidden {
			rows = append(rows, i)
		}
	}
	return rows
}
