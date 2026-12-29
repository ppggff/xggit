package palette

import (
	"fmt"
	"math"

	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

// BodyBinding resolves a reader epoch without copying a complete editable draft.
func BodyBinding(scope string, p State, b Book) (string, uint64, error) {
	if scope != "definition" {
		return "", p.ReadingVersion(), nil
	}
	id := b.Editing()
	d := b.drafts[id]
	if d == nil {
		return "", 0, fmt.Errorf("定义正文未安装")
	}
	return id, d.ReaderEpoch(), nil
}

// PlacedReading accepts only native placement in an already verified mount.
// Commands retain ownership of search, folds and navigation.
func PlacedReading(current, observed stdreader.ReadingState, text string) (stdreader.ReadingState, error) {
	if err := ValidateSourceReading(current, observed, text); err != nil {
		return current, err
	}
	return readingcontrol.Placed(current, observed), nil
}
func ValidScroll(value commandview.Reading, version uint64) bool {
	return value.Version == version && value.X >= 0 && value.Y >= 0 && !math.IsNaN(float64(value.X)) && !math.IsNaN(float64(value.Y)) && !math.IsInf(float64(value.X), 0) && !math.IsInf(float64(value.Y), 0)
}

func (s State) CaptureScroll(scene string, expected func() string, form commandview.Reading) State {
	if s.Open() && scene == expected() && ValidScroll(form, s.ReadingVersion()) {
		s = s.WithScroll(form)
	}
	return s
}
func (l Library) CaptureScroll(scene string, expected func() string, list, details commandview.Reading) Library {
	if !l.Open() || scene != expected() {
		return l
	}
	if ValidScroll(list, l.ListVersion()) {
		l = l.WithList(list)
	}
	if ValidScroll(details, l.DetailsVersion()) {
		l = l.WithDetails(details)
	}
	return l
}

// MatchesBody accepts an observation of the same text, reading epoch and
// editor lifetime. Text edits have a separate guarded command path.
func MatchesBody(reading commandui.BodyReading, lifetime, identity string, version uint64, text *readingcontrol.Text) bool {
	return reading.Lifetime == lifetime && reading.Identity == identity && reading.ReadingVersion == version && reading.Text == text.String()
}

// MatchesEdit deliberately permits the candidate to differ from the
// original text. It must still come from this exact editor and reading.
func MatchesEdit(original *commandview.Body, body commandui.BodyReading) bool {
	return body.Identity == original.Identity && body.Lifetime == original.Lifetime && body.ReadingVersion == original.ReadingVersion
}

// EditOutcome binds acceptance or rejection to the exact candidate the
// native editor submitted and the draft after the formal command.
func EditOutcome(body commandui.BodyReading, current *Draft, out commandview.SourceOutcome) commandview.SourceOutcome {
	out.Lifetime = body.Lifetime
	out.BeforeIdentity = body.Identity
	out.Candidate = body.Text
	out.InputVersion = body.InputVersion
	out.ReadingVersion = current.ReaderEpoch()
	out.ResetSerial = current.RejectSerial()
	return out
}
