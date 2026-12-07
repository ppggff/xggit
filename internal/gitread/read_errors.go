package gitread

import (
	"errors"
	"fmt"
	"strings"
)

var ErrObjectUnavailable = errors.New("Git object is unavailable locally (automatic fetch disabled)")

func gitFailure(command string, err error, stderr string) error {
	detail := strings.TrimSpace(stderr)
	lower := strings.ToLower(detail)
	for _, pattern := range []string{"missing blob", "missing tree", "missing commit", "bad object ", "not a valid object", "could not read ", "unable to read ", "not a tree object", "unable to read sha1", "could not get object info", "invalid object name"} {
		if strings.Contains(lower, pattern) {
			return fmt.Errorf("%w: git %s: %w: %s", ErrObjectUnavailable, command, err, detail)
		}
	}
	return fmt.Errorf("git %s: %w: %s", command, err, detail)
}
