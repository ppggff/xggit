package filebodyview

import "xggit/internal/stdreader"

import "github.com/egoist/mygo/ui/editor"
import "github.com/egoist/mygo/ui"
import "xggit/internal/collaborationview"
import "slices"

type Delivery struct {
	Kind                 string
	FromVersion, Version uint64
	Region               int
	Direction, Edge      string
}
type Values struct {
	Delivery                                                                     Delivery
	Scene, Token, DocumentID, Kind                                               string
	SourceFindKey, SourceGoToKey, OldFindKey, OldGoToKey, NewFindKey, NewGoToKey string
	ReaderFocusTarget, ReaderFocusKind                                           string
	ReaderFocusSerial                                                            uint64
	Disabled                                                                     bool
	ReadingVersion                                                               uint64
	TextAvailable                                                                bool
}
type ReaderLabels struct{ FindText, GoToText, CloseFind, CloseGoTo, CaseSensitive, WholeWord, Regexp, InSelection, Previous, Next string }
type DiffLabels struct{ Up, Down, AllAbove, AllBelow, All, Omitted, CommentSelection string }
type Options struct {
	DiffSplitPercent                               float32
	CodeLabel                                      string
	DiffLabels                                     DiffLabels
	ReaderLabels                                   ReaderLabels
	UpIcon, DownIcon, CloseIcon                    *ui.SVG
	FontFamily                                     string
	FontSize                                       float32
	TabSize, Layout, ContextLines, ExpansionLines  int
	Wrap, SourceWrap, ShowWhitespace, DynamicHunks bool
	NativeDiffMarkers                              bool
	Theme                                          editor.Theme
}
type Reading struct {
	Code stdreader.ReadingState
	Diff stdreader.DiffReadingState
}
type Review struct {
	Side  string
	Line  int
	Key   string
	Model collaborationview.Model
}
type MarkStatus struct {
	Number     uint64
	Visibility string
}

type Mark struct {
	Number            uint64
	Side              string
	Start, End, Layer int
	Region            bool
}
type Snapshot struct {
	reviews  []Review
	marks    []Mark
	values   Values
	options  Options
	reading  Reading
	document Document
	surface  Surface
}

func cloneCodeReading(reading stdreader.ReadingState) stdreader.ReadingState {
	reading.Selections = append([]editor.Selection(nil), reading.Selections...)
	reading.FindScope = append([]editor.Selection(nil), reading.FindScope...)
	reading.Folds = append([][2]int(nil), reading.Folds...)
	if reading.GoToOrigin != nil {
		origin := *reading.GoToOrigin
		reading.GoToOrigin = &origin
	}
	return reading
}
func cloneReading(reading Reading) Reading {
	reading.Code = cloneCodeReading(reading.Code)
	for i := range reading.Diff.Sides {
		reading.Diff.Sides[i] = cloneCodeReading(reading.Diff.Sides[i])
	}
	reading.Diff.Revealed = append([][2]int(nil), reading.Diff.Revealed...)
	return reading
}
func New(values Values, options Options, reading Reading, document Document) Snapshot {
	return Snapshot{values: values, options: options, reading: cloneReading(reading), document: document}
}
func (s Snapshot) Values() Values     { return s.values }
func (s Snapshot) Options() Options   { return s.options }
func (s Snapshot) Reading() Reading   { return cloneReading(s.reading) }
func (s Snapshot) Document() Document { return s.document }

func (s Snapshot) WithReviews(v []Review) Snapshot {
	s.reviews = make([]Review, len(v))
	for i, r := range v {
		s.reviews[i] = r
		s.reviews[i].Model = collaborationview.Clone(r.Model)
	}
	return s
}
func (s Snapshot) Reviews() []Review {
	v := make([]Review, len(s.reviews))
	for i, r := range s.reviews {
		v[i] = r
		v[i].Model = collaborationview.Clone(r.Model)
	}
	return v
}

func (s Snapshot) WithMarks(marks []Mark) Snapshot {
	s.marks = slices.Clone(marks)
	return s
}

func (s Snapshot) Marks() []Mark { return slices.Clone(s.marks) }
