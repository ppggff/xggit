package themeedit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

const MaxFileBytes = 64 << 10

// Decode accepts only the versioned theme document. File IO and publication
// belong to the executor; importing never preserves another catalog's ID.
func Decode(data []byte, palettes map[string]Palette) (Definition, error) {
	var t Definition
	if len(data) > MaxFileBytes {
		return t, fmt.Errorf("主题文件超过 64 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&t); err != nil {
		return t, err
	}
	var tail json.RawMessage
	if err := d.Decode(&tail); err != io.EOF {
		return t, fmt.Errorf("主题包含多余内容")
	}
	t.ID = ""
	return t, Validate(t, palettes[t.Base])
}

func Encode(t Definition, palette Palette) ([]byte, error) {
	if err := Validate(t, palette); err != nil {
		return nil, err
	}
	return json.MarshalIndent(t, "", "  ")
}

func Imported(original State, t Definition, palette Palette, settingsOpen bool) (State, error) {
	if err := Validate(t, palette); err != nil {
		return State{}, err
	}
	t = Clone(t)
	t.ID = ""
	for role, color := range palette.Defaults {
		if _, ok := t.Colors[role]; !ok {
			t.Colors[role] = color
		}
	}
	return State{Open: true, Preview: true, ReturnSettings: settingsOpen || original.ReturnSettings, Draft: t, Role: "ui.Background", Hex: t.Colors["ui.Background"], Group: "界面"}, nil
}
