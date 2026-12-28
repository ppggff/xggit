package workspace

// Deferred holds a detached, value-only panel record until its repository is
// ready. The epoch belongs to the live panel, never to the saved session.
type Deferred[T comparable] struct {
	value   T
	epoch   uint64
	pending bool
}

func Await[T comparable](value T, epoch uint64) Deferred[T] {
	return Deferred[T]{value: value, epoch: epoch, pending: true}
}

func (d Deferred[T]) Current(epoch uint64) (T, bool) {
	if d.pending && epoch == d.epoch {
		return d.value, true
	}
	var zero T
	return zero, false
}

// Discard reports a superseded record exactly once. The input owner must
// then forget only those saved poses it had not yet installed.
func (d Deferred[T]) Discard(epoch uint64) (Deferred[T], bool) {
	if d.pending && epoch != d.epoch {
		return Deferred[T]{}, true
	}
	return d, false
}

// Take consumes a current record exactly once. A closed or reopened panel
// supersedes it even if repository discovery is still in flight.
func (d Deferred[T]) Take(open bool, epoch uint64, busy bool) (Deferred[T], T, bool) {
	var zero T
	if !open || d.epoch != epoch {
		return Deferred[T]{}, zero, false
	}
	if !d.pending || busy {
		return d, zero, false
	}
	return Deferred[T]{}, d.value, true
}

func (d Deferred[T]) TakeForRepository(epoch uint64, opening bool, queued int) (Deferred[T], T, bool) {
	return d.Take(true, epoch, opening || queued > 0)
}
