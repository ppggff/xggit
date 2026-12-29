package discussion

import (
	"testing"

	"xggit/internal/collaboration"
)

func TestRenderInputKeepsInlineTargetSeparateFromTheVisibleDraft(t *testing.T) {
	var input RenderInput
	current := collaboration.Anchor{Kind: "repo"}
	inline := collaboration.Anchor{Kind: "line", Line: 7}
	input.SelectAnchor(current, &inline)
	inline.Line = 9
	if !input.Inline || input.Anchor.Line != 7 {
		t.Fatal(input)
	}
	input.SelectAnchor(current, nil)
	if input.Inline || input.Anchor.Kind != "repo" {
		t.Fatal(input)
	}
}
func TestMentionAuthorsOnlyReadsPublishableNames(t *testing.T) {
	if got := MentionAuthors("", nil); got != nil {
		t.Fatal(got)
	}
	var authors []collaboration.CLIAuthorIdentity
	source := func() []collaboration.CLIAuthorIdentity { return authors }
	if got := MentionAuthors("publish", source); got != nil {
		t.Fatal(got)
	}
	authors = []collaboration.CLIAuthorIdentity{{Number: 7, DisplayName: "B"}, {Number: 3, DisplayName: "A"}}
	got := MentionAuthors("publish", source)
	authors[0].DisplayName = "changed"
	if len(got) != 2 || got[0].Number != 7 || got[0].Name != "B" || got[1].Number != 3 || got[1].Name != "A" {
		t.Fatal(got)
	}
}
