// Package feature is what a feature package builds on: the services it may ask
// the application for, how it declares commands, and how its state is saved.
package feature

import (
	"encoding/json"
	"reflect"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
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
}

// Definition is how a command is listed, admitted and described.
type Definition struct {
	ID, Title, Action  string
	Parameters         []Parameter
	Admission          Admission
	Availability       AvailabilityID
	State              StateID
	Result             ResultID
	ApplicationControl bool
}

// Rule says when the commands whose Availability names it can run. The
// application first checks that it is not closing and that the command's
// repository and page are there; the host it passes answers for that page.
type Rule[H Host] struct {
	ID          AvailabilityID
	Unavailable func(H, Question) string // the reason, or ""
}

// Question asks about one command, with the arguments entered so far.
type Question struct {
	Command   string
	Arguments cmdexec.Args
}

// Intent is one admitted command: the target its receipts name, and its work.
type Intent[H Host] interface {
	Target() cmdkernel.Target
	Apply(H, *cmdexec.Execution) error
}

// Command joins a definition with the way the feature prepares it. The
// application passes the host when it runs one, so a command keeps no
// application state.
type Command[H Host] struct {
	definition Definition
	arguments  reflect.Type
	prepare    func(H, json.RawMessage) (Intent[H], error)
}

// NewCommand declares a command that takes an A.
func NewCommand[H Host, A any](d Definition, prepare func(H, A) (Intent[H], error)) Command[H] {
	return Command[H]{definition: d, arguments: reflect.TypeFor[A](), prepare: func(h H, raw json.RawMessage) (Intent[H], error) {
		args, err := Decode[A](raw)
		if err != nil {
			return nil, err
		}
		return prepare(h, args)
	}}
}

func (c Command[H]) Arguments() reflect.Type { return c.arguments }

func (c Command[H]) Definition() Definition { return c.definition }

func (c Command[H]) Prepare(h H, raw json.RawMessage) (Intent[H], error) { return c.prepare(h, raw) }
