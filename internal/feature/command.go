package feature

import "xggit/internal/commandschema"

// Ordered pure rules preserve menu explanations as well as admission. A terminal
// rule can explicitly allow a query or delegate the complete domain policy.
// There is no default policy for an unregistered declaration.
type AvailabilityID string

// AvailableBase asks for nothing beyond what the command Needs.
const AvailableBase AvailabilityID = "base"

// AvailableObservation asks for nothing. The command itself says what it misses.
const AvailableObservation AvailabilityID = "observation"

// AvailableCatalog asks for a repository catalog that nothing else is changing.
const AvailableCatalog AvailabilityID = "shared-profile"

// AvailableResult asks for a page that has read its rows. What the rows are is up
// to the feature, so each feature states a rule for its own commands.
const AvailableResult AvailabilityID = "result-selection"

// AvailableReading is the detail reader's availability check, shared by the
// file list, body and detail commands. AvailablePresentation selects a rule
// from the declaring feature for the currently displayed page.
const AvailableReading AvailabilityID = "reading"
const AvailablePresentation AvailabilityID = "reading-presentation"

// These identifiers bind every declaration to a complete, reviewable state and
// result contract. They describe ownership; they never grant UI write authority
// or authorize replay. Values returned through ui.commands are detached.
type StateID string
type ResultID string

// StateObservation is the contract of queries.
const StateObservation StateID = "observation"

// StateSettings is the contract of the settings and of what is kept with them.
const StateSettings StateID = "settings"

// StateSettingsDraft is the contract of what is typed into the settings window
// and into the forms that open a repository.
const StateSettingsDraft StateID = "settings-draft"

// StateWorkspace is the contract of the open repositories and pages.
const StateWorkspace StateID = "workspace"

// StateHistory is the contract of what a page has selected and how far it reads.
const StateHistory StateID = "history"

// StateFileReading is the contract of what a page compares and of the file it
// shows of that.
const StateFileReading StateID = "file-reading"

// StateTabLayout is the contract of the arrangement that pages of one kind share.
const StateTabLayout StateID = "tab-layout"

// StateUpdate is the contract of updates and of the restart that ends them.
const StateUpdate StateID = "update-restart"

// StateLog is the contract of the log console, which some commands of the
// application also open, leave or search.
const StateLog StateID = "log-console"

// StateCatalog is the contract of the repository catalog and of the profiles
// that its sources share.
const StateCatalog StateID = "catalog"

// StateExecution is the contract of the programs and servers that run Git.
const StateExecution StateID = "execution-configuration"

// StateRepositoryPreferences is the contract of what is kept for one repository:
// favorites and records of searches. The appearance of a sidebar belongs to its page.
const StateRepositoryPreferences StateID = "repository-preferences"

// StateExternalOutput is the contract of copying and writing files.
const StateExternalOutput StateID = "external-output"

type StateContract struct {
	ID          string   `json:"id"`
	Owners      []string `json:"owners"`
	Fields      []string `json:"fields"`
	Default     string   `json:"default"`
	Save        string   `json:"save"`
	SaveFailure string   `json:"saveFailure"`
	Restore     string   `json:"restore"`
}

const (
	ResultCollaboration ResultID = "collaboration"
	ResultExecution     ResultID = "execution-configuration"
	ResultSequence      ResultID = "compiled-sequence"
	ResultObservation   ResultID = "observation"
	ResultAuxiliary     ResultID = "auxiliary"
	ResultReading       ResultID = "reading"
	ResultSelection     ResultID = "selection"
	ResultRepository    ResultID = "repository"
	ResultPreferences   ResultID = "preferences"
	ResultReader        ResultID = "reader"
	ResultCatalog       ResultID = "catalog"
	ResultTheme         ResultID = "theme"
	ResultExternal      ResultID = "external-output"
	ResultCancel        ResultID = "cancel"
	ResultUndo          ResultID = "undo"
	ResultUpdate        ResultID = "update-restart"
	ResultLog           ResultID = "log-console"
	ResultDefinitions   ResultID = "command-definitions"
)

// Admission describes which owner supplies availability. Resolvers always
// validate their prepared target; foreground checks must not reject a valid
// explicit background owner merely because the current page is unavailable.
type Admission string

const (
	AdmitForeground    Admission = "foreground"
	AdmitResolved      Admission = "resolved-target"
	AdmitExplicitOwner Admission = "explicit-or-foreground"
)

func (p Admission) Valid() bool {
	return p == AdmitForeground || p == AdmitResolved || p == AdmitExplicitOwner
}
func (p Admission) Foreground(explicitOwner bool) bool {
	return p == AdmitForeground || p == AdmitExplicitOwner && !explicitOwner
}

type Participation = commandschema.Participation
type GroupCondition = commandschema.GroupCondition

const (
	Standalone = commandschema.Standalone
	Grouped    = commandschema.Grouped
)

type Parameter = commandschema.Parameter

// DraftValue keeps a deliberate clear distinct from an incomplete row.
func DraftValue() Parameter {
	return Parameter{Name: "value", Title: "草稿值", Type: "string", Required: true, AllowBlank: true}
}

// StateSequence covers a live execution and its bounded, read-only history.
const StateSequence StateID = "sequence-history"

// StateCommandPanel is shared by the form and its output.
const StateCommandPanel StateID = "command-panel"

// StateCommandDefinitions describes durable definitions and their editing drafts.
const StateCommandDefinitions StateID = "command-definitions"

// ValidParticipation prevents an installed action from claiming a group
// inverse without an actual undo policy, or from testing an absent selector.
func (d Definition) ValidParticipation(query bool) bool {
	if d.Sequence > Grouped || d.Windows >= windowHandoffLimit || query && (d.Sequence != commandschema.Ordinary || d.Windows != KeepWindows || d.ActivityVisit) || d.Sequence == Grouped && d.Undo == "" {
		return false
	}
	if d.Group.Check == nil {
		return d.Group.Argument == ""
	}
	if d.Sequence != Grouped {
		return false
	}
	for _, p := range d.Parameters {
		if p.Name == d.Group.Argument && p.Type == "string" && len(p.Enum) > 0 {
			return true
		}
	}
	return false
}
