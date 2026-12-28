package body

import (
	"testing"
)

func TestZoomFieldRequiresAbsoluteZoom(t *testing.T) {
	if ZoomField("value", nil) || !ZoomField("direction", nil) || !ZoomField("value", map[string]string{"direction": "set"}) {
		t.Fatal("unexpected zoom field")
	}
}
