package panels

import (
	"fmt"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
)

type testAddress struct {
	Host string
	Open bool
}

func (v testAddress) With(fields []cmdexec.FormField) (testAddress, error) {
	if fields[0].Name != "host" {
		return v, fmt.Errorf("invalid field")
	}
	v.Host = fields[0].Value
	return v, nil
}

type draftReaderProbe struct{ t *testing.T }

func (draftReaderProbe) Run() string                      { return "run" }
func (draftReaderProbe) Theme() (string, string, string)  { return "t", "token", "key" }
func (draftReaderProbe) Local() string                    { return "path" }
func (draftReaderProbe) SSH() testAddress                 { return testAddress{Host: "original"} }
func (draftReaderProbe) Entry(id string) (string, string) { return id, "draft" }
func (p draftReaderProbe) Profile(kind, id string) connectionform.Draft {
	if kind != "remote" || id != "server/2" {
		p.t.Fatal(kind, id)
	}
	return connectionform.Draft{}
}

func TestDraftFieldsTokenAndReplacementStayTogether(t *testing.T) {
	s := DraftSources[testAddress, string]{DraftReader: draftReaderProbe{t}, ThemeFields: []string{"color"}, EntryFields: []string{"name"}, ProfileFields: []string{"git"}}
	all := s.All("selected", "remote/server/2")
	if len(all) != 5 || all["repository"].Token != feature.DraftToken("run", "repository", "local", "path") || all["theme"].Token != "token" || all["ssh"].Key != cmdkernel.Key(s.SSH()) || all["catalog"].Target != "selected" || all["profile"].Fields[0] != "git" || s.Read("unknown", "").Token != "" {
		t.Fatal(all)
	}
	all["catalog"].Fields[0] = "mutated"
	if s.EntryFields[0] != "name" {
		t.Fatal("borrowed fields")
	}
	visible := func(a testAddress) bool { return a.Open }
	input := DraftRequest{Target: "local", Fields: []cmdexec.FormField{{Name: "path", Value: "new"}}}
	v, err := PrepareDraft(input, "old", true, s.SSH(), visible)
	if err != nil || !v.Local || !v.Modified || v.Path != "new" || feature.PanelFact.In(v.Before).Key != cmdkernel.Key("old") || !feature.PanelFact.In(v.After).Visible {
		t.Fatal(v, err)
	}
	input.Target = "ssh"
	if _, err = PrepareDraft(input, "", true, s.SSH(), visible); err == nil {
		t.Fatal("invalid address")
	}
	input.Fields[0] = cmdexec.FormField{Name: "host", Value: "original"}
	if v, err = PrepareDraft(input, "", false, s.SSH(), visible); err != nil || v.Local || v.Modified || v.Form != s.SSH() || feature.PanelFact.In(v.After).Visible {
		t.Fatal(v, err)
	}
	input.Fields[0].Value = "changed"
	if v, err = PrepareDraft(input, "", false, s.SSH(), visible); err != nil || !v.Modified || v.Form.Host != "changed" || feature.PanelFact.In(v.After).Panel != "ssh" {
		t.Fatal(v, err)
	}
}
