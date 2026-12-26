package sidebar

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/stdwidgets"
)

func TestCheckpointOwnsPositionButIntentOnlyComparesControls(t *testing.T) {
	p := stdwidgets.ListPosition{Row: 12, Offset: 3.5, Following: true}
	v := Saved{"text", "sort", "all", "tip", map[string]bool{"dir": true}, map[string]bool{"filter": true}, map[string]Order{}}
	legacy := struct {
		Saved
		Position stdwidgets.ListPosition
	}{v, p}
	before, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	saved := Restore(v).Checkpoint(Reading{}.At(p))
	after, err := json.Marshal(saved)
	if err != nil || string(before) != string(after) || !reflect.DeepEqual(saved.controls(), v) {
		t.Fatal("sidebar record changed", string(after), err)
	}
	kept := restoreCheckpoint(*saved)
	restored := kept.Save()
	if !reflect.DeepEqual(restored, *saved) {
		t.Fatal("lost sidebar fields")
	}
	restored.Position = stdwidgets.ListPosition{}
	if !SameIntent(&restored, saved) {
		t.Fatal("scroll is not a sidebar edit")
	}
	restored.Collapsed["dir"] = false
	saved.FilterCollapsed["filter"] = false
	got := kept.Save()
	if SameIntent(&restored, &got) || !got.Collapsed["dir"] || !got.FilterCollapsed["filter"] || got.Position != p {
		t.Fatal("mutated saved controls")
	}
}
