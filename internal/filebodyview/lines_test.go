package filebodyview

import (
	"github.com/egoist/mygo/ui/editor"
	"reflect"
	"testing"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
)

func TestCommentLinesPreserveLateHunksAndSides(t *testing.T) {
	d := NewDocument(DocumentValues{HasPatch: true}, editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 21, NewStart: 21, Lines: []string{" context", "-old", "+new", "\\ No newline at end of file"}}, {OldStart: 80, NewStart: 90, Lines: []string{" other"}}}}, nil)
	if got := CommentLines(d, true); !reflect.DeepEqual(got, []int{21, 22, 80}) {
		t.Fatal(got)
	}
	if got := CommentLines(d, false); !reflect.DeepEqual(got, []int{21, 22, 90}) {
		t.Fatal(got)
	}
}

func TestReviewProjectionDetachesNestedCommentState(t *testing.T) {
	source := []Review{{Model: collaborationview.Model{Collapsed: map[string]bool{"c": true}, Comments: []collaboration.Comment{{ID: "c", Body: "original"}}}}}
	s := Snapshot{}.WithReviews(source)
	source[0].Model.Collapsed["c"] = false
	source[0].Model.Comments[0].Body = "changed"
	copy := s.Reviews()
	if !copy[0].Model.Collapsed["c"] || copy[0].Model.Comments[0].Body != "original" {
		t.Fatal("input alias")
	}
	copy[0].Model.Comments[0].Body = "mutated"
	if s.Reviews()[0].Model.Comments[0].Body != "original" {
		t.Fatal("output alias")
	}
}
