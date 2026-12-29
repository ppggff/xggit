package history

import (
	"fmt"
	"iter"
	"time"
	"xggit/internal/cmdkernel"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
	"xggit/internal/historyview"
)

func DisplayTable(v *historyview.Values, display TableView, find FindResult, text func(string) string) bool {
	if v.ComparisonOpen && !v.LocateMode && find.Query() != "" {
		v.FilterCount = fmt.Sprintf(text("显示 %d / %d"), display.Layout.Len(), display.Unfiltered)
	}
	comparing := v.ComparisonView != ""
	layout := display.Layout
	if comparing {
		v.Reading.Rows = display.Key
		v.Lanes = layout.Lanes()
		if v.JobError == "" && v.Empty == "" && layout.Len() == 0 && find.Query() != "" && !v.LocateMode {
			v.Empty = text("无匹配")
		}
	}
	return comparing
}

// RowVersion separates row changes from cursor movement and find highlights.
// Relative dates advance at the original one-minute boundary.
type RowVersion struct {
	Rows, Repository, Page, Head, References, Branch, Palette, Locale string
	HashLength                                                        int
	Dark                                                              bool
	Now                                                               time.Time
}

func RowKey(timeline State, v RowVersion) string {
	query := timeline.Criteria()
	return cmdkernel.Key([]any{v.Rows, v.Repository, v.Page, v.Head, query.Kind, query.Text, query.Regexp, v.References, v.Branch, v.HashLength, v.Palette, v.Dark, v.Locale, v.Now.Format("2006-01-02 15:04")})
}

func (m *MatchCache) Rows(timeline State, layout Table, comparing bool, index func() *graph.CommitIndex) historyrow.Document {
	subject, author := m.Field(timeline, "subject"), m.Field(timeline, "author")
	var doc historyrow.Document
	if comparing {
		// Comparison filters can have their own order and row set.
		doc = layout.Document(subject, author)
	} else {
		// History installations and folds replace the entire graph.
		// Share only the immutable rows and index of this generation.
		doc = timeline.Document(index(), subject, author)
	}
	return doc
}

func SideLabels(doc historyrow.Document, sidesByCommit iter.Seq2[string, string], text func(string) string) []string {

	sides := make([]string, doc.Count())
	labels := map[string]string{"old": text("旧侧"), "new": text("新侧"), "common": text("共同")}
	for oid, side := range sidesByCommit {
		if i, ok := doc.Index(oid); ok {
			sides[i] = labels[side]
		}
	}
	return sides
}

func (controls Controls) Folding(v *historyview.Values, hidden string) {
	if v.ComparisonView == "" {
		if hidden != "" {
			v.HiddenOwner = hidden
			v.LoadControls = append([]historyview.Control{controls.Control(controls.Text("当前选择已折叠 · 展开定位"), "", "history.fold", MenuInput{Mode: "reveal", ProjectionToken: v.Projection}, false, false)}, v.LoadControls...)
		}
		v.TableMenu = []historyview.MenuItem{controls.Item(controls.Text("全部折叠（当前已加载区域）"), "history.fold", MenuInput{Mode: "collapse-all", ProjectionToken: v.Projection}, false, false), controls.Item(controls.Text("全部展开"), "history.fold", MenuInput{Mode: "expand-all", ProjectionToken: v.Projection}, false, false)}
	}
}
