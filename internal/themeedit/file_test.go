package themeedit

import (
	"bytes"
	"testing"
)

func TestFileDefinitionValidationOwnershipAndImportDefaults(t *testing.T) {
	p := Palette{Defaults: map[string]string{"ui.Background": "#101010", "ui.Text": "#ffffff"}}
	palettes := map[string]Palette{"": p}
	data := []byte(`{"version":1,"id":"custom:foreign","name":"Imported","base":"","colors":{"ui.Text":"#203040"}}`)
	d, err := Decode(data, palettes)
	if err != nil || d.ID != "" {
		t.Fatal(d, err)
	}
	s, err := Imported(State{ReturnSettings: true}, d, p, false)
	if err != nil || !s.Open || !s.Preview || !s.ReturnSettings || s.Hex != "#101010" || s.Draft.Colors["ui.Text"] != "#203040" {
		t.Fatal(s, err)
	}
	s.Draft.Colors["ui.Text"] = "#ff0000"
	if d.Colors["ui.Text"] != "#203040" || len(d.Colors) != 1 || p.Defaults["ui.Text"] != "#ffffff" {
		t.Fatal("import shares or rewrites input")
	}
	d.ID = "custom:kept-for-export"
	encoded, err := Encode(d, p)
	if err != nil || !bytes.Contains(encoded, []byte(d.ID)) {
		t.Fatal(err, string(encoded))
	}
	for _, bad := range [][]byte{bytes.Repeat([]byte("x"), MaxFileBytes+1), append(bytes.Clone(data), []byte(`{}`)...), []byte(`{"version":2}`), []byte(`{"version":1,"name":"X","base":"bad","colors":{}}`), bytes.Replace(data, []byte(`"name"`), []byte(`"unknown"`), 1), bytes.Replace(data, []byte("#203040"), []byte("#12"), 1)} {
		if _, err := Decode(bad, palettes); err == nil {
			t.Fatal("invalid theme accepted", len(bad))
		}
	}
}
