package logs

import (
	"fmt"
	"math"

	"xggit/internal/cmdkernel"
	"xggit/internal/logui"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

// reading is where the list stands: what the component reports for this
// console, or else what the state asks for.
func (l *Engine) reading() logui.Reading {
	s := l.State
	if l.component != nil {
		if scene, v, ok := l.component.ConsoleReading(); ok && scene == l.scene && v.Version == s.version {
			return v
		}
	}
	return logui.Reading{Position: s.position, Anchor: s.anchor, Version: s.version}
}

// drawnText is the report about the text that is shown now.
func (l *Engine) drawnText() (logui.BodyReading, bool) {
	m := l.mounted
	if l.component == nil || m.identity == "" || m.section != l.State.section() || m.record != l.State.console.Detail.Key || m.version != l.State.bodyVersion {
		return logui.BodyReading{}, false
	}
	v, ok := l.component.BodyReading(m.identity)
	return v, ok && v.Identity == m.identity && v.Version == l.State.bodyVersion
}

func (l *Engine) textReading(section string) stdreader.ReadingState {
	v := l.State.reading(section)
	if seen, ok := l.drawnText(); ok && section == l.State.section() {
		return readingcontrol.Placed(v, seen.Reading)
	}
	return v
}

func (l *Engine) installTextReading(v logui.BodyReading) error {
	m, section := l.mounted, l.State.section()
	if v.Identity != m.identity || v.Version != l.State.bodyVersion || m.version != l.State.bodyVersion || m.section != section || m.record != l.State.console.Detail.Key {
		return fmt.Errorf("日志正文阅读实例已变化")
	}
	r := v.Reading
	if r.X < 0 || r.Y < 0 || r.AnchorLine < 0 || r.AnchorOffset < 0 || math.IsNaN(float64(r.X)) || math.IsInf(float64(r.X), 0) || math.IsNaN(r.Y) || math.IsInf(r.Y, 0) || math.IsNaN(r.AnchorOffset) || math.IsInf(r.AnchorOffset, 0) {
		return fmt.Errorf("无效日志阅读位置")
	}
	text := l.record.texts[section]
	if text == nil {
		return fmt.Errorf("日志正文未安装")
	}
	for _, s := range r.Selections {
		if s.Anchor < 0 || s.Head < 0 || s.Anchor > text.Len() || s.Head > text.Len() {
			return fmt.Errorf("无效日志文本选区")
		}
	}
	l.State = l.State.withReading(section, readingcontrol.Placed(l.State.reading(section), r))
	return nil
}

// CaptureText keeps the position of the text before something replaces it.
func (l *Engine) CaptureText() error {
	if v, ok := l.drawnText(); ok {
		return l.installTextReading(v)
	}
	return nil
}

// DrawnText is the text that the component shows now.
func (l *Engine) DrawnText() (logui.BodyReading, bool) { return l.drawnText() }

// Text is the shown section of the opened record, as a text to read.
type Text struct {
	Text     *readingcontrol.Text
	Reading  stdreader.ReadingState
	Source   string // record and section
	Identity string // changes when the text does
}

// HasText reports whether the shown section has been drawn or read before.
func (l *Engine) HasText() bool { return l.record.texts[l.State.section()] != nil }

// Text prepares that section. A record without output has an empty text.
func (l *Engine) Text(run string) (Text, error) {
	if !l.State.Open() || !l.State.DetailOpen() || !l.record.loaded {
		return Text{}, fmt.Errorf("请先打开日志正文")
	}
	section, text := l.State.section(), l.text()
	v := Text{Text: text, Reading: l.textReading(section), Source: l.State.console.Detail.Key + "/" + savedSections[section]}
	v.Identity = cmdkernel.Key([]any{run, "diagnostic", v.Source, l.State.console.Detail.Epoch, fmt.Sprintf("%p", text)})
	return v, nil
}

func (l *Engine) text() *readingcontrol.Text {
	section := l.State.section()
	if text := l.record.texts[section]; text != nil {
		return text
	}
	if l.record.texts == nil {
		l.record.texts = map[string]*readingcontrol.Text{}
	}
	text := readingcontrol.NewText(sectionText(l.record.entry, section))
	l.record.texts[section] = text
	return text
}
