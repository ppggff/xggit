package connections

import (
	"xggit/internal/preferences"
)

// SettingsInstall binds the submitted form to the owning application's live
// settings and reading surfaces. A program probe may finish asynchronously.
type SettingsInstall struct {
	Current        func() preferences.Values
	Write          func(preferences.Values) (Written, error)
	Form           func() SettingsForm
	PrepareReading func()
	Close          func(SettingsForm)
	Settled        func()
}

// SubmittedSettings retains the submitted edits but merges them into the
// latest preferences only after the executable has been resolved.
func SubmittedSettings(form preferences.Form, host SettingsInstall) Change {
	return Change{Kind: "settings.applied", Closes: true, Save: func(executable string) (Written, error) {
		candidate := host.Current().With(form)
		candidate.GitExecutable = executable
		written, err := host.Write(candidate)
		if err != nil {
			return Written{}, err
		}
		install, closed := written.Install, host.Form().Closed()
		written.Install = func() {
			host.PrepareReading()
			install()
			host.Close(closed)
		}
		written.Settled = host.Settled
		return written, nil
	}}
}
