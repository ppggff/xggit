package operation

// ObservePublication retains a real effect and the snapshots of its recorded
// ancestors in one persistence update. A child execution has exactly one raw
// receipt owner. Ancestors expose descendants through a detached projection.
// This API observes facts; it cannot run, cancel, or settle business work.
func (s *Store) ObservePublication(id, command string, receipt Receipt, after []byte, ancestors []string) bool {
	if !validReceipt(receipt) || !receiptIdentity(command, 128) {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var source *Record
	for i := range s.entries {
		if s.entries[i].ID == id && s.entries[i].Status == "running" {
			source = &s.entries[i]
			break
		}
	}
	if source == nil {
		return false // Never resurrect cleared, evicted, or terminal records.
	}
	allowed := map[string]bool{}
	if source.Command != nil {
		parent := source.Command.ParentRequestID
		for parent != "" {
			var next *Record
			for i := range s.entries {
				r := &s.entries[i]
				if r.Command != nil && r.Command.RequestID == parent && r.Command.RootRequestID == source.Command.RootRequestID {
					next = r
					break
				}
			}
			if next == nil || allowed[next.ID] || next.ID == id {
				break
			}
			allowed[next.ID] = true
			parent = next.Command.ParentRequestID
		}
	}
	for _, ancestor := range ancestors {
		for _, r := range s.entries {
			if r.ID == ancestor && !allowed[ancestor] {
				return false
			}
		}
	}
	for _, r := range s.entries {
		if r.Receipts == nil {
			continue
		}
		for _, e := range r.Receipts.Executions {
			if e.ID == receipt.ExecutionID && (r.ID != id || e.Command != command || receipt.Sequence <= e.Through) {
				return false
			}
		}
	}

	if s.captureLocked(id, receipt.ExecutionID, command, "dedicated") {
		s.appendReceiptLocked(id, receipt)
	}
	changed := []string{id}
	for i := range s.entries {
		r := &s.entries[i]
		selected := r.ID == id
		for _, parent := range ancestors {
			selected = selected || r.ID == parent
		}
		if !selected || r.Status != "running" {
			continue
		}
		data, omitted := state(after)
		r.After, r.AfterApplied = data, true
		r.StateOmitted = r.StateOmitted || omitted
		if r.ID != id {
			changed = append(changed, r.ID)
		}
	}
	s.changedLocked(changed...)
	return true
}

// receiptProjectionLocked joins only the admitted request lineage, never
// labels or display snapshots. Persistent records keep unique raw executions;
// this bounded, detached query projection is never written back to disk.
func (s *Store) receiptProjectionLocked(root Record) *ReceiptHistory {
	h := cloneReceipts(root.Receipts)
	if root.Command == nil || root.Command.RequestID == "" {
		return h
	}
	requests := map[string]bool{root.Command.RequestID: true}
	selected := map[string]bool{root.ID: true}
	for changed := true; changed; {
		changed = false
		for _, r := range s.entries {
			c := r.Command
			if selected[r.ID] || c == nil || c.RequestID == "" || c.RootRequestID != root.Command.RootRequestID || !requests[c.ParentRequestID] {
				continue
			}
			selected[r.ID], requests[c.RequestID], changed = true, true, true
		}
	}
	for _, r := range s.entries {
		if r.ID == root.ID || !selected[r.ID] || r.Receipts == nil {
			continue
		}
		if h == nil {
			h = &ReceiptHistory{Version: ReceiptVersion, Items: []Receipt{}}
		}
		part := cloneReceipts(r.Receipts)
		h.Untracked = h.Untracked || part.Untracked
		for _, execution := range part.Executions {
			if len(h.Executions) == MaxReceiptExecutions {
				h.Untracked = true
				continue
			}
			// Reuse the same bounded receipt validation/omission rules without
			// mutating the store or emitting any persistence notification.
			cursor := execution
			cursor.Through, cursor.Omitted = 0, 0
			h.Executions = append(h.Executions, cursor)
			for _, item := range part.Items {
				if item.ExecutionID == execution.ID {
					appendHistoryReceipt(h, item)
				}
			}
			index := len(h.Executions) - 1
			last := &h.Executions[index]
			last.Omitted = addCount(last.Omitted, execution.Through-last.Through)
			last.Through = execution.Through
		}
	}
	return h
}
