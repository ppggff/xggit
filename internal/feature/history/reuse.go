package history

// ReusableFile reports a file history that still describes a single tip,
// without any extra conditions the new navigation did not request.
func (s State) ReusableFile() bool {
	q := s.query
	return q.Text == "" && q.Since == "" && q.Until == "" && len(q.Filters) == 0 && len(q.Exact) == 0 && len(q.Tips) == 1
}
