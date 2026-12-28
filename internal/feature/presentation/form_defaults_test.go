package presentation

import (
	"testing"
)

func TestEditorFormSeparatesDefaultSettingsAndPageLayout(t *testing.T) {
	v := map[string]string{"scope": "page"}
	if EditorField("tabWidth", v) || !EditorField("wrap", v) || PanelNeedsPage("sidebar", "", "") || !PanelNeedsPage("files", "", "") {
		t.Fatal(v)
	}
	EditorDefaults(v, 1, true, "3")
	if !EditorField("tabWidth", v) || v["columns"] != "1" || v["wrap"] != "true" || v["context"] != "3" {
		t.Fatal(v)
	}
	EditorDefaults(v, 2, false, "3")
	if v["columns"] != "2" {
		t.Fatal(v)
	}
}
