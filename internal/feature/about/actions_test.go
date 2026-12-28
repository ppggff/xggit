package about

import (
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"

	"github.com/egoist/mygo/ui"
)

func TestActionsBelongToRenderedWindowAndOfferedLink(t *testing.T) {
	s := New("notes").WithOpen(true, 3)
	v := s.View("run", ui.Color{}, func(s string) string { return s }).Values()
	for _, link := range []updatesview.Link{v.Project, v.Releases} {
		a := updatesui.Action{Scene: v.Scene, Token: v.Token, Key: link.Key, Kind: link.Kind, Source: "link"}
		cmd, ok := s.ResolveAction("run", v, a)
		var args LinkRequest
		if !ok || cmd.ID != "about.link" || json.Unmarshal(cmd.Arguments, &args) != nil || args.Token != v.Token || args.Target != link.Key {
			t.Fatal(cmd, ok, args)
		}
		for _, alter := range []func(*updatesui.Action){
			func(a *updatesui.Action) { a.Scene = "stale" }, func(a *updatesui.Action) { a.Token = "stale" },
			func(a *updatesui.Action) { a.Key = "outside" }, func(a *updatesui.Action) { a.Source = "button" },
		} {
			event := a
			alter(&event)
			if _, ok := s.ResolveAction("run", v, event); ok {
				t.Fatal(event)
			}
		}
	}
	a := updatesui.Action{Scene: v.Scene, Token: v.Token, Source: "internal", Kind: updatesview.Close}
	cmd, ok := s.ResolveAction("run", v, a)
	if !ok || cmd.ID != "panel.close" || !strings.Contains(string(cmd.Arguments), v.Token) {
		t.Fatal(cmd, ok)
	}
	if _, ok := s.ResolveAction("other", v, a); ok {
		t.Fatal("new run")
	}
	if _, ok := s.WithOpen(false, 4).ResolveAction("run", v, a); ok {
		t.Fatal("closed window")
	}
	next := s.AfterAction(cmdexec.Result{Error: &cmdkernel.Error{Message: "failure"}})
	if next.Failure() != "failure" || next.AfterAction(cmdexec.Result{}).Failure() != "" || s.Failure() != "" {
		t.Fatal("failure belongs to result")
	}
}
