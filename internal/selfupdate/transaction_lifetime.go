package selfupdate

import "context"

// One journal owner at a time; the manager lifetime lock is held only for
// admission and release, so Close cancels immediately while retaining file
// locks until actual IO has ended. Waiting writers retain the same ownership.
func (m *Manager) beginTransaction(parent context.Context) (context.Context, func(), error) {
	scope, err := m.Capture()
	if err != nil {
		return nil, nil, err
	}
	ctx, release, err := scope.Bind(parent)
	if err != nil {
		return nil, nil, err
	}
	m.journalMu.Lock()
	if err := ctx.Err(); err != nil {
		m.journalMu.Unlock()
		release()
		return nil, nil, err
	}
	return ctx, func() { m.journalMu.Unlock(); release() }, nil
}
