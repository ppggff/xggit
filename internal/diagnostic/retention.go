package diagnostic

import (
	"context"
	"time"
)

func logFilenames(count int) []string {
	names := make([]string, 0, count)
	for i := count - 1; i > 0; i-- {
		names = append(names, "read-"+stringNumber(i)+".jsonl")
	}
	return append(names, "read-current.jsonl")
}
func stringNumber(n int) string { return string(rune('0' + n)) }

// Automatic retention runs inside the exclusive writer owner. User maintenance
// will acquire an explicit prepared lease before committing this same file plan.
func applyRetentionPolicy(dir string, c Config, now time.Time) error {
	p, err := prepareMaintenanceFiles(context.Background(), dir, c, "expired", now)
	if err != nil {
		return err
	}
	defer p.discard()
	_, err = p.commit()
	return err
}
