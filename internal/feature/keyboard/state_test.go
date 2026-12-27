package keyboard

import "testing"

func TestRequestEndsOnce(t *testing.T) {
	first := Request{Target: "files", Key: "page/p/file-list", Identity: "one"}
	s := State{failure: "earlier"}.asked(first)
	if s.Serial() != 1 || s.Waiting() != first || s.failure != "" {
		t.Fatalf("%+v", s)
	}
	if v := s.Done(0, "one", ""); v != s {
		t.Error("ended by the report of another request")
	}
	if v := s.Done(1, "two", ""); v != s {
		t.Error("ended for something else")
	}
	if v := s.Done(1, "one", ""); v != (State{serial: 1}) {
		t.Errorf("not ended: %+v", v)
	}
	failed := s.Done(1, "one", "no focus")
	if failed != (State{serial: 1, failure: "no focus"}) {
		t.Errorf("failure lost: %+v", failed)
	}
	if v := failed.Done(1, "", "again"); v != failed {
		t.Error("ended twice")
	}
	if v := failed.GivenUp(); v != failed {
		t.Error("giving up hides why the last one failed")
	}
	if v := s.GivenUp(); v != (State{serial: 1}) || s.Waiting() != first {
		t.Errorf("given up: %+v", v)
	}
	if v := failed.asked(first); v.Serial() != 2 || v.failure != "" {
		t.Errorf("asked again: %+v", v)
	}
}

func TestRequestWaitsForWhatItWasMadeFor(t *testing.T) {
	identity := func(target, key string) string { return target + " " + key + " now" }
	asked := func(target, key string) State {
		return State{}.asked(Request{Target: target, Key: key, Identity: identity(target, key)})
	}
	files, list := asked("files", "page/p/file-list"), asked("sidebar", "repo/repo/list")
	for name, tc := range map[string]struct {
		state State
		place Place
		stays bool
	}{
		"page":               {files, history(), true},
		"repository":         {list, history(), true},
		"invalid key":        {asked("files", "page/never/invalid"), history(), false},
		"other page":         {files, with(func(p *Place) { p.Page = "q" }), false},
		"list on other page": {list, with(func(p *Place) { p.Page = "q" }), true},
		"list with no page":  {list, with(func(p *Place) { p.Page = "" }), true},
		"no page":            {asked("files", "page//file-list"), with(func(p *Place) { p.Page = "" }), false},
		"other repository":   {list, with(func(p *Place) { p.Repository = "r" }), false},
		"closed":             {list, Place{Repository: "repo"}, false},
		"covered":            {files, with(func(p *Place) { p.Covered = true }), false},
		"palette":            {files, with(func(p *Place) { p.Palette = true }), false},
		"replaced":           {State{}.asked(Request{Target: "files", Key: "page/p/file-list", Identity: "then"}), history(), false},
	} {
		want := tc.state
		if !tc.stays {
			want = want.GivenUp()
		}
		if got := tc.state.Checked(tc.place, identity); got != want {
			t.Errorf("%s: %+v", name, got)
		}
	}
	unnamed := State{}.asked(Request{Target: "files", Key: "page/p/file-list"})
	if unnamed.Checked(history(), func(string, string) string { return "" }).Waiting().Key != "" {
		t.Error("a request that names nothing waits")
	}
	idle := State{serial: 3, failure: "x"}
	if idle.Checked(Place{}, nil) != idle {
		t.Error("idle state changed")
	}
}
