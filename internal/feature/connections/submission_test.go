package connections

import (
	"errors"
	"slices"
	"testing"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"
)

func TestSettingsInstallWaitsForSuccessfulPersistence(t *testing.T) {
	current := preferences.Defaults()
	form := current.Form()
	form.Font = "submitted"
	var order []string
	var saved preferences.Values
	fail := true
	saveErr := errors.New("write")
	window := SettingsForm{Session: 8, Key: "submitted", Open: true}
	host := SettingsInstall{
		Current:        func() preferences.Values { return current },
		Form:           func() SettingsForm { return window },
		PrepareReading: func() { order = append(order, "prepare") },
		Write: func(v preferences.Values) (Written, error) {
			if fail {
				return Written{}, saveErr
			}
			saved = v
			return Written{Key: "saved", Install: func() { order = append(order, "install") }}, nil
		},
		Close: func(v SettingsForm) {
			if v.Open || v.Session != 9 || v.Key != "submitted" {
				t.Fatal(v)
			}
			order = append(order, "close")
		},
		Settled: func() { order = append(order, "settle") },
	}
	change := SubmittedSettings(form, host)
	if !change.Closes || change.Kind != "settings.applied" {
		t.Fatal(change.Kind)
	}
	if w, err := change.Save("git"); err != saveErr || w.Install != nil || w.Settled != nil || order != nil {
		t.Fatal("write failure crossed installation", err)
	}
	fail = false
	current.ToolbarUsage = map[string]titlebar.Use{"commands.open": {Count: 5}}
	w, err := change.Save("verified")
	if err != nil || w.Key != "saved" || saved.Font != "submitted" || saved.GitExecutable != "verified" || saved.ToolbarUsage["commands.open"].Count != 5 || order != nil {
		t.Fatal("candidate was stale", err)
	}
	window.Session++
	w.Install()
	w.Settled()
	if !slices.Equal(order, []string{"prepare", "install", "close", "settle"}) {
		t.Fatal(order)
	}
}
