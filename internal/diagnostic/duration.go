package diagnostic

import (
	"fmt"
	"time"
)

// DurationText is how the application writes the time that work took.
func DurationText(d time.Duration) string {
	if d >= time.Second {
		return fmt.Sprintf("%.2f s", d.Seconds())
	}
	return fmt.Sprintf("%.1f ms", float64(d.Microseconds())/1000)
}
