package selfupdate

import "fmt"

// OtherInstallationError reports an unfinished update of another copy of the
// application that uses the same state directory. The state directory has one
// journal, so this copy cannot update until the other one is done with it.
type OtherInstallationError struct{ Target, Recovery string }

func (e *OtherInstallationError) Error() string {
	return fmt.Sprintf("the update of another installation at %s is unfinished, its recovery tool is %s", e.Target, e.Recovery)
}

func (m *Manager) owns(t Transaction) bool { return t.Target == m.Target && t.Identity == m.Identity }

// unfinishedElsewhere returns nil if the other installation no longer needs
// its journal, which the next update here may then replace.
func (m *Manager) unfinishedElsewhere(t Transaction) error {
	if finished(t.Phase) {
		return nil
	}
	return &OtherInstallationError{t.Target, m.RecoveryScript(t)}
}

func finished(phase string) bool {
	return phase == "healthy" || phase == "failed" || phase == "recovered"
}
