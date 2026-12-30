package settings

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

// The recording holds every text and choice of the window, in its order. Write
// it anew with XGGIT_RECORD=1 and read the difference.
func TestEveryTextOfTheWindow(t *testing.T) {
	var out strings.Builder
	record := func(title string, h *fakeHost) {
		s := h.window(WindowInput{})
		fmt.Fprintf(&out, "## %s\n%s\n", title, s.Values().ValidationMessage)
		for _, f := range s.Fields() {
			v := reflect.ValueOf(f)
			sep := ""
			for i := range v.NumField() {
				part := v.Field(i)
				if !part.IsZero() {
					fmt.Fprintf(&out, "%s%s=%v", sep, v.Type().Field(i).Name, part)
					sep = " "
				}
			}
			out.WriteString("\n")
		}
	}
	h := opened()
	record("as saved", h)
	h.do(t, "settings.edit", Edit{Fields: []Field{
		{Name: "avatarSource", Value: "local"}, {Name: "avatarDirectory", Value: "faces"}, {Name: "fontSize", Value: "x"}, {Name: "logLevel", Value: "debug"},
		{Name: "autoUpdateCheckIntervalHours", Value: "1"}, {Name: "historyBatch", Value: "0"}, {Name: "autoHistoryLimit", Value: "x"}, {Name: "diffContext", Value: "full"},
		{Name: "typeface.diff.size", Value: "12"}, {Name: "logDays", Value: "0"}, {Name: "hoverModifier", Value: "always"}, {Name: "gitExecutable", Value: "bin/git"},
	}})
	record("wrong and unusual values", h)
	const path = "testdata/window.txt"
	if os.Getenv("XGGIT_RECORD") != "" {
		if err := os.WriteFile(path, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, lines := strings.Split(out.String(), "\n"), strings.Split(string(want), "\n")
	if len(got) != len(lines) {
		t.Fatalf("%d lines, recorded %d", len(got), len(lines))
	}
	for i := range got {
		if got[i] != lines[i] {
			t.Errorf("line %d\n got %s\nwant %s", i+1, got[i], lines[i])
		}
	}
}
