package settings

import (
	"fmt"
	"maps"
	"slices"

	"xggit/internal/feature"
	"xggit/internal/preferences"
	"xggit/internal/settingsui"
	"xggit/internal/typeface"
)

// Engine keeps the settings window.
type Engine struct {
	State State
}

// Fields are what settings.edit can write and the window shows.
var Fields = slices.Concat([]string{"automationEnabled", "cliUsageRecording", "cliFeedback", "autoUpdateChecks", "autoUpdateCheckIntervalHours", "font", "fontSize", "tabWidth", "hashLength", "graphLaneSpacing", "historyBatch", "autoHistoryLimit", "diffContext", "diffMarkerPosition", "columns", "diffWrap", "sourceWrap", "blameWrap", "searchContextWrap", "markdownCodeWrap", "commandOutputWrap", "showWhitespace", "theme", "language", "hoverModifier", "avatarSource", "avatarDirectory", "avatarShape", "activityMotion", "toolbarSlots", "gitExecutable", "recordOperations", "logLevel", "logSave", "logCaptureGit", "logFileMiB", "logFiles", "logDays", "logOutputKiB"}, hoverFields(), typeface.Fields())

// editable also has the field that wrapped diffs and source text together. Older
// callers still use it.
var editable = append(slices.Clone(Fields), "wrap")

func hoverFields() []string {
	var fields []string
	for _, option := range preferences.ListHovers {
		fields = append(fields, option.Field)
	}
	return fields
}

// Report is the form in ui.state.
type Report struct {
	Typefaces     typeface.Set `json:"typefaces,omitempty"`
	Category      string       `json:"category"`
	Token         string       `json:"token"`
	Key           string       `json:"key"`
	Fields        []string     `json:"fields"`
	SearchQuery   string       `json:"searchQuery,omitempty"`
	RevealedField string       `json:"revealedField,omitempty"`
}

func (c *Engine) Report(h Host) Report {
	at := c.State.placed()
	return Report{
		Category: c.State.Category(), Token: c.Token(h), Key: c.State.Key(h.Text), Fields: slices.Clone(Fields),
		SearchQuery: at.query, RevealedField: at.field, Typefaces: maps.Clone(c.State.form.Typefaces),
	}
}

// Token identifies the form and the place in it that a caller has seen.
func (c *Engine) Token(h Host) string {
	return fmt.Sprintf("settings:%s:%d:%s:%s:%d", h.Run(), c.State.session, c.State.Category(), c.State.Key(h.Text), c.State.placed().revision)
}

// Restore shows the window as it was saved. A form that is open, or that another
// window returns to, gets what the version that saved it did not have. The
// number fields then put the cursor back once.
func (c *Engine) Restore(h Host, v SavedSettings, returns bool) {
	s := Restore(v)
	s.session, s.place = c.State.session, c.State.place
	s.reading.Version = h.Reading(c.State.reading).Version + 1
	if v.Settings || returns {
		s.form = s.form.Completed(h.Store().Values())
	}
	if v.Settings || v.Numbers != nil {
		s = s.typed(h.Text)
		for key, n := range s.numbers {
			n.RestoreNext = true
			s.numbers[key] = n
		}
	}
	c.State = s
}

// Saved is the window for the workspace file.
func (c *Engine) Saved(h Host) SavedSettings {
	s := c.State
	s.reading = h.Reading(s.reading)
	return s.Save()
}

// Ready is the form when all of it can be saved.
func (c *Engine) Ready(h Host) (preferences.Form, error) {
	s := c.State
	if _, ok := parseLimit(s.limit, h.Text); !ok {
		return preferences.Form{}, fmt.Errorf("提交上限格式无效")
	}
	if !s.form.Avatars().DirectoryValid() {
		return preferences.Form{}, fmt.Errorf("请填写头像文件夹的绝对路径")
	}
	for _, number := range s.numbers {
		if number.Initialized && !number.Valid {
			return preferences.Form{}, fmt.Errorf("请完成数字输入，并保持在允许范围内")
		}
	}
	return s.Form(), nil
}

// Scrolled keeps how far the window has been scrolled.
func (c *Engine) Scrolled(x, y float32) { c.State.reading.X, c.State.reading.Y = x, y }

// Read keeps the cursor and the selection of the number fields. It changes
// nothing that was typed.
func (c *Engine) Read(h Host, session uint64, fields []settingsui.NumberReading) {
	if h.Closing() || !c.State.open || c.State.session != session {
		return
	}
	s := c.State.numbered()
	for _, field := range fields {
		n, ok := s.numbers[field.Key]
		if !ok {
			continue
		}
		n.Anchor, n.Caret = min(max(0, field.Reading.Anchor), len(n.Draft)), min(max(0, field.Reading.Caret), len(n.Draft))
		n.Focused, n.RestoreNext = field.Reading.Focused, false
		s.numbers[field.Key] = n
	}
	c.State = s
}

func panel(s State, key string) feature.PanelSummary {
	return feature.PanelSummary{Panel: "settings", Visible: s.open, Key: key, SettingsSession: s.session}
}
