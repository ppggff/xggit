package pages

import (
	"testing"
	"xggit/internal/preferences"
)

func TestReadingOptionsRetainOverrideAndLegacyWrap(t *testing.T) {
	d := DefaultReading(preferences.Values{Wrap: true})
	if !d.SourceWrap || SaveReadingOptions(nil) != nil || RestoreReadingOptions(nil) != nil {
		t.Fatal(d)
	}
	v := ReadingOptions{Layout: 1, Wrap: true, Context: "3"}
	if got := d.ForPage(&v, "9", true); got.Context != "full" || v.Context != "3" || got.SourceWrap || got.Layout != 1 {
		t.Fatal(got, v)
	}
	if got := d.ForPage(&v, "9", false); got.Context != preferences.DiffContext("9") {
		t.Fatal(got)
	}
	saved := SaveReadingOptions(&v)
	if saved.SourceWrap == nil || *saved.SourceWrap || *RestoreReadingOptions(saved) != v {
		t.Fatal(saved)
	}
	saved.SourceWrap = nil
	if !RestoreReadingOptions(saved).SourceWrap {
		t.Fatal("older data should follow diff wrapping")
	}
}
