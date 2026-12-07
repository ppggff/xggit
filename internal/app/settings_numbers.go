package app

import (
	"math"
	"strconv"
	"strings"
	"xggit/internal/viewstate"
)

func settingsNumberValue(text string, lo, hi float64) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	return v, err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func settingsNumberDefault(value, lo, hi float64) viewstate.NumberInput {
	text := strconv.FormatFloat(value, 'f', 0, 64) // Existing integral-step display.
	_, valid := settingsNumberValue(text, lo, hi)
	return viewstate.NumberInput{NumberDraft: viewstate.NumberDraft{Draft: text, Valid: valid, Initialized: true}}
}

// Called by explicit opening preparation or snapshot installation, never by
// painting. Saved drafts and component reading values are copied independently.
func (a *App) prepareSettingsNumbers(d readingPrefs, saved map[string]*viewstate.NumberInput, restoring bool) map[string]*viewstate.NumberInput {
	numbers := cloneNumberDrafts(saved)
	if numbers == nil {
		numbers = map[string]*viewstate.NumberInput{}
	}
	for _, name := range []string{"fontSize", "tabWidth", "hashLength", "graphLaneSpacing", "logFiles"} {
		key, value, lo, hi, _ := a.settingsNumberSpec(name, d)
		n := numbers[key]
		if n == nil {
			n = &viewstate.NumberInput{}
			numbers[key] = n
		}
		if !n.Initialized {
			n.NumberDraft = settingsNumberDefault(value, lo, hi).NumberDraft
		}
		_, n.Valid = settingsNumberValue(n.Draft, lo, hi)
	}
	if restoring {
		for _, n := range numbers {
			if n != nil {
				n.RestoreNext = true
			}
		}
	}
	return numbers
}

// Component feedback may consume only scalar native reading state. It cannot
// publish a draft, apply settings, create a command root or request restoration.
func (a *App) installSettingsNumberReading(key string, session uint64, reading viewstate.InputReading) {
	if a.closing || !a.settings || a.settingsSession != session {
		return
	}
	n := a.numberDrafts[key]
	if n == nil {
		return
	}
	n.Anchor, n.Caret = min(max(0, reading.Anchor), len(n.Draft)), min(max(0, reading.Caret), len(n.Draft))
	n.Focused, n.RestoreNext = reading.Focused, false
}
