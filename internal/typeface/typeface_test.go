package typeface

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"xggit/internal/workspacesnapshot"
)

func TestRegionFollowsTheApplicationUnlessItHasAFont(t *testing.T) {
	set := Set{"diff": {Family: "Menlo"}, "files": {Size: 15}}
	for region, want := range map[string]struct {
		family string
		size   float32
	}{"diff": {"Menlo", 12}, "files": {"System", 15}, "blame": {"System", 12}} {
		if family, size := Of(set, region, "System", 12); family != want.family || size != want.size {
			t.Error(region, family, size)
		}
	}
	if family, size := Of(nil, "diff", "", 0); family != "" || size != 0 {
		t.Error("without fonts", family, size)
	}
}

func TestNormalizeDropsWhatNoRegionCanUse(t *testing.T) {
	set := Set{
		"diff": {Family: "  Menlo ", Size: 9}, "source": {Family: "A\nB", Size: 30}, "blame": {Family: strings.Repeat("x", 129), Size: 31},
		"files": {Size: 8}, "history": {Family: strings.Repeat("x", 128)}, "missing": {Family: "Menlo"},
	}
	before := maps.Clone(set)
	want := Set{"diff": {Family: "Menlo", Size: 9}, "source": {Size: 30}, "history": {Family: strings.Repeat("x", 128)}}
	if got := Normalize(set); !maps.Equal(got, want) {
		t.Error(got)
	}
	if !maps.Equal(set, before) {
		t.Error("changed what it was given")
	}
	if Normalize(nil) == nil {
		t.Error("no set")
	}
}

func TestEditWritesTheFieldsOfTheForm(t *testing.T) {
	set := Set{}
	for _, field := range Fields() {
		value := "Menlo"
		if strings.HasSuffix(field, ".size") {
			value = "14"
		}
		if !Edit(set, field, value) {
			t.Error("refused", field)
		}
	}
	if len(set) != len(Regions) || len(Fields()) != 2*len(Regions) || slices.ContainsFunc(Regions, func(r struct{ Key, Label string }) bool {
		return set[r.Key] != workspacesnapshot.AppTypeface{Family: "Menlo", Size: 14}
	}) {
		t.Error(set)
	}
	for field, value := range map[string]string{"typeface.diff.size": "31", "typeface.diff.family": "a\tb", "typeface.diff.weight": "1", "typeface.files.size": "x", "typeface.files": "1"} {
		before := maps.Clone(set)
		if Edit(set, field, value) || !maps.Equal(set, before) {
			t.Error("accepted", field, value)
		}
	}
	if !Edit(set, "typeface.diff.size", "0") || set["diff"].Size != 0 || !Edit(set, "typeface.diff.family", " ") {
		t.Error("clearing", set["diff"])
	}
	if _, ok := set["diff"]; ok {
		t.Error("keeps an empty font")
	}
}
