package app

// Cross-feature coordination. Share detached wire types and retain only the live document,
// poll and store handles.

import (
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/commanddefs"
	"xggit/internal/commandschema"
	"xggit/internal/feature/palette"
)

type UIDefinitionSummary = palette.DefinitionSummary
type UIDefinitionDraft = palette.DraftSummary
type UICommandDefinitionsState = palette.Definitions
type UIDefinitionValidation = palette.Validation
type UICommandFormState = palette.FormSummary
type UICommandLibraryState = palette.LibrarySummary
type commandLibraryPanel = palette.Library
type savedCommandLibrary = palette.SavedLibrary
type savedCommandPanel = palette.SavedPanel
type savedDefinitionDrafts = palette.SavedDrafts
type definitionDraft = palette.Draft
type definitionBindingDraft = palette.BindingDraft
type definitionStepDraft = palette.StepDraft
type definitionInputDraft = palette.InputDraft
type definitionEntry = palette.Entry
type definitionSourceReading = palette.SourceReading
type userCommandDefinition = commandschema.Definition
type definitionParameter = commandschema.Input
type definitionStep = commandschema.Step
type definitionBinding = commandschema.Binding
type definitionIssue = commandschema.Issue

type definitionRuntime struct {
	palette.Book
	store *commanddefs.Store
	texts map[string]*commandText
}
type uiCommandPanel struct {
	palette.State
	result   cmdexec.Result
	output   *commandText
	lastPoll time.Time
}
