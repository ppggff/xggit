package body

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/readingcontrol"
)

// ReaderInput captures the reader's mount and its bounded edit. Its wire
// fields remain in public order, including an explicit empty line last.
type ReaderInput struct {
	cmdexec.Empty
	LineSet         bool    `json:"-"`
	Folds           string  `json:"folds,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Source          string  `json:"source,omitempty"`
	Scope           string  `json:"scope,omitempty"`
	CaseSensitive   *bool   `json:"caseSensitive,omitempty"`
	WholeWord       *bool   `json:"wholeWord,omitempty"`
	InSelection     *bool   `json:"inSelection,omitempty"`
	Line            string  `json:"line,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Query           *string `json:"query,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
}

func (v ReaderInput) SendEmptyLine() bool { return v.LineSet && v.Line == "" }

// ReaderEvent is the finite event from the mounted component. Its scene,
// document, projection and mount must be checked before interpretation.
type ReaderEvent struct {
	Scene, Token, DocumentID, Target, Mode, Query, Line, Direction, Source string
	HasQuery, HasLine, Enabled                                             bool
	Option, Key, Region, Edge, Folds                                       string
}
type EventKind uint8

const (
	ReadText EventKind = iota
	UseControl
	CommentRange
	CopySection
	ExpandSection
)

type EventPlan struct {
	Kind             EventKind
	First, Last      int
	CopyKind, Target string
}

func (action ReaderEvent) Interpret(document, kind string, hasDiff bool) (EventPlan, error) {
	if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" {
		return EventPlan{}, fmt.Errorf("未知文件正文事件来源")
	}
	switch action.Mode {
	case "control":
		return EventPlan{Kind: UseControl}, nil
	case "comment.new":
		start, err := strconv.Atoi(action.Line)
		if err != nil {
			return EventPlan{}, err
		}
		end, err := strconv.Atoi(action.Direction)
		if err != nil {
			return EventPlan{}, err
		}
		return EventPlan{Kind: CommentRange, First: start, Last: end}, nil
	case "copy.hunk":
		if kind != "diff" || (action.Target != "header" && action.Target != "section") {
			return EventPlan{}, fmt.Errorf("未知段落复制目标")
		}
		return EventPlan{Kind: CopySection, CopyKind: "hunk-" + action.Target, Target: cmdkernel.Key([]string{document, action.Key})}, nil
	case "diff.expand":
		if !hasDiff || kind != "diff" {
			return EventPlan{}, fmt.Errorf("缺少原 Diff 展开合同")
		}
		return EventPlan{Kind: ExpandSection}, nil
	default:
		return EventPlan{Kind: ReadText}, nil
	}
}

// Edit applies only the fields that were present in the native action. An
// explicit empty line is different from a missing line editor.
func (action ReaderEvent) Edit(args ReaderInput) (ReaderInput, error) {
	args.Mode, args.Direction = action.Mode, action.Direction
	if action.HasQuery {
		args.Query = cmdexec.Text(action.Query)
	}
	if action.HasLine {
		args.Line = action.Line
		args.LineSet = true
	}
	switch action.Option {
	case "":
	case "caseSensitive":
		args.CaseSensitive = cmdexec.Bool(action.Enabled)
	case "wholeWord":
		args.WholeWord = cmdexec.Bool(action.Enabled)
	case "regexp":
		args.Regexp = cmdexec.Bool(action.Enabled)
	case "inSelection":
		args.InSelection = cmdexec.Bool(action.Enabled)
	default:
		return ReaderInput{}, fmt.Errorf("未知文件查找选项")
	}

	return args, nil
}

func RecognizedField(v *filebodyview.Values, k string) bool {
	return k != "" && (k == v.SourceFindKey || k == v.SourceGoToKey || k == v.OldFindKey || k == v.OldGoToKey || k == v.NewFindKey || k == v.NewGoToKey)
}

func FoldsChanged(source bool, kind string, model filebodyview.Snapshot, folds [][2]int) bool {
	return source && kind == "source" && !reflect.DeepEqual(folds, model.Reading().Code.Folds)
}

func (args ReaderInput) FoldEdit(folds [][2]int) ReaderInput {
	if folds == nil {
		folds = [][2]int{}
	}
	data, _ := json.Marshal(folds)
	args.Mode, args.Folds = "folds.set", string(data)
	return args
}

// CommentReading resolves a displayed file number to the compact patch
// position of the requested side. An absent line cannot move the reader.
func (s State) CommentReading(side string, number int, options filereading.DiffOptions) (filebodyview.Reading, bool) {
	if s.model == nil {
		return filebodyview.Reading{}, false
	}
	for i, n := range filebodyview.CommentLines(s.model.Document(), side == "old") {
		if n == number {
			after, err := s.model.PlanReader(side, readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(i + 1), HasLine: true}, s.Reading(), options)
			return after, err == nil
		}
	}
	return filebodyview.Reading{}, false
}

// Feedback holds only the semantic fields of a native body report.
// A stale mount may drop passive scrolling, but not a pending edit.
type Feedback struct {
	Actions, Comments int
	SplitPercent      float32
	Delivery          uint64
}

func (v Feedback) Passive(values *filebodyview.Values, model filebodyview.Snapshot, folds [][2]int) bool {
	return v.Actions == 0 && v.Comments == 0 && v.SplitPercent == 0 && !FoldsChanged(values.TextAvailable, values.Kind, model, folds)
}
func (v Feedback) Acknowledges(sent, live uint64) bool {
	return v.Delivery != 0 && v.Delivery == sent && v.Delivery == live
}
func (v Feedback) SplitValue(values *filebodyview.Values, layout int) (string, error) {
	if v.SplitPercent == 0 {
		return "", nil
	}
	if values.Disabled || values.Kind != "diff" || layout != 0 {
		return "", fmt.Errorf("Diff 分隔线来源已变化")
	}
	return strconv.FormatFloat(float64(v.SplitPercent), 'f', -1, 32), nil
}
func OverlayRegion(key string, registered, disabled bool) (string, error) {
	if !registered && !disabled {
		return "", fmt.Errorf("未知文件阅读面板")
	}
	if key == "source" {
		return "code", nil
	}
	return "diff", nil
}
