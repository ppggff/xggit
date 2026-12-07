package viewstate

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNumberWorkspaceShapeRetainsCurrentDraftAndReading(t *testing.T) {
	legacy := `{"Valid":false,"Draft":"1e","Initialized":true,"Anchor":1,"Caret":2,"Focused":true}`
	var value NumberInput
	if err := json.Unmarshal([]byte(legacy), &value); err != nil {
		t.Fatal(err)
	}
	if value.Draft != "1e" || value.Valid || !value.Initialized || value.Anchor != 1 || value.Caret != 2 || !value.Focused {
		t.Fatal("current workspace values lost", value)
	}
	value.RestoreNext = true
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual map[string]any
	json.Unmarshal([]byte(legacy), &expected)
	json.Unmarshal(raw, &actual)
	if !reflect.DeepEqual(expected, actual) {
		t.Fatal("numeric workspace shape changed", string(raw))
	}
}
