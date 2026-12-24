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

// Intent is one admitted command: the target its receipts name, and its work.
type Intent[H Host] interface {
	Target() cmdkernel.Target
	Apply(H, *cmdexec.Execution) error
}

// Command is a definition with the feature's own rules. The application passes
// the host when it asks or runs one, so a command keeps no application state.
type Command[H Host] struct {
	Definition
	arguments reflect.Type
	available func(H) string
	prepare   func(H, json.RawMessage) (Intent[H], error)
}

// NewCommand declares a command that takes an A. available gives the reason it
// cannot run now, or ""; without one the command uses the shared rules that its
// Availability names.
func NewCommand[H Host, A any](d Definition, available func(H) string, prepare func(H, A) (Intent[H], error)) Command[H] {
	return Command[H]{Definition: d, arguments: reflect.TypeFor[A](), available: available, prepare: func(h H, raw json.RawMessage) (Intent[H], error) {
		args, err := Decode[A](raw)
		if err != nil {
			return nil, err
		}
		return prepare(h, args)
	}}
}

func (c Command[H]) Arguments() reflect.Type { return c.arguments }

func (c Command[H]) Available() func(H) string { return c.available }

func (c Command[H]) Prepare(h H, raw json.RawMessage) (Intent[H], error) { return c.prepare(h, raw) }
