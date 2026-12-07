package app

import "reflect"

func scopeFlagsMatch(p *page, v filterState) bool {
	return p.referenceMode == v.ReferenceMode && reflect.DeepEqual(cloneFlags(p.included), cloneFlags(v.Included)) && reflect.DeepEqual(cloneFlags(p.hidden), cloneFlags(v.Hidden))
}
