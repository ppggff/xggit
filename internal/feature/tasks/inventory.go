package tasks

// Inventory scans the host's ordered application, repository and page
// batches. Mutating consumers must finish taking the snapshot before they
// stop any job. A point lookup can stop at the first matching slot.
type Inventory[T any] struct {
	match func(T) bool
	found bool
	item  T
	list  []T
}

func SnapshotJobs[T any](capacity int) Inventory[T] {
	return Inventory[T]{list: make([]T, 0, capacity)}
}
func FindJob[T any](matches func(T) bool) Inventory[T] { return Inventory[T]{match: matches} }
func (q *Inventory[T]) Add(group []T) bool {
	if q.match == nil {
		q.list = append(q.list, group...)
		return false
	}
	for _, job := range group {
		if q.match(job) {
			q.item, q.found = job, true
			return true
		}
	}
	return false
}
func (q *Inventory[T]) Match() (T, bool) { return q.item, q.found }

// TakeSnapshot transfers the completed list. Future collection starts
// with a fresh backing array and cannot change previously returned jobs.
func (q *Inventory[T]) TakeSnapshot() []T {
	out := q.list
	q.list = nil
	return out
}
