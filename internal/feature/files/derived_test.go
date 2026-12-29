package files

import (
	"errors"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func TestDerivedReadNeedsExpandedVisibleOriginalFolder(t *testing.T) {
	s := browsing().Opening("b")
	d := FolderDemand{Mode: 1, Window: true}
	p := s.NextFolder(d)
	if p.Stop || p.Folder != "b" {
		t.Fatal(p)
	}
	for _, v := range []FolderDemand{{Mode: 1}, {Mode: 1, Window: true, Detail: true}, {Mode: 1, Window: true, Restoring: true}, {Mode: 1, Window: true, PanelHidden: true}} {
		if got := s.NextFolder(v); got != (FolderPlan{}) {
			t.Fatal(v, got)
		}
	}
	if s.WithReading(Reading{Paused: true}).NextFolder(d) != (FolderPlan{}) {
		t.Fatal("paused")
	}
	d.Busy = true
	closed := s.Closing("b")
	for _, r := range []Reading{{Folder: "b"}, {Folder: "b", Retry: true}, {All: true}} {
		if closed.WithReading(r).NextFolder(d).Stop != (!r.Retry && !r.All) {
			t.Fatal(r)
		}
	}
	h := newHost(s)
	repo := &gitread.Repo{Path: "root"}
	key := func() string { return DirectoryConfiguration(repo, gitread.Executor{}, nil) }
	q := p.Query(h, key())
	if !q.Current(s, 1, false, key) || q.Current(s, 1, false, func() string { return DirectoryConfiguration(repo, gitread.Executor{}, errors.New("broken")) }) || q.Current(closed, 1, false, nil) {
		t.Fatal("wrong query scope")
	}
	h.epoch++
	if q.Current(s, 1, false, nil) {
		t.Fatal("epoch advanced")
	}
	good := q.Result(s.Directory(), h.tree["b"], nil)
	bad := q.Result(s.Directory(), nil, errors.New("broken"))
	if good == s.Directory() || bad == good || bad.failed["b"] != "broken" || len(s.Directory().failed) != 0 {
		t.Fatal("mutated live directory")
	}
}
func TestListBindingAndTransientHighlight(t *testing.T) {
	h := newHost(browsing())
	p := h.Page()
	p.HighlightedPath = "old"
	if p.WithPending(DetailWork{Mode: true}).Denial(false) == nil || p.Denial(true) != nil || (Page{}).Denial(true).Error() == (Page{}).Denial(false).Error() {
		t.Fatal("list availability")
	}
	if p.Displayed(true, true, "next", nil).HighlightedPath != "" || p.Displayed(false, true, "next", func() (string, string) { return "new", "accepted" }).HighlightedPath != "new" || p.Displayed(false, true, "next", func() (string, string) { return "new", "failed" }).HighlightedPath != "next" || p.HighlightedPath != "old" {
		t.Fatal("temporary path")
	}
	r := Expansion{Tree: "files", Page: "p", Repository: "r", Expanded: cmdexec.Bool(false)}
	bind := func(addr cmdexec.Address) (int, Host, error) {
		if addr.Repository != "r" || addr.Page != "p" {
			t.Fatal(addr)
		}
		return 1, h, nil
	}
	if owner, host, intent, err := ResolveExpansion(r, false, bind); err != nil || owner != 1 || host != h || intent == nil {
		t.Fatal(owner, err)
	}
	if owner, h, _, err := ResolveExpansion(r, true, bind); err == nil || owner != 0 || h != nil {
		t.Fatal("closing")
	}
	if _, _, _, err := ResolveExpansion(r, false, func(cmdexec.Address) (int, Host, error) { return 0, nil, errors.New("gone") }); err == nil {
		t.Fatal("missing page")
	}
}
