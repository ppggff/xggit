package history

import (
	"xggit/internal/cmdexec"
	"xggit/internal/historyview"
)

type SelectionInput struct {
	cmdexec.Empty
	Commits         []string                 `json:"commits,omitempty"`
	Ranges          []cmdexec.SelectionRange `json:"ranges,omitempty"`
	Cursor          string                   `json:"cursor,omitempty"`
	ProjectionToken string                   `json:"projectionToken,omitempty"`
	SelectionToken  string                   `json:"selectionToken,omitempty"`
	Mode            string                   `json:"mode,omitempty"`
	Repository      string                   `json:"repository,omitempty"`
	Page            string                   `json:"page,omitempty"`
	Target          string                   `json:"target,omitempty"`
}

func SelectionArgs(intent historyview.Selection) SelectionInput {
	args := SelectionInput{ProjectionToken: intent.Projection, SelectionToken: intent.Base, Mode: intent.Mode, Target: intent.Target, Cursor: intent.Cursor}
	if intent.Mode == "replace" {
		args.Commits = []string{intent.Target}
		args.Target = ""
	}
	for _, span := range intent.Ranges {
		args.Ranges = append(args.Ranges, cmdexec.SelectionRange{First: span.First, Last: span.Last, Operation: span.Operation})
	}
	return args
}
