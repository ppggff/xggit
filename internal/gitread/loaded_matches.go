package gitread

// loadedMatches belongs to one scan. Allocate the bitset at the first hit.
// count is the number of rows, including repeated occurrences of an ID.
type loadedMatches struct {
	words []uint64
	count int
}

func (m *loadedMatches) add(row, size int) {
	if m.words == nil {
		m.words = make([]uint64, (size+63)/64)
	}
	word, bit := row/64, uint64(1)<<(row%64)
	if m.words[word]&bit == 0 {
		m.words[word] |= bit
		m.count++
	}
}

func (m loadedMatches) has(row int) bool {
	return m.words != nil && m.words[row/64]&(1<<(row%64)) != 0
}

// Matching one occurrence of an object still selects every copy in Git
// order. Only the smaller side of the partition needs a membership table.
// Git may add author, committer and ref hits to this same table.
func (m loadedMatches) membership(ids []string) map[string]bool {
	n := min(m.count, len(ids)-m.count)
	wanted := make(map[string]bool, n)
	if n == 0 {
		return wanted
	}
	if n == m.count {
		for i, id := range ids {
			if m.has(i) {
				wanted[id] = true
			}
		}
		return wanted
	}
	// Most rows matched. Only remember IDs that might still be missing.
	for i, id := range ids {
		if !m.has(i) {
			wanted[id] = false
		}
	}
	for i, id := range ids {
		if m.has(i) {
			if _, pending := wanted[id]; pending {
				wanted[id] = true
			}
		}
	}
	return wanted
}

func (m loadedMatches) remaining(ids []string) []string {
	if m.count == 0 {
		return ids
	}
	if m.count == len(ids) {
		return nil
	}
	missing := make([]string, 0, len(ids)-m.count)
	for i, id := range ids {
		if !m.has(i) {
			missing = append(missing, id)
		}
	}
	return missing
}
