package collaborationview

import (
	"xggit/internal/collaboration"
)

type Action struct {
	ID    string
	Input Input
}

// Input contains only an interaction with the rendered surface. The host
// supplies the source, page, composer, document and persistence identities.
type Input struct {
	Kind, Target, Title, Body, Status, Source string
	ExpectedRevision                          uint64
	Reading                                   *collaboration.DiscussionAnchor
	ItemChange                                *ReferenceEdit
}
