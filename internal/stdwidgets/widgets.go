package stdwidgets

import "github.com/egoist/mygo/ui"

type ListPosition struct {
	Row       int
	Offset    float64
	Following bool
}

func SnapshotPosition(s *ui.ListState) ListPosition {
	first, _ := s.Visible()
	return ListPosition{Row: max(0, first), Following: s.FollowEnd && s.AtEnd()}
}
func RestorePosition(s *ui.ListState, p ListPosition) {
	if p.Following {
		s.ScrollToEnd()
		return
	}
	s.HoldPlace()
	s.ScrollTo(max(0, p.Row), ui.Start)
}

// Keep committed text in public indexed storage. A view only publishes IME
// composition observations from a live frame.
type Observation struct {
	buffer    *ui.TextBuffer
	Composing bool
}
type Observed struct {
	Text              string
	Composing, Queued bool
}

func (o Observation) Capture() (Observed, bool) {
	if o.buffer == nil {
		return Observed{}, false
	}
	return Observed{Text: o.buffer.String(), Composing: o.Composing}, true
}

type binding struct {
	data           *ui.TextBuffer
	ownerValue     string
	offered        string
	offeredVersion uint64
}
type buffers map[string]*binding

// TextField binds a native buffer to a detached owner projection. A native edit
// can arrive between frames. Read it once before reconciling a rejected offer.
func TextField(c *ui.Context, key, value string, multiline bool) (ui.Element, string, Observation) {
	pool := ui.Local(c.Root(), "xggit/standard-text-buffers", func() buffers { return buffers{} })
	b := (*pool)[key]
	if b == nil {
		b = &binding{data: ui.NewTextBuffer(value), ownerValue: value, offered: value}
		(*pool)[key] = b
	} else if value != b.ownerValue || value != b.offered && b.data.Version() == b.offeredVersion {
		if b.data.String() != value {
			b.data.Set(value)
		}
	}
	b.ownerValue = value
	var field ui.Element
	if multiline {
		field = ui.TextAreaBufferBase(c, b.data)
	} else {
		field = ui.TextInputBuffer(c, b.data)
	}
	field.OnUnmount(func() {
		if (*pool)[key] == b {
			delete(*pool, key)
		}
	})
	b.offered = b.data.String()
	b.offeredVersion = b.data.Version()
	return field, b.offered, Observation{buffer: b.data, Composing: field.Composing()}
}

// PointerHeld observes primary presses at this window's root so a native
// resize can publish the final value on release, including canceled presses.
func PointerHeld(c *ui.Context) bool {
	root := c.Root()
	pressed := ui.Local(root, "xggit/primary-pointer", func() bool { return false })
	root.ObserveInput(func(event ui.InputEvent) {
		if event.Button == 0 {
			switch event.Kind {
			case ui.InputPointerDown:
				*pressed = true
			case ui.InputPointerUp:
				*pressed = false
			}
		}
	})
	return *pressed
}

// GuardedClick keeps the visual key independent of the current intent. A
// primary press that crosses an intent change or a disabled frame is stale.
// Keyboard and accessibility activations use the current intent.
func GuardedClick(button ui.Element, token string, enabled bool) bool {
	type gesture struct {
		token           string
		held, blocked   bool
		releasedBlocked bool
	}
	press := ui.Local(button, "guarded-press", func() gesture { return gesture{} })
	press.blocked = press.blocked || press.held && (!enabled || press.token != token)
	button.ObserveInput(func(event ui.InputEvent) {
		if event.Button != 0 {
			return
		}
		switch event.Kind {
		case ui.InputPointerDown:
			*press = gesture{held: true, blocked: !enabled, token: token}
		case ui.InputPointerUp:
			press.releasedBlocked = press.held && (press.blocked || press.token != token || event.Canceled)
			press.held = false
		}
	})
	clicked := button.Clicked() && enabled && !press.releasedBlocked
	press.releasedBlocked = false
	return clicked
}
