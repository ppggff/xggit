package rowset

// Lookup is a read-only index of values used to draw list rows. The zero
// value is empty. Fetching a missing key returns the value type's zero.
type Lookup[V any] struct{ entries map[string]V }

// Published shares a completed index without a copy per frame. Its owner
// must publish a replacement map for any further changes.
func Published[V any](entries map[string]V) Lookup[V] { return Lookup[V]{entries: entries} }

func (v Lookup[V]) Get(key string) V { return v.entries[key] }
func (v Lookup[V]) Len() int         { return len(v.entries) }
