package app

// Cross-feature coordination. Number a live repository independently of catalog entries and
// page selections.

// commandIdentity numbers the sessions; no two have ever had the same one.
func (s *session) commandIdentity() uint64 {
	if s.commandEpoch == 0 {
		s.commandEpoch = historyCommandIdentity.Add(1)
	}
	return s.commandEpoch
}
