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
