package cli

import (
	"errors"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/sourceread"
)

func TestShowReadPreservesStrictDiffAndVerifiedSourceFallback(t *testing.T) {
	model := objectDocument(t).Model
	strict := ShowRead{target: sourceread.Target{Anchor: collaboration.Anchor{Kind: "line", Old: "a", New: "b"}}}
	source := strict
	source.target.SourceLine = true
	doc := &filecontent.Content{Model: model, Revision: "b", Path: "file", Raw: []byte("verified")}
	snapshot := sourceread.Result{Path: "file", Version: "b", ContentDigest: collaboration.Hash("verified")}
	changed := snapshot
	changed.ContentDigest = collaboration.Hash("changed")
	renamed := snapshot
	renamed.Path = "renamed"
	empty, err := filereading.New(filebodyview.Document{}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		read          ShowRead
		input         sourceread.Result
		body          *filecontent.Content
		mode, line    int
		side, failure string
	}{
		{strict, snapshot, doc, 0, 5, "new", ""},
		{strict, snapshot, doc, 0, 1, "", "target_changed"},
		{strict, snapshot, doc, 1, 5, "", "source_changed"},
		{source, snapshot, doc, 0, 1, "source", ""},
		{source, snapshot, doc, 1, 5, "source", ""},
		{source, snapshot, nil, 0, 1, "", "target_unavailable"},
		{source, snapshot, &filecontent.Content{Large: true}, 0, 1, "", "target_unavailable"},
		{source, snapshot, &filecontent.Content{NoticeOnly: true}, 0, 1, "", "target_unavailable"},
		{source, snapshot, &filecontent.Content{Model: empty}, 0, 0, "", "target_unavailable"},
		{strict, changed, doc, 0, 5, "", "source_changed"},
		{source, renamed, doc, 1, 5, "", "source_changed"},
	} {
		got, err := tc.read.validate(t.Context(), tc.input, ShowArrival{Side: "new", Line: tc.line}, tc.body, tc.mode)
		if tc.failure != "" {
			var failure *automation.Error
			if !errors.As(err, &failure) || failure.Code != tc.failure {
				t.Fatalf("mode %d, line %d: want %s, got %v", tc.mode, tc.line, tc.failure, err)
			}
		} else if err != nil || got.Side != tc.side || got.Line != tc.line {
			t.Fatal(tc.side, tc.line, got, err)
		}
	}
}
