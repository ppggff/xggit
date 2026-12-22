package app

import (
	"slices"
	"testing"
)

func TestReadingMountCapturesBeforeRelease(t *testing.T) {
	first, second := &page{}, &page{}
	var events []string
	capture := func(p *page) {
		events = append(events, map[*page]string{nil: "capture none", first: "capture first", second: "capture second"}[p])
	}
	release := func(live []string) {
		if len(live) == 0 {
			events = append(events, "release all")
			return
		}
		events = append(events, "keep "+live[0])
	}
	var m readingMount
	step := func(name string, run func(), want ...string) {
		t.Helper()
		events = nil
		run()
		if !slices.Equal(events, want) {
			t.Fatal(name, events, want)
		}
	}
	step("first mount", func() { m.show(first, "a", capture, release) }, "capture none", "keep a")
	step("same page", func() { m.show(first, "a", capture, release) }, "keep a")
	step("switch", func() { m.show(second, "b", capture, release) }, "capture first", "keep b")
	step("still drawn", func() {
		if m.releaseHidden(capture, release) {
			t.Fatal("released a component drawn this frame")
		}
	})
	if m.page != second {
		t.Fatal("drawn component lost its page")
	}
	m.rendered = false
	step("hidden", func() {
		if !m.releaseHidden(capture, release) {
			t.Fatal("kept a hidden component")
		}
	}, "capture second", "release all")
	if m.page != nil {
		t.Fatal("hidden component kept its page")
	}
}
