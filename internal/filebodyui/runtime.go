// Package filebodyui owns native file readers. It accepts detached values and
// reports finite reading intentions; no Core owner or executor is accepted.
package filebodyui

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"slices"
	"xggit/internal/collaborationui"
	"xggit/internal/filebodyview"
)

type ReaderAction struct {
	Scene, Token, DocumentID, Target, Mode, Query, Line, Direction, Source string
	HasQuery, HasLine, Enabled                                             bool
	Option, Key, Region, Edge, Folds                                       string
}
type Input struct {
	Key     string
	Element ui.Element
}
type CommentReport struct {
	Scene   string
	Actions []collaborationui.Action
}
type Report struct {
	Kind                       string
	MarkVisibility             []filebodyview.MarkStatus
	Comments                   []CommentReport
	Inputs, Overlays           []Input
	ToolbarSlot, ContentSlot   ui.Element
	ReaderFocusConsumed        uint64
	Scene, DocumentID, Token   string
	Mount                      uint64
	ReadingVersion             uint64
	DeliveryConsumed           uint64
	Reading                    filebodyview.Reading
	ImageX, ImageY, FittedZoom float32
	DiffSplitPercent           float32
	Actions                    []ReaderAction
	Focused                    bool
	Error                      string
}
type preparedBody struct {
	image  *ui.Bitmap
	id     string
	source *editor.Buffer
	patch  *stdreader.PreparedPatch
	eof    []filebodyview.EOFMarker
}
type native struct {
	prepared                *preparedBody
	markVisibility          []filebodyview.MarkStatus
	mountID                 uint64
	commentHeights          map[string]float32
	commentInput            collaborationui.InputRuntime
	commentActions          []CommentReport
	scene, document, kind   string
	frame                   filebodyview.Snapshot
	code                    *stdreader.State
	diff                    *stdreader.DiffState
	readingVersion          uint64
	deliveryConsumed        uint64
	diffPaintedVersion      uint64
	diffPaintedOptions      filebodyview.Options
	stagedExpansionVersion  uint64
	diffPaintedDocument     string
	actions                 []ReaderAction
	inputs, overlays        []Input
	readerFocusConsumed     uint64
	focusWithin             bool
	viewport                ui.Handle
	diffViewportScale       float32
	motionPending           bool
	motionReady             bool
	forceRestore            bool
	bitmap                  *ui.Bitmap
	imageScroll             ui.ScrollState
	imageWidth, imageHeight float32
}
type Runtime struct {
	recent    [2]*preparedBody
	readers   map[string]*native
	nextMount uint64
}

func (r *Runtime) reader(scene string) *native {
	if n := r.readers[scene]; n != nil {
		return n
	}
	r.nextMount++
	n := &native{mountID: r.nextMount}
	r.readers[scene] = n
	return n
}

// The two most recently mounted documents cover an A/B tab switch. Retain
// parsed material only; widget keys, gestures and handles stay scene-local.
func (r *Runtime) mountedReader(frame filebodyview.Snapshot) *native {
	v := frame.Values()
	n := r.reader(v.Scene)
	if n.prepared != nil && n.prepared.id == v.DocumentID {
		return n
	}
	if r.recent[0] == nil || r.recent[0].id != v.DocumentID {
		next := r.recent[1]
		if next == nil || next.id != v.DocumentID {
			next = &preparedBody{id: v.DocumentID}
		}
		r.recent[1], r.recent[0] = r.recent[0], next
	}
	n.prepared = r.recent[0]
	return n
}

func New() *Runtime { return &Runtime{readers: map[string]*native{}} }
func (r *Runtime) ReleaseScenes(live []string) {
	if len(live) == 0 {
		r.recent = [2]*preparedBody{}
	}
	for key := range r.readers {
		found := false
		for _, scene := range live {
			if scene == key {
				found = true
				break
			}
		}
		if !found {
			delete(r.readers, key)
		}
	}
}
func (n *native) failureReport(frame filebodyview.Snapshot, message string) Report {
	v := frame.Values()
	return Report{Mount: n.mountID, Token: v.Token, Scene: v.Scene, DocumentID: v.DocumentID, ReadingVersion: v.ReadingVersion, Reading: frame.Reading(), Error: message}
}

func (n *native) mount(frame filebodyview.Snapshot) string {
	frame = frame.RetainReaderPresentation(n.frame)
	values, options, document := frame.Values(), frame.Options(), frame.Document()
	if values.Scene == "" || values.DocumentID == "" {
		return "文件正文缺少阅读目标身份"
	}
	fresh := n.document != values.DocumentID || n.scene != values.Scene
	if !fresh && n.stagedExpansionVersion != 0 && (n.stagedExpansionVersion != values.ReadingVersion || n.forceRestore || values.Kind != "diff") {
		n.document = ""
		return n.mount(frame)
	}
	if fresh {
		n.commentInput.Clear()
		n.code, n.diff = nil, nil
		n.stagedExpansionVersion = 0
		n.deliveryConsumed = 0
		n.viewport = ui.Handle{}
		n.bitmap = nil
		surface := frame.Surface()
		n.imageScroll = ui.ScrollState{X: surface.ImageX, Y: surface.ImageY}
		data := document.Values()
		ready := n.prepared
		if ready == nil || ready.id != values.DocumentID {
			ready = &preparedBody{id: values.DocumentID}
			n.prepared = ready
		}
		if surface.ImageData != "" {
			if ready.image == nil {
				bitmap, err := ui.DecodeBitmap([]byte(surface.ImageData))
				if err != nil {
					return "文件图片缺少有效像素合同"
				}
				ready.image = bitmap
			}
			n.bitmap = ready.image
		}
		if values.TextAvailable {
			if ready.source == nil {
				ready.source = editor.NewBuffer(data.Source)
				ready.source.SetLanguage(editor.LanguageFor(data.SourcePath))
			}
			n.code = &stdreader.State{State: editor.State{Buffer: ready.source, ReadOnly: true, NoScrollPastEnd: true}}
		}
		if data.HasPatch {
			if ready.patch == nil {
				patch, _ := document.Patch()
				template, err := stdreader.PreparePatch(patch, data.FullPatch, document.Headers(), data.OldLanguagePath, data.NewLanguagePath)
				if err != nil {
					return err.Error()
				}
				ready.patch, ready.eof = template, filebodyview.Markers(patch)
			}
			n.diff = ready.patch.Mount()
			for _, marker := range ready.eof {
				side := editor.DiffNew
				if marker.Old {
					side = editor.DiffOld
				}
				n.diff.Annotations = append(n.diff.Annotations, editor.DiffAnnotation{Side: side, Line: marker.Line, Key: filebodyview.EOFText})
			}
		}
		n.scene, n.document = values.Scene, values.DocumentID
	}
	if !fresh && !n.forceRestore && n.readingVersion != values.ReadingVersion && !n.installExpansionGeometry(frame) {
		// A native geometry mismatch cannot roll back the successful business
		// effect. Rebuild the private reader to drop its unconsumed SDK anchor.
		n.document = ""
		return n.mount(frame)
	}
	wasFrozen, frozen := n.frame.Surface().Loading, frame.Surface().Loading
	if n.diff != nil && (fresh || n.forceRestore || !frozen && (values.Disabled || wasFrozen) || n.kind != values.Kind || n.frame.Options().Layout != options.Layout || n.frame.Options().DiffSplitPercent != options.DiffSplitPercent) {
		n.diff.SetSplitWidthPercent(options.DiffSplitPercent)
	}
	n.frame, n.kind = frame, values.Kind
	if fresh || n.forceRestore || n.readingVersion != values.ReadingVersion {
		surface := frame.Surface()
		n.imageScroll.X, n.imageScroll.Y = surface.ImageX, surface.ImageY
		n.imageWidth, n.imageHeight = 0, 0
		reveal := values.Delivery.Kind == "reveal" && values.Delivery.Version == values.ReadingVersion && !n.forceRestore
		n.forceRestore = false
		reading := frame.Reading()
		if n.code != nil {
			n.code.RestoreReading(reading.Code)
		}
		if n.diff != nil {
			n.diff.RestoreReading(reading.Diff)
		}
		n.readingVersion = values.ReadingVersion
		n.motionPending = reveal
		n.motionReady = false
		if n.code != nil && values.Kind == "source" && reveal {
			n.code.SetSelections(reading.Code.Selections...)
		}
	}
	font := ui.Font{Family: options.FontFamily, Size: options.FontSize}
	theme := options.Theme
	if n.code != nil {
		n.code.Label = options.CodeLabel
		n.code.Theme = &theme
		n.code.Font = font
		n.code.TabSize = options.TabSize
		n.code.SoftWrap = options.SourceWrap
		n.code.Whitespace = editor.WhitespaceNone
		if options.ShowWhitespace {
			n.code.Whitespace = editor.WhitespaceAll
		}
	}
	if n.diff != nil {
		n.diff.FixedIndicators = !options.NativeDiffMarkers
		n.diff.Indicators = editor.DiffClassic
		n.diff.Theme = &theme
		n.diff.Font = font
		n.diff.TabSize = options.TabSize
		n.diff.Wrap = options.Wrap
		n.diff.Layout = editor.DiffLayout(options.Layout)
		n.diff.ContextLines = options.ContextLines
		n.diff.ExpansionLines = options.ExpansionLines
		n.diff.DynamicHunks = options.DynamicHunks

		for i := range n.diff.Annotations {
			n.diff.Annotations[i].Height = max(float32(20), options.FontSize*1.5)
		}
		n.diff.RenderAnnotation = func(c *ui.Context, annotation editor.DiffAnnotation) {
			ui.Row(c).Fill().AlignItems(ui.Center).Children(func() {
				ui.Text(c, filebodyview.EOFText).Font(options.FontFamily).FontSize(max(float32(10), options.FontSize-1)).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Tooltip(filebodyview.EOFText)
			})
		}
	}
	return ""
}
func (n *native) reading() filebodyview.Reading {
	reading := filebodyview.Reading{}
	if n.code != nil {
		reading.Code = n.code.SnapshotReading()
	}
	if n.diff != nil {
		reading.Diff = n.diff.SnapshotReading()
	}
	return reading
}
func (r *Runtime) Reading(scene string) (Report, bool) {
	n := r.readers[scene]
	if n == nil {
		return Report{}, false
	}
	var fitted float32
	if n.bitmap != nil && n.kind == "preview" && n.frame.Surface().ImageFit {
		fitted = n.imageWidth / 600
	}
	return Report{FittedZoom: fitted, Kind: n.kind, MarkVisibility: slices.Clone(n.markVisibility), Mount: n.mountID, Token: n.frame.Values().Token, Scene: n.scene, DocumentID: n.document, ReadingVersion: n.readingVersion, DeliveryConsumed: n.deliveryConsumed, Reading: n.reading(), ImageX: n.imageScroll.X, ImageY: n.imageScroll.Y, Focused: n.kind == "source" && n.code != nil && n.code.Focused() || n.kind == "diff" && n.diff != nil && n.diff.Focused()}, true
}
func (r *Runtime) Focus(scene string) bool {
	n := r.readers[scene]
	if n == nil {
		return false
	}
	if n.kind == "source" && n.code != nil {
		n.code.RequestFocus()
		return true
	}
	if n.kind == "diff" && n.diff != nil {
		n.diff.RequestFocus()
		return true
	}
	return false
}
func (r *Runtime) Focused(scene string) bool {
	report, ok := r.Reading(scene)
	return ok && report.Focused
}
func (r *Runtime) FocusWithin(scene string) bool {
	n := r.readers[scene]
	return n != nil && n.focusWithin
}

// Reject drops a provisional native gesture. Only the last accepted projection
// is installed on the next frame; its old reveal request is not replayed.
func (r *Runtime) Reject(scene string) {
	if n := r.readers[scene]; n != nil {
		n.forceRestore = true
		n.actions = nil
	}
}
