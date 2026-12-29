package previewexec

import (
	"testing"
	"time"
	"xggit/internal/gitread"
)

func TestMountedKeepsOnlyAcceptedUniqueLifetimes(t *testing.T) {
	if empty, err := New(nil, nil, Document{}, nil); err != nil || empty != nil || empty.Client().Active() || empty.ID() != "" {
		t.Fatal(empty, err)
	} else {
		<-empty.Done()
		empty.Close()
		empty.Start()
	}
	doc := Document{Revision: "rev", Path: "doc", HasSource: true}
	if l, err := New(nil, nil, doc, nil); err == nil || l != nil {
		t.Fatal(l, err)
	}
	open := func() *Lifetime {
		l, err := New(&gitread.Repo{Path: t.TempDir()}, gitread.NewBinding(gitread.Executor{}), doc, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(l.Close)
		if l.Client().Active() || l.ID() == "" {
			t.Fatal("premature resource worker")
		}
		return l
	}
	a, b := open(), open()
	old, next := Mounted{}, Mounted{}
	old.Keep(nil)
	old.Keep(a)
	old.Keep(a)
	old.Keep(b)
	if len(old) != 2 || !a.Client().Active() || !b.Client().Active() {
		t.Fatal("unexpected mounted set")
	}
	next.Keep(b)
	next.CloseRemoved(old)
	select {
	case <-a.Done():
	case <-time.After(time.Second):
		t.Fatal("retired resource not closed")
	}
	if a.Client().Active() || !b.Client().Active() {
		t.Fatal("changed retained resource")
	}
	Mounted{}.CloseRemoved(next)
	select {
	case <-b.Done():
	case <-time.After(time.Second):
		t.Fatal("last resource not closed")
	}
}
