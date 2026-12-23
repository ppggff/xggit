package filelist

// Change is a prepared edit. A read can finish after the filter was edited
// again, so it carries only the values to set and applies to the options that
// are current at publication.
type Change struct {
	setOrder, setFilter, setWhole, setFlat bool

	order       Order
	filter      string
	whole, flat bool
}

func (c Change) Apply(o Options) Options {
	if c.setOrder {
		o.order = c.order.stored()
	}
	if c.setFilter {
		o.filter = c.filter
	}
	if c.setWhole {
		o.whole = c.whole
	}
	if c.setFlat {
		o.flat = c.flat
	}
	return o
}

// Relists reports whether the extent or shape of the list is set, beyond the
// effect of a filter.
func (c Change) Relists() bool { return c.setWhole || c.setFlat }

// SplitFilter separates typed text, which applies at once, from the part that
// may wait for a read.
func (c Change) SplitFilter() (filter, rest Change, ok bool) {
	filter = Change{setFilter: c.setFilter, filter: c.filter}
	c.setFilter, c.filter = false, ""
	return filter, c, filter.setFilter
}

// WithFilter also sets the filter text, leaving the rest of the change alone.
func (c Change) WithFilter(filter string) Change {
	c.setFilter, c.filter = true, filter
	return c
}

func OrderChange(order Order) Change { return Change{setOrder: true, order: order} }

// FilterChange edits the filter text. Clearing it in a file tree also ends a
// search over the whole revision, unless paths are shown as a flat list.
func (o Options) FilterChange(filter string, tree bool) Change {
	c := Change{}.WithFilter(filter)
	if filter == "" && tree {
		c.setWhole, c.whole = true, o.flat
	}
	return c
}

// ScopeChange chooses all paths or loaded folders. A flat list needs all paths,
// so returning to loaded folders also returns to the tree.
func ScopeChange(whole bool) Change {
	return Change{setWhole: true, whole: whole, setFlat: !whole}
}

func LayoutChange(flat, tree bool) Change {
	all := flat && tree
	return Change{setFlat: true, flat: flat, setWhole: all, whole: all}
}
