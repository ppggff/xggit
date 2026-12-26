package app

// A mode request is not an applied reading state until its data is ready.
func requestedDetailMode(p *page) int {
	if p.detail.next.mode != nil {
		return *p.detail.next.mode
	}
	return p.mode
}
