package workspace

import "testing"

func TestDeferredPanelNeedsTheSameSessionAndConsumesOnce(t *testing.T) {
	for _, epoch := range []uint64{0, 16} {
		initial := Await("reading", epoch)
		blank := Deferred[string]{}
		if v, ok := initial.Current(epoch); !ok || v != "reading" {
			t.Fatal(v, ok)
		}
		if v, ok := blank.Current(0); ok || v != "" {
			t.Fatal("zero epoch must still be armed")
		}
		if _, ok := initial.Current(epoch + 1); ok {
			t.Fatal("wrong epoch")
		}
		waiting, got, ready := initial.Take(true, epoch, true)
		if waiting != initial || got != "" || ready {
			t.Fatal("busy lost pending panel")
		}
		next, got, ready := waiting.Take(true, epoch, false)
		if next != blank || got != "reading" || !ready {
			t.Fatal("panel not delivered")
		}
		if after, got, ok := next.Take(true, epoch, false); ok || got != "" || after != blank {
			t.Fatal("double delivery")
		}
		if next, discarded := initial.Discard(epoch); discarded || next != initial {
			t.Fatal("dropped current")
		}
		stale, discarded := initial.Discard(epoch + 1)
		if !discarded || stale != blank {
			t.Fatal("replaced panel retained")
		}
		if _, again := stale.Discard(epoch + 1); again {
			t.Fatal("discarded twice")
		}
		for _, busy := range []bool{true, false} {
			if next, got, ok := initial.Take(false, epoch, busy); next != blank || got != "" || ok {
				t.Fatal("closed panel restored")
			}
			if next, got, ok := initial.Take(true, epoch+1, busy); next != blank || got != "" || ok {
				t.Fatal("reopened panel restored")
			}
		}
	}
}
