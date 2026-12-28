package detail

type Display struct {
	Mode, Pending, Notice             string
	Info, Focused, Visible, Available bool
}

func modeName(mode int) string {
	if mode == 1 {
		return "tree"
	}
	return "changes"
}

// The pending mode describes a request. It must never replace the mode of
// the committed detail until that request has actually published a result.
func Describe(s State, mode int, pending *int, unavailable bool, available func() bool) Display {
	v := Display{Mode: modeName(mode), Notice: s.Notice(), Info: s.Info(), Focused: s.Focused(), Visible: !s.Hidden(), Available: !unavailable && available()}
	if pending != nil {
		v.Pending = modeName(*pending)
	}
	return v
}
