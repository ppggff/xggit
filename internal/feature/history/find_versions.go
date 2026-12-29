package history

// FindVersions separates an explicit user intent from a change in the
// published highlights. Receipts follow the former; frames follow the latter.
// Neither counter is saved with the page.
type FindVersions struct{ intent, revision uint64 }

func (v FindVersions) Intent() uint64   { return v.intent }
func (v FindVersions) Revision() uint64 { return v.revision }
func (v *FindVersions) Requested(inputChanged bool) {
	v.intent++
	if inputChanged {
		v.revision++
	}
}
func (v *FindVersions) Published() { v.revision++ }
func (v *FindVersions) Converted(route InputRoute) {
	if route.Convert {
		v.revision++
	}
}
func (v *FindVersions) Reading(window *PreparedWindow) {
	if window.Expansion == nil {
		v.intent++
	}
}
