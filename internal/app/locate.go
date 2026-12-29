package app

// Cross-feature coordination. Retire the page restore superseded by a location.

// A successful location retires the old saved reading before issuing its
// own detail selection. Any superseded primary read was stopped at admission.
func (p *page) installLocatedReading() {
	p.clearPrimaryTarget()
	p.installPendingDetail(p.detail.ReopenFile(""))
}
