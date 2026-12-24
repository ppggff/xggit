package app

import "xggit/internal/pagekind"

// Dynamic references retain names, rather than the OIDs they resolved to during
// the last read. Fixed revisions/exact sets keep their own domain query.
func (p *page) dynamicReferences() bool {
	return p != nil && p.kind != pagekind.File && (p.referenceMode == "all" || p.referenceMode == "selected")
}
func pageReferenceScopeValue(p *page) referenceScopeSummary {
	return referenceScopeValue(p.included, p.hidden, p.referenceMode)
}
