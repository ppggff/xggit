package app

// Cross-feature coordination. Install detail state and manage its metadata and detail slots
// on the same page.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/detail"
)

// A mode request is not an applied reading state until its data is ready.
func requestedDetailMode(p *page) int {
	if p.detail.Next().Mode != nil {
		return *p.detail.Next().Mode
	}
	return p.Mode()
}

func (p *page) installDetailState(next detail.State) { p.info = next }

func (p *page) stopDetailRead()                 { p.detailJob.Stop() }
func (p *page) detailReadSlot() *cmdexec.Slot   { return &p.detailJob }
func (p *page) stopMetadataRead()               { p.metadataJob.Stop() }
func (p *page) metadataReadSlot() *cmdexec.Slot { return &p.metadataJob }
func (p *page) stopStatsRead()                  { p.statsJob.Stop() }
func (p *page) statsReadSlot() *cmdexec.Slot    { return &p.statsJob }

func (s *session) forgetMergeChanges() { s.mergeChanges = nil }

func (p *page) forgetDisplayedDetail() { p.detail.shown = nil }
