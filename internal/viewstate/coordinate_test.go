package viewstate

import (
	"math"
	"testing"
)

func TestValidCoordinate(t *testing.T) {
	for value, want := range map[float64]bool{0: true, 12.5: true, -0.1: false, math.Inf(1): false, math.Inf(-1): false} {
		if ValidCoordinate(value) != want {
			t.Error(value)
		}
	}
	if ValidCoordinate(math.NaN()) {
		t.Error("NaN")
	}
}
