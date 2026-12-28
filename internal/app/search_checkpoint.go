package app

// Cross-feature coordination. Match saved search inputs and reading positions to the
// requested and displayed results.

func captureSearchRecordInputs(p *page, v *pageInputs) {
	v.savedSearchPanel = p.searchPanel.Save()
}

func installSearchRecordInputs(p *page, v *pageInputs) {
	p.searchPanel = p.searchPanel.Restored(v.savedSearchPanel)
}

func captureMatchReading(p *page, v *pageReading) {
	p.captureSearchComponentPose()
	v.savedMatches = p.search.Save()
}

func installMatchReading(p *page, v *pageReading) {
	p.search = p.search.ScrolledTo(v.savedMatches)
}

func capturePageSearch(p *page, v *savedPage) {
	v.savedSearch = p.search.Applied().Save()
}

func installPageSearch(p *page, v *savedPage) {
	p.search = p.search.Within(v.SearchSubset)
}

func captureEarlierSearch(p *page, v *savedPage) {
	v.savedSearch = v.savedSearch.WithLegacySearch(v.Kind, v.Inputs != nil, v.SearchText, v.Query.Text)
}

func captureWaitingSearch(p *page, v *savedPage) {
	p.saveWaitingSearch(v)
}
