package app

import "reflect"

func sameReferences(a, b filterState) bool {
	return a.ReferenceMode == b.ReferenceMode && reflect.DeepEqual(cloneFlags(a.Included), cloneFlags(b.Included)) && reflect.DeepEqual(cloneFlags(a.Hidden), cloneFlags(b.Hidden))
}
