package settings

import "xggit/internal/preferences"

// Both the displayed value and the edit point at the same draft member.
// Older workspaces may omit an optional choice. Only then does the window
// display the installed value.
type toggleSpec struct {
	label, caption string
	wrap           bool
	value          func(*preferences.Form, *preferences.Values) bool
}

func (in input) boolean() (bool, bool) {
	return in.Value == "true", in.Value == "true" || in.Value == "false"
}

func checkbox(name, category, label, caption string, at func(*preferences.Form) *bool) definition {
	d := setting(name, category, func(f *preferences.Form, in input) bool {
		on, ok := in.boolean()
		if ok {
			*at(f) = on
		}
		return ok
	})
	d.toggle = &toggleSpec{label: label, caption: caption, value: func(f *preferences.Form, _ *preferences.Values) bool { return *at(f) }}
	return d
}

func optional(name, category, label, caption string, at func(*preferences.Form) **bool, installed func(*preferences.Values) bool) definition {
	d := setting(name, category, func(f *preferences.Form, in input) bool {
		on, ok := in.boolean()
		if ok {
			*at(f) = &on
		}
		return ok
	})
	d.toggle = &toggleSpec{label: label, caption: caption, value: func(f *preferences.Form, v *preferences.Values) bool {
		if choice := *at(f); choice != nil {
			return *choice
		}
		return installed(v)
	}}
	return d
}

func wrapSwitch(name, caption string, at func(*preferences.Form) *bool) definition {
	d := checkbox(name, "reading", "", caption, at)
	d.toggle.wrap = true
	return d
}

func wrap(name, caption string, show func(*preferences.Form) bool, write writer) definition {
	d := setting(name, "reading", write)
	d.toggle = &toggleSpec{caption: caption, wrap: true, value: func(f *preferences.Form, _ *preferences.Values) bool { return show(f) }}
	return d
}

func writeLegacyWrap(f *preferences.Form, in input) bool {
	on, ok := in.boolean()
	if !ok || in.given["diffWrap"] || in.given["sourceWrap"] {
		return false
	}
	f.Wrap, f.SourceWrap = on, nil
	return true
}

func writeDiffWrap(f *preferences.Form, in input) bool {
	on, ok := in.boolean()
	if !ok || in.given["wrap"] {
		return false
	}
	f.SourceWrap = preferences.SourceWrap(on, preferences.SourceWraps(f.Wrap, f.SourceWrap))
	f.Wrap = on
	return true
}

func writeSourceWrap(f *preferences.Form, in input) bool {
	on, ok := in.boolean()
	if !ok || in.given["wrap"] {
		return false
	}
	f.SourceWrap = preferences.SourceWrap(f.Wrap, on)
	return true
}
