// Package feature is what a feature package builds on: the services it may ask
// the application for, how it declares commands, and how its state is saved.
package feature

import (
	"encoding/json"
	"reflect"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Host is what every feature may ask of the application. A feature that needs
// more embeds Host in a small interface of its own.
type Host interface {
	Closing() bool
	Run() string // identity of this run of the application
	Text(key string) string
	StateToken() cmdkernel.StateToken
}

// Feature lists everything one feature adds to the application.
type Feature[H Host] struct {
	Name     string
	States   []StateContract
	Rules    []Rule[H]
	Commands []Command[H]
	Parts    []Part
	Inverses []Inverse
	Policies []UndoPolicy
}

// Definition is how a command is listed, admitted and described.
type Definition struct {
	Windows           WindowHandoff
	Outcomes          EffectPlan
	ActivityVisit     bool // A successful foreground destination may retire the initiating activity session.
	Target            TargetPolicy
	Sequence          Participation
	Group             GroupCondition
	BindingRule       BindingRule `json:"-"`
	Exports           Exports
	ID, Title, Action string
	Parameters        []Parameter
	// ArgumentLimit overrides the default size of the decoded command envelope in bytes.
	ArgumentLimit int
	// QueryArgumentError preserves an existing public error for a request
	// that passes envelope validation but cannot be decoded into the query type.
	QueryArgumentError string
	// CheckTypes asks for full decoding at admission, before checking a target.
	// Used when malformed nested arguments historically precede target errors.
	CheckTypes bool
	// CheckTargetFirst preserves a more specific refusal (such as a page
	// with no running read) before the mandatory closing check.
	CheckTargetFirst bool
	Needs            Needs
	// FrontOnly keeps a command that needs a repository to the one in front: it
	// checks its own repository argument, which chooses no other. It changes only
	// a window over that repository, so history lists it under none.
	FrontOnly bool
	// PageForm checks form availability against an explicitly named page
	// or the foreground. Other draft fields alone do not select a target.
	PageForm bool
	// Uncovered refuses the command while a panel lies over the workspace.
	Uncovered    bool
	Admission    Admission
	Availability AvailabilityID
	// SharedResults asks for the result list the page actually shows,
	// whether that is a history search or a code search.
	SharedResults      bool
	State              StateID
	Result             ResultID
	Async              bool // ends after its request, so it needs a window
	ApplicationControl bool
	// Candidate rechecks the navigation source before preparing the command.
	Candidate bool
	// KeepsPalette leaves the command palette open until the command has done
	// something, because the user can still be asked for a file. Exports always do.
	KeepsPalette bool
	// Undo is what a change can be taken back as. Without one it cannot.
	Undo Undo
}

// Undo names a kind of entry in the undo history, which the application keeps.
type Undo string

// Inverse links the payload produced by a feature to the effect that
// actually committed it. The effect itself is never an executable payload.
type Inverse interface {
	Kind() string
	Origin() string
	Matches(cmdkernel.Effect) bool
}

// UndoPolicy describes a command which may publish one of these payloads.
type UndoPolicy struct {
	ID        Undo
	Kinds     []string
	Condition string
}

// Needs is what has to be open for a command. One that needs a page takes it as
// its page argument, so its arguments declare page and repository.
type Needs string

const (
	NeedsNothing    Needs = ""
	NeedsRepository Needs = "repository"
	NeedsPage       Needs = "page"
)

// Rule says when the commands whose Availability names it can run. The
// application first checks that it is not closing and that what the command
// Needs is there; the host it passes answers for that page. A menu or the form
// of a command always asks. A run asks when the Admission of the command judges
// the foreground; otherwise its preparation decides about the target it names.
// Several features may state a rule for AvailableResult, and each then answers
// for its own commands. Every other ID has one rule.
type Rule[H Host] struct {
	ID          AvailabilityID
	Unavailable func(H, Question) string // the reason, or ""
	// Windowless commands may end with their request although they are Async.
	// The application then does not ask for a window; the rule says when one is
	// needed.
	Windowless bool
	// AllowUnavailable admits commands which can close an offline target.
	AllowUnavailable bool
	// First is for commands of a panel: that it is not open says more than that
	// no repository is. The host may then have no repository.
	First bool
}

// Question asks about one command. Arguments is the JSON object entered so far,
// or nil when nobody has entered any; Decode reads it.
type Question struct {
	Command   string
	Arguments json.RawMessage
}

// Intent is one admitted command. The application begins it with Start and then
// lets it Apply its work.
type Intent[H Host] interface {
	Start(H) (Start, error)
	Apply(H, *cmdexec.Execution) error
}

// Start is what a command begins with.
type Start struct {
	Target  cmdkernel.Target // what its receipts name
	Guard   cmdkernel.Guard  // what has to stay unchanged
	Binding *gitread.Binding // the source its reads use, if it reads
	Release func()           // drops what the intent holds once the command ends
}

// Reader and Transient declare the task and record contracts of a prepared intent.
type Reader = cmdexec.Reader
type Transient = cmdexec.Transient

// Described is an intent whose arguments decide what the operation history calls
// it, instead of the Action of its command.
type Described interface {
	Action() string
}

// Gone is the guard of a target that is no longer there. No effect of a command
// belongs to it.
func Gone() cmdkernel.Guard {
	return cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "unavailable"}}
}

// Command joins a definition with the way the feature prepares it. The
// application passes the host when it runs one, so a command keeps no
// application state.
type Command[H Host] struct {
	definition Definition
	arguments  reflect.Type
	prepare    func(H, json.RawMessage) (Prepared[H], error)
	answer     func(H, json.RawMessage) (any, *cmdkernel.Error) // of a query
}

// Prepared is one of: work that the feature carries out, or something that the
// application copies, writes to a file or finds in the history for it.
type Prepared[H Host] struct {
	Intent Intent[H]
	Copy   *Copy
	Export *Export
	Locate *Locate
}

// NewCommand declares a command that takes an A.
func NewCommand[H Host, A any](d Definition, prepare func(H, A) (Intent[H], error)) Command[H] {
	return newCommand(d, func(h H, args A) (Prepared[H], error) {
		v, err := prepare(h, args)
		return Prepared[H]{Intent: v}, err
	})
}

func (c Command[H]) Arguments() reflect.Type { return c.arguments }

func (c Command[H]) Definition() Definition { return c.definition }

func (c Command[H]) Prepare(h H, raw json.RawMessage) (Prepared[H], error) { return c.prepare(h, raw) }

// NewQuery declares a command that only reads what is there. It is not
// recorded, and nobody can tell that it has run.
func NewQuery[H Host, A any](d Definition, answer func(H, A) (any, *cmdkernel.Error)) Command[H] {
	d.State, d.Result = StateObservation, ResultObservation
	return Command[H]{definition: d, arguments: reflect.TypeFor[A](), answer: func(h H, raw json.RawMessage) (any, *cmdkernel.Error) {
		args, err := Decode[A](raw)
		if err != nil {
			message := d.QueryArgumentError
			if message == "" {
				message = err.Error()
			}
			return nil, &cmdkernel.Error{Code: "invalid_arguments", Message: message}
		}
		return answer(h, args)
	}}
}

func (c Command[H]) Query() bool { return c.answer != nil }

func (c Command[H]) Answer(h H, raw json.RawMessage) (any, *cmdkernel.Error) { return c.answer(h, raw) }
