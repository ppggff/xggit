package theme

import (
	"testing"
)

func TestThemeFormUsesDraftOnlyForDraftActions(t *testing.T) {
	var s State
	v := map[string]string{}
	CommandDefaults(v, s, "selected", true)
	if v["target"] != "selected" {
		t.Fatal(v)
	}
	s.editor.Open = true
	s.editor.Draft.ID, s.editor.Role = "draft", "accent"
	CommandDefaults(v, s, "selected", false)
	if v["target"] != "selected" || v["role"] != "accent" {
		t.Fatal(v)
	}
	CommandDefaults(v, s, "selected", true)
	if v["target"] != "draft" {
		t.Fatal(v)
	}
}
