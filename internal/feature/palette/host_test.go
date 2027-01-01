package palette

import (
	"encoding/json"
	"fmt"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

type testHost struct {
	featuretest.Host
	w        Window
	proposed *Change
	failure  error
	mount    SourceReading
	capture  string
	defaults map[string]string
}

func sample() *testHost {
	reg := commandschema.Registry{
		Exists: func(id string) bool { return id == "ui.state" || id == "custom.action" },
		Lookup: func(id string) (commandschema.Spec, bool) {
			switch id {
			case "ui.state":
				return commandschema.Spec{Title: "State", Version: 1, Reversible: true}, true
			case "custom.action":
				return commandschema.Spec{Title: "Command", Version: 1, Parameters: []feature.Parameter{
					{Name: "choice", Type: "string", Enum: []string{"one", "two"}, Required: true},
					{Name: "state", Type: "boolean", Required: true},
					{Name: "page", Type: "string"},
					{Name: "extra", Type: "boolean"},
				}}, true
			}
			return commandschema.Spec{}, false
		}}
	return &testHost{w: Window{Run: "run", Text: func(s string) string { return s }, Registry: reg, Storage: "store", Stored: true}, defaults: map[string]string{"choice": "one", "state": "false"}}
}
func (h *testHost) Window() Window { return h.w }
func (h *testHost) Prefill(id string) (string, []cmdexec.FormField, error) {
	if id != "inspect" {
		return "", nil, fmt.Errorf("unknown record")
	}
	return "custom.action", []cmdexec.FormField{{Name: "choice", Value: "two"}}, nil
}
func (h *testHost) FormInputs(q FormRequest) (map[string]string, FormAdjustment) {
	if q.Defaults {
		return h.defaults, nil
	}
	return nil, nil
}
func (h *testHost) Arguments(string) json.RawMessage {
	return json.RawMessage(`{"choice":"two","state":false,"projectionToken":"p","selectionToken":"s"}`)
}
func (h *testHost) Matching() []string                  { return []string{"custom.action"} }
func (h *testHost) Capture(scope string) error          { h.capture = scope; return h.failure }
func (h *testHost) Mount(string) (SourceReading, error) { return h.mount, h.failure }
func (h *testHost) Coordinate(v *Change) (feature.Intent[Host], error) {
	h.proposed = v
	return nil, nil
}
func (h *testHost) install(t *testing.T, key string) {
	t.Helper()
	v := h.proposed
	if v == nil {
		t.Fatal("nothing prepared")
	}
	if err := v.Check(h.w, h.Closing()); err != nil {
		t.Fatal(err)
	}
	h.w.Book, h.w.Library, h.w.Panel = v.Apply(h.w.Book, h.w.Library, h.w.Panel, key)
	h.proposed = nil
}
func (h *testHost) edit(t *testing.T, op action, v Edit) {
	t.Helper()
	if _, err := definition(h, op, v); err != nil {
		t.Fatal(err)
	}
}
func TestPaletteDeclarations(t *testing.T) {
	f := Feature()
	ids := map[string]bool{}
	for _, cmd := range f.Commands {
		d := cmd.Definition()
		if d.ID == "" || ids[d.ID] || !d.PageForm || d.Title == "" || d.Action == "" || d.State == "" || d.Result == "" {
			t.Fatal(d)
		}
		ids[d.ID] = true
		if (d.ArgumentLimit == SourceBytes*6+2048) != (d.ID == "commands.definition.draft") {
			t.Fatal(d)
		}
	}
	if len(ids) != 17 || len(f.States) != 2 || f.Name != "palette" {
		t.Fatal(ids)
	}
}
