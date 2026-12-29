package undo

import (
	"encoding/json"
	"testing"
)

func TestCheckProjectionReadsOnlySuppliedStackFences(t *testing.T) {
	if CheckProjection(nil, nil) != nil {
		t.Fatal("missing token")
	}
	raw := json.RawMessage(`{"projectionToken":"1"}`)
	if CheckProjection(raw, func() string { return "1" }) != nil {
		t.Fatal("current token rejected")
	}
	for _, token := range []string{"", "2"} {
		if e := CheckProjection(raw, func() string { return token }); e == nil || e.Code != "invalid_target" {
			t.Fatal(token, e)
		}
	}
}
