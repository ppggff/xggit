package preferences

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/avatar"
	"xggit/internal/diagnostic"
	"xggit/internal/historyview"
	"xggit/internal/titlebar"
	"xggit/internal/typeface"
)

func text(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// chosen differs from the defaults in every setting that the form has.
func chosen() Values {
	source := false
	v := Values{
		AutomationEnabled: true, AutomationContentRead: true, ActivityMotionDisabled: true,
		ToolbarSlots: 2, GitExecutable: "/bin/git", OperationsDisabled: true,
		Diagnostics: &diagnostic.Config{Level: "debug", Save: true, CaptureGit: true, FileMiB: 8, Files: 5, Days: 30, OutputKiB: 128},
		Font:        "Menlo", Theme: "ocean", HoverModifier: "alt", AvatarSource: avatar.Local, AvatarDirectory: "/faces", AvatarShape: avatar.Circle,
		Language: "en", FontSize: 17, TabSize: 8, ShowWhitespace: true, DiffMarkerPosition: MarkersNative, ListHoverDisabled: []string{"files", "todo"},
		DiffContext: "full", HashLength: 12, GraphLaneSpacing: 40, HistoryBatch: 500, AutoHistoryLimit: -1,
		Wrap: true, SourceWrap: &source, BlameWrap: true, SearchContextWrap: true, MarkdownCodeWrap: true, CommandOutputWrap: true, Layout: 1,
		AutoUpdateChecksDisabled: true, AutoUpdateCheckIntervalHours: 48, Typefaces: typeface.Set{"diff": {Family: "Georgia", Size: 20}},
	}
	for _, opt := range ConnectionSwitches(&v.OptIns) {
		*opt.Value = true
	}
	return v
}

func TestSwitchBindingsFollowTheStoredKeys(t *testing.T) {
	var v OptIns[bool]
	all := ConnectionSwitches(&v)
	shape := reflect.TypeOf(v)
	if len(all) != shape.NumField() {
		t.Fatal("missing setting binding", len(all), shape.NumField())
	}
	for i := range shape.NumField() {
		key, _, _ := strings.Cut(shape.Field(i).Tag.Get("json"), ",")
		at := slices.IndexFunc(all, func(o ConnectionSwitch[bool]) bool { return o.Field == key })
		if at < 0 || all[at].Label == "" || all[at].Caption == "" {
			t.Fatal("missing switch", key)
		}
		*all[at].Value = true
		if !reflect.ValueOf(v).Field(i).Bool() {
			t.Fatal("switch bound to another setting", key)
		}
		*all[at].Value = false
	}
}

func TestFormAndAppliedSourceWrapAreIndependent(t *testing.T) {
	v := chosen()
	f := v.Form()
	next := v.With(f)
	*f.SourceWrap = true
	if *v.SourceWrap || *next.SourceWrap {
		t.Fatal("a later draft edit changed installed reading options")
	}
	*next.SourceWrap = true
	if *v.SourceWrap {
		t.Fatal("applied settings share the previous source preference")
	}
}

func TestAFormKeepsEverySetting(t *testing.T) {
	want := chosen()
	v := reflect.ValueOf(want)
	for _, field := range reflect.VisibleFields(v.Type()) {
		if field.Anonymous {
			continue
		}
		// The window does not edit these.
		if name := field.Name; v.FieldByIndex(field.Index).IsZero() != slices.Contains([]string{"ToolbarOrder", "ToolbarUsage", "InterfaceZoom"}, name) {
			t.Error("the sample does not choose", name)
		}
	}
	base := Defaults()
	base.ToolbarOrder, base.ToolbarUsage, base.InterfaceZoom = []string{"a"}, map[string]titlebar.Use{"a": {Count: 1}}, 125
	want.ToolbarOrder, want.ToolbarUsage, want.InterfaceZoom = base.ToolbarOrder, base.ToolbarUsage, base.InterfaceZoom
	// Git is replaced only after it has been checked.
	if want.Form().GitExecutable != want.GitExecutable {
		t.Error("the form does not name Git")
	}
	want.GitExecutable = base.GitExecutable
	if got := base.With(want.Form()); text(t, got) != text(t, want) {
		t.Errorf("got  %s\nwant %s", text(t, got), text(t, want))
	}
	base = base.Known([]string{"a"})
	base.Language, base.DiffContext, base.AutoUpdateCheckIntervalHours = "zh-Hans", "3", 24
	if got := want.With(base.Form()); text(t, got) != text(t, base) {
		t.Errorf("got  %s\nwant %s", text(t, got), text(t, base))
	}
}

func TestAFormOfAnOlderVersionChangesOnlyWhatItHas(t *testing.T) {
	v := chosen()
	got := v.With(Form{})
	for name, same := range map[string]bool{
		"updates": got.AutoUpdateChecksDisabled, "interval": got.AutoUpdateCheckIntervalHours == 48, "typefaces": len(got.Typefaces) == 1,
		"cli": got.AutomationEnabled && got.AutomationContentRead, "feedback": got.CLIFeedback, "usage": got.CLIUsageRecording,
		"title bar": got.Titlebar() == v.Titlebar(), "markers": got.DiffMarkerPosition == MarkersNative, "hover": len(got.ListHoverDisabled) == 2,
		"spacing": got.GraphLaneSpacing == 40, "avatars": got.Avatars() == v.Avatars(),
	} {
		if !same {
			t.Error("lost", name)
		}
	}
	if got.Font != "monospace" || got.FontSize != 9 || got.TabSize != 1 || got.DiffContext != "3" || got.HashLength != 9 || got.HoverModifier != "shift" || got.Language != "zh-Hans" {
		t.Error("unusable values were kept", text(t, got))
	}
	on := true
	if got := (Values{}).With(Form{LegacyAutomation: &on, AutomationContentRead: &on}); got.AutomationEnabled || got.AutomationContentRead {
		t.Error("a form of an older version turned the CLI on")
	}
}

func TestAnOpenFormIsCompletedFromTheSettings(t *testing.T) {
	v := chosen()
	f := Form{Font: "kept"}.Completed(v)
	if f.Font != "kept" || f.DiffMarkerPosition != MarkersNative || !slices.Equal(f.ListHoverDisabled, v.ListHoverDisabled) || f.GraphLaneSpacing != 40 || f.Typefaces["diff"].Size != 20 {
		t.Error(text(t, f))
	}
	own := Form{DiffMarkerPosition: "later", ListHoverDisabled: []string{}, GraphLaneSpacing: 1000, Typefaces: typeface.Set{"files": {Size: 15}}}.Completed(v)
	if own.DiffMarkerPosition != MarkersFixed || own.ListHoverDisabled == nil || len(own.ListHoverDisabled) != 0 || own.GraphLaneSpacing != historyview.MaxGraphLaneSpacing || len(own.Typefaces) != 1 || own.Typefaces["files"].Size != 15 {
		t.Error(text(t, own))
	}
	if f := (Form{}).Completed(Values{}); f.ListHoverDisabled == nil || f.GraphLaneSpacing != historyview.NormalizeGraphLaneSpacing(0) || f.Typefaces == nil {
		t.Error("nothing to complete it from", text(t, f))
	}
}

// Whoever has a copy can write to it.
func TestACloneSharesNothing(t *testing.T) {
	f := chosen().Form()
	on := true
	f.LegacyAutomation = &on
	before := text(t, f)
	c := f.Clone()
	if text(t, c) != before {
		t.Fatal(text(t, c))
	}
	v := reflect.ValueOf(&c).Elem()
	for _, field := range reflect.VisibleFields(v.Type()) {
		if field.Anonymous {
			continue
		}
		switch field := v.FieldByIndex(field.Index); field.Kind() {
		case reflect.Pointer:
			field.Elem().SetZero()
		case reflect.Slice:
			field.Index(0).SetZero()
		case reflect.Map:
			field.Clear()
		}
	}
	if text(t, f) != before {
		t.Error("the copy writes to the form", text(t, f))
	}
	same := true
	if c := (Form{Wrap: true, SourceWrap: &same}).Clone(); c.SourceWrap != nil {
		t.Error("a choice that changes nothing was kept")
	}
}

func TestSettingsOfOtherVersionsAreMadeUsable(t *testing.T) {
	odd := Values{
		FontSize: 99, TabSize: 99, ToolbarSlots: 9, ToolbarUsage: map[string]titlebar.Use{"a": {Count: 1}, "gone": {Count: 5}}, DiffMarkerPosition: "x", HoverModifier: "x",
		AvatarSource: "x", AvatarShape: "x", HashLength: 1, GraphLaneSpacing: 1, HistoryBatch: 5000, AutoHistoryLimit: -7, Typefaces: typeface.Set{"diff": {Size: 99}, "x": {Size: 12}},
	}.Known([]string{"a", "b"})
	if odd.FontSize != 30 || odd.TabSize != 16 || odd.ToolbarSlots != 5 || len(odd.ToolbarUsage) != 1 || !slices.Equal(odd.ToolbarOrder, []string{"a", "b"}) || odd.DiffMarkerPosition != MarkersFixed || odd.HoverModifier != "shift" ||
		odd.AvatarSource != avatar.Letters || odd.AvatarShape != avatar.Rounded || odd.HashLength != 7 || odd.GraphLaneSpacing != historyview.MinGraphLaneSpacing || odd.HistoryBatch != 1000 || odd.AutoHistoryLimit != 100000 || len(odd.Typefaces) != 0 || *odd.Diagnostics != diagnostic.Defaults() {
		t.Error(text(t, odd))
	}
	if low := (Values{Diagnostics: &diagnostic.Config{Level: "x", Files: 99}}).Known(nil); low.FontSize != 9 || low.TabSize != 1 || *low.Diagnostics != diagnostic.Normalize(diagnostic.Config{Level: "x", Files: 99}) {
		t.Error(text(t, low))
	}
	ids := []string{"a", "b"}
	fresh := Defaults()
	fresh.ToolbarOrder = ids
	if got := fresh.Known(ids); got.Font != "monospace" || got.FontSize != 13 || got.TabSize != 4 || got.ToolbarSlots != 3 || got.HashLength != 9 || got.HistoryBatch != 200 || got.AutoHistoryLimit != 100000 || got.HoverModifier != "shift" || got.Diagnostics.Level != diagnostic.Defaults().Level {
		t.Error(text(t, got))
	}
}

func TestSingleValues(t *testing.T) {
	yes, no := true, false
	for _, c := range []struct {
		diff   bool
		choice *bool
		want   bool
	}{{true, nil, true}, {false, nil, false}, {true, &no, false}, {false, &yes, true}} {
		if got := SourceWraps(c.diff, c.choice); got != c.want {
			t.Error(c, got)
		}
		kept := SourceWrap(c.diff, c.want)
		if SourceWraps(c.diff, kept) != c.want || (kept == nil) != (c.diff == c.want) {
			t.Error(c, kept)
		}
	}
	for in, want := range map[int]int{0: 0, -1: 200, 1: 1, 200: 200, 1000: 1000, 1001: 1000} {
		if got := HistoryBatch(in); got != want {
			t.Error("batch", in, got)
		}
	}
	for in, want := range map[int]int{-2: 100000, -1: -1, 0: 0, 7: 7} {
		if got := HistoryLimit(in); got != want {
			t.Error("limit", in, got)
		}
	}
	for in, want := range map[int]int{0: 9, 6: 7, 7: 7, 64: 64, 65: 64} {
		if got := HashLength(in); got != want {
			t.Error("hash", in, got)
		}
	}
	for in, want := range map[int]int{0: 100, 75: 75, 76: 100, 200: 200} {
		if got := Zoom(in); got != want {
			t.Error("zoom", in, got)
		}
	}
	for in, want := range map[string]string{"": "zh-Hans", "EN-us": "en", "en": "en", "fr": "zh-Hans"} {
		if got := Language(in); got != want {
			t.Error("language", in, got)
		}
	}
	for _, key := range []string{"always", "alt", "shift"} {
		if Modifier(key) != key {
			t.Error(key)
		}
	}
	for _, lines := range DiffContexts {
		if DiffContext(lines) != lines {
			t.Error(lines)
		}
	}
}

func TestListsThatDoNotReactToThePointer(t *testing.T) {
	disabled := []string{"todo", "files"}
	off := WithListHover(disabled, "blame", false)
	if !slices.Equal(off, []string{"blame", "files", "todo"}) || !slices.Equal(disabled, []string{"todo", "files"}) {
		t.Error(off, disabled)
	}
	if again := WithListHover(off, "blame", false); !slices.Equal(again, off) {
		t.Error("listed twice", again)
	}
	if on := WithListHover(off, "files", true); !slices.Equal(on, []string{"blame", "todo"}) {
		t.Error(on)
	}
	v := Values{ListHoverDisabled: off}
	for _, option := range ListHovers {
		if HoverList(option.Field) != option.List || v.NoListHover(option.List) != slices.Contains(off, option.List) {
			t.Error(option)
		}
	}
	if HoverList("font") != "" {
		t.Error("another field is taken for a list")
	}
}

func TestHistoryPageSizeBoundsEvenUnboundedLoading(t *testing.T) {
	for input, want := range map[int]int{-1: 200, 0: 1000, 1: 1, 999: 999, 1100: 1000} {
		v := Values{HistoryBatch: input}
		if got := HistoryPageSize(v.HistoryBatch); got != want || v.HistoryBatch != input {
			t.Fatal(input, got)
		}
		if got := HistoryReadPolicy(input, -1); got.Batch != want || got.AutoLimit != -1 || got.All != (input == 0) {
			t.Fatal("wrong settings captured for a history read", input, got)
		}
	}
}

func TestTitlebarChangeAndFormAgreeOnControlGroup(t *testing.T) {
	v := chosen()
	before := text(t, v)
	next := titlebar.Configuration{Slots: 0, Motion: true}
	f := v.Form()
	f.ActivityMotion, f.ToolbarSlots = &next.Motion, &next.Slots
	got := v.WithTitlebar(next)
	if got.Titlebar() != next || text(t, got) != text(t, v.With(f)) || text(t, v) != before {
		t.Fatal("title bar and settings window differ or changed their input")
	}
}
