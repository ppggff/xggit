package palette

import (
	"encoding/json"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

// ResultObservation identifies one poll of a pending panel request. It
// neither creates another operation nor owns the executing command.
type ResultObservation struct {
	Run, Request string
	Session      uint64
	Result       cmdexec.Result
}

func PollResult(p State, closing bool, status, request string, previous, now time.Time, run func() string) (ResultObservation, bool) {
	if closing || !p.Open() || status != "accepted" || request == "" || now.Sub(previous) <= time.Second {
		return ResultObservation{}, false
	}
	return ResultObservation{Run: run(), Request: request, Session: p.Session()}, true
}
func (v ResultObservation) Current(p State, closing bool, status, request string, run func() string) bool {
	return !closing && p.Open() && v.Request != "" && run() == v.Run && p.Session() == v.Session && request == v.Request && status == "accepted" && v.Result.RequestID == v.Request
}

// WithOutput compares the full result before replacing a document. A
// renewed result starts from its normalized reading, while a repeated
// observation leaves the mounted editor and selection untouched.
func (p State) WithOutput(result cmdexec.Result) (State, *readingcontrol.Text) {
	data, _ := json.Marshal(result)
	next, changed := p.WithResult(data)
	if !changed {
		return p, nil
	}
	doc := readingcontrol.NewCodeText(next.Document())
	reading := doc.View(stdreader.ReadingState{}).Reading
	return next.WithReading(&reading), doc
}

// The output token and the active document must always be paired.
func OutputWindow(p State, run string, id string, index *readingcontrol.Text) Window {
	return Window{Panel: p, Run: run, OutputID: id, Output: index}
}

// SavedFields restores only valid fields. It never invokes defaults or a
// command and does not prepare another execution.
func SavedFields(v SavedPanel, lookup func(string) (feature.CommandSpec, bool), user func(string) bool, normalizer func(string) func(map[string]string)) (map[string]string, bool) {
	if v.ID == "" {
		return nil, false
	}
	spec, ok := lookup(v.ID)
	if !ok {
		return nil, false
	}
	return FormValues(spec.Parameters, v.Values, user(v.ID), normalizer(v.ID)), true
}
func RestoredState(version int, token cmdkernel.StateToken, origin cmdexec.Context, data any) cmdexec.Result {
	return cmdexec.Result{Version: version, CommandID: "ui.state", Status: "completed", BeforeToken: token, AfterToken: token, OriginContext: origin, Data: data}
}
func RebuildOutput(p State, v SavedPanel) bool { return v.OutputExpanded && p.Limited() }
