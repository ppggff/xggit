package body

import (
	"maps"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestContentAccessKeepsPanelSeparateFromReadiness(t *testing.T) {
	s := sourceForPlacement(t)
	v := ContentInput{Reading: true, Path: "a", Preview: 1}
	ready := s.ContentStatus(v)
	covered := ready.ForCommand(true, true, "other")
	if !ready.Ready() || !covered.Ready() || ready.Covered || !covered.Markdown || covered.DocumentPath != "other" || covered.Reason() == "" {
		t.Fatal("panel obscured observed content")
	}
	for _, update := range []func(*ContentInput){
		func(v *ContentInput) { v.DetailBusy = true },
		func(v *ContentInput) { v.FileBusy = true },
		func(v *ContentInput) { v.Hidden = true },
		func(v *ContentInput) { v.Restoring = true },
		func(v *ContentInput) { v.Placing = true },
		func(v *ContentInput) { v.Failed = true },
		func(v *ContentInput) { v.Loading = true },
		func(v *ContentInput) { v.Pending = true },
		func(v *ContentInput) { v.Replacing = true },
	} {
		next := v
		update(&next)
		if s.ContentStatus(next).CanCapture(pagekind.History) {
			t.Fatal("blocked content", next)
		}
	}
	v.Reading = false
	outside := s.ContentStatus(v)
	if outside.Path != "" || outside.Ready() || !outside.CanCapture(pagekind.Artifact) || New().ContentStatus(v).CanCapture(pagekind.Artifact) {
		t.Fatal("only loaded artifacts can bypass ordinary content")
	}
	values := map[string]string{"owner": "kept"}
	var missing *UIContentState
	missing.PanelValues(values)
	current := UIContentState{Sides: []UIContentSide{{Target: "old", Active: true, Find: feature.Find{Query: "q", CaseSensitive: true, InSelection: true}, GoTo: UIContentGoTo{Draft: "17"}}, {Target: "new"}}}
	current.PanelValues(values)
	if !maps.Equal(values, map[string]string{"owner": "kept", "target": "old", "query": "q", "line": "17", "direction": "next", "caseSensitive": "true", "wholeWord": "false", "regexp": "false", "inSelection": "true"}) {
		t.Fatal(values)
	}
}

func TestTextBlockedByLargeContentAndSubmodules(t *testing.T) {
	if (State{}).TextBlocked() || !(State{large: true}).TextBlocked() || !(State{module: &gitread.SubmoduleInfo{}}).TextBlocked() {
		t.Fatal("different text availability between the UI and the command line")
	}
}
