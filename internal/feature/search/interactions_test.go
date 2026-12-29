package search

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/searchcommand"
	"xggit/internal/searchview"
)

func TestMenuScopeAndAcknowledgementAreBoundToTheFrame(t *testing.T) {
	yes := func() bool { return true }
	choice := searchcommand.MenuChoice{Key: "copy", Scope: "shown"}
	menu := map[string]Action{"copy": {Command: "clipboard.copy"}}
	if a, e := MenuCommand(menu, choice, "shown", "shown", false, yes); e != nil || a.Command != "clipboard.copy" {
		t.Fatal(a, e)
	}
	if _, e := MenuCommand(menu, choice, "shown", "shown", true, nil); e == nil {
		t.Fatal("repeated choice")
	}
	if _, e := MenuCommand(menu, choice, "shown", "changed", false, nil); e == nil {
		t.Fatal("menu replaced")
	}
	if _, e := MenuCommand(nil, choice, "shown", "shown", false, yes); e == nil {
		t.Fatal("unknown key")
	}
	failure := &cmdkernel.Error{Code: "target_changed", Message: "original result was replaced"}
	if v := Acknowledge(cmdexec.Result{Status: "rejected", Error: failure}, nil); v.Accepted || v.Error != failure.Message {
		t.Fatal(v)
	}
	if v := Acknowledge(cmdexec.Result{Status: "rejected"}, nil); v.Accepted {
		t.Fatal(v)
	}
	if v := Acknowledge(cmdexec.Result{Status: "completed"}, yes); !v.Accepted {
		t.Fatal(v)
	}
	if r, p := feature.AddressFields([]feature.Parameter{{Name: "repository"}, {Name: "page"}, {Name: "query"}}); !r || !p {
		t.Fatal(r, p)
	}
	v := Frame{}.WithControls(false, true, func(k string) searchview.Field { return searchview.Field{Key: k} }, nil, &gitread.Query{Text: "last"})
	if !v.Values.Disabled || v.Values.Query.Key != "query" || v.Values.RecordFilter.Key != "search-records" || len(v.Icons) != 8 || v.Failed.Text != "last" {
		t.Fatal(v)
	}
}
