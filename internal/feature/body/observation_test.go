package body

import (
	"testing"
)

func TestReaderContentConsumedOnlyByMatchingPage(t *testing.T) {
	original := &UIContentState{}
	other := &UIContentState{}
	calls := 0
	read := func() *UIContentState { calls++; return original }
	observe := func(v *UIContentState) []UIReaderState {
		if v != original {
			t.Fatal("reader mismatch")
		}
		return []UIReaderState{{Scope: "command-output"}, {Scope: "page"}}
	}
	cache, readers := ObserveReaders(true, read, observe)
	if masked := RevisionReaders(readers); len(masked) != 1 || masked[0].Scope != "page" || readers[0].Scope != "command-output" || len(RevisionReaders(masked)) != 1 {
		t.Fatal(readers)
	}
	got, cache := cache.ForPage(false, func() *UIContentState { return other })
	if got != other {
		t.Fatal("wrong owner")
	}
	got, next := cache.ForPage(true, read)
	if calls != 1 || got != original {
		t.Fatal("repeated current read")
	}
	next.ForPage(true, read)
	if calls != 2 {
		t.Fatal("retained beyond frame")
	}
	ObserveReaders(false, nil, func(v *UIContentState) []UIReaderState {
		if v != nil {
			t.Fatal("empty")
		}
		return nil
	})
	for k, want := range []string{"diff", "source", "preview"} {
		if FileMode(k) != want {
			t.Fatal(k)
		}
	}
}
