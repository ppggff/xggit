// Package bookmark names an object of a repository that the user marked or
// visited.
package bookmark

import "slices"

// Bookmark is such an object. The settings file and the workspace file store it.
type Bookmark struct{ Kind, Target, Label, Path string }

// Key tells objects apart. The label does not count.
type Key struct{ Kind, Target, Path string }

func (b Bookmark) Key() Key { return Key{b.Kind, b.Target, b.Path} }

// Index is the place of an object in a list, or -1.
func Index(list []Bookmark, b Bookmark) int {
	key := b.Key()
	return slices.IndexFunc(list, func(v Bookmark) bool { return v.Key() == key })
}

// Visit records the latest label for a location without changing a prior
// settings snapshot. Only the kind, target and path identify the visit.
func Visit(prior []Bookmark, latest Bookmark) []Bookmark {
	next := make([]Bookmark, 1, min(len(prior)+1, 30))
	next[0] = latest
	key := latest.Key()
	for _, v := range prior {
		if len(next) == 30 {
			break
		}
		if v.Key() != key {
			next = append(next, v)
		}
	}
	return next
}
