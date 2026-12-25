package feature

import (
	"context"
	"encoding/json"
	"io"
	"reflect"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Copy is what a command puts on the clipboard. The application writes it and
// records the summary, which never holds the text.
type Copy struct {
	Summary ClipboardSummary // its Bytes and Key follow from Text
	Text    string
}

// Export is what a command writes to a file. The application asks where to,
// replaces the file only when everything has been written, and records it.
type Export struct {
	Name string // suggested to the user
	// Destination is a file that must not exist yet. The user is asked when it is
	// "".
	Destination string
	Summary     ExportSummary
	Write       func(context.Context, io.Writer) error // runs in the background
	// Count is how many entries there were, asked once everything has been
	// written. It is there when the Summary leaves that open.
	Count func() int
	// Binding is what Write runs Git with, if it does, and Location is what it
	// reads, in the logs.
	Binding  *gitread.Binding
	Location string
}

type ClipboardSummary struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	Bytes  int    `json:"bytes"`
	Key    string `json:"key"`
}

type ExportSummary struct {
	StoreRun     string          `json:"storeRun,omitempty"`
	CutID        uint64          `json:"cutId,omitempty"`
	Captured     string          `json:"captured,omitempty"`
	Kind         string          `json:"kind"`
	Mode         string          `json:"mode"`
	Format       string          `json:"format"`
	Source       cmdkernel.Owner `json:"source"`
	QueryKey     string          `json:"queryKey,omitempty"`
	SelectionKey string          `json:"selectionKey,omitempty"`
	Revision     string          `json:"revision,omitempty"`
	CountPending bool            `json:"countPending,omitempty"`
	Count        int             `json:"count"`
	Destination  string          `json:"destination,omitempty"`
	Bytes        int64           `json:"bytes"`
	Key          string          `json:"key,omitempty"`
}

var (
	ClipboardFact = cmdkernel.NewFact[ClipboardSummary](230, "clipboard")
	ExportFact    = cmdkernel.NewFact[ExportSummary](220, "export")
)

// NewCopy declares a command that only copies something.
func NewCopy[H Host, A any](d Definition, prepare func(H, A) (Copy, error)) Command[H] {
	return newCommand(d, func(h H, args A) (Prepared[H], error) {
		v, err := prepare(h, args)
		return Prepared[H]{Copy: &v}, err
	})
}

// NewExport declares a command that only writes a file.
func NewExport[H Host, A any](d Definition, prepare func(H, A) (Export, error)) Command[H] {
	return newCommand(d, func(h H, args A) (Prepared[H], error) {
		v, err := prepare(h, args)
		return Prepared[H]{Export: &v}, err
	})
}

func newCommand[H Host, A any](d Definition, prepare func(H, A) (Prepared[H], error)) Command[H] {
	return Command[H]{definition: d, arguments: reflect.TypeFor[A](), prepare: func(h H, raw json.RawMessage) (Prepared[H], error) {
		args, err := Decode[A](raw)
		if err != nil {
			return Prepared[H]{}, err
		}
		v, err := prepare(h, args)
		if err != nil {
			return Prepared[H]{}, err
		}
		return v, nil
	}}
}
