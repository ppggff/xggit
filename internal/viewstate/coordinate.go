package viewstate

import "math"

// ValidCoordinate accepts a scroll position that a component may report.
func ValidCoordinate(value float64) bool {
	return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}
