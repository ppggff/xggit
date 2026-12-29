package compare

import (
	"testing"
	"xggit/internal/feature"
)

func TestPanelPlanDescribesTimelineAndRejectsUnknown(t *testing.T) {
	p := fixed()
	for _, field := range []string{Metadata, Between, Shared} {
		p.Described = true
		b, a, s, err := p.PlanPanel(field, true, feature.PresentationSummary{Field: field})
		if err != nil || a.Field != field || b.Visible != p.State.Shows(field) || !a.Visible || !s.Shows(field) || field == Between && !a.ComparisonHistory || field == Shared && !a.ComparisonCommon {
			t.Fatal(field, b, a, err)
		}
	}
	for _, field := range []string{"missing", Shared} {
		if _, _, _, err := (Page{}).PlanPanel(field, true, feature.PresentationSummary{}); err == nil {
			t.Fatal(field)
		}
	}
}
