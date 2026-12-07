package historyview

import "testing"

func TestHistorySnapshotDetachesRowsMenusAndColumnLayout(t *testing.T) {
	values := Values{Selected: []string{"one"}, Reading: Reading{Columns: ColumnLayout{Order: []string{"subject"}, Widths: []ColumnWidth{{ID: "subject", Width: 200}}}}, Conditions: []Condition{{Menu: []MenuItem{{Children: []MenuItem{{Key: "condition"}}}}}}}
	rows := []Row{{OID: "one", Edges: []Edge{{From: 1}}, Badges: []Badge{{Menu: []MenuItem{{Key: "badge"}}}}, Menu: []MenuItem{{Key: "row"}}, SubjectMatches: []TextRange{{Start: 0, End: 1}}}}
	labels := map[string]string{"hello": "original"}
	snapshot := New(values, rows, Style{}, nil, labels)
	values.Selected[0] = "changed"
	rows[0].Edges[0].From = 9
	labels["hello"] = "changed"
	one := snapshot.Row(0)
	one.Badges[0].Menu[0].Key = "changed"
	one.SubjectMatches[0].Start = 9
	meta := snapshot.Values()
	meta.Conditions[0].Menu[0].Children[0].Key = "changed"
	meta.Reading.Columns.Widths[0].Width = 999
	meta.Reading.Columns.Order[0] = "changed"
	got, row := snapshot.Values(), snapshot.Row(0)
	if snapshot.OID(0) != "one" || snapshot.Count() != 1 || got.Selected[0] != "one" || row.Edges[0].From != 1 || row.Badges[0].Menu[0].Key != "badge" || row.SubjectMatches[0].Start != 0 || got.Conditions[0].Menu[0].Children[0].Key != "condition" || got.Reading.Columns.Widths[0].Width != 200 || got.Reading.Columns.Order[0] != "subject" || snapshot.Text("hello") != "original" {
		t.Fatal("history projection shares mutable authority")
	}
}

func TestHistoryGraphFocusOverlayDetachesAndPreservesBase(t *testing.T) {
	base := New(Values{}, []Row{{OID: "one", Edges: []Edge{{Target: "two"}}}}, Style{}, nil, nil)
	focus := []GraphFocus{{Active: true, Node: true, Edges: []bool{true}}}
	projected := base.WithGraphFocus(focus)
	focus[0].Edges[0] = false
	row := projected.Row(0)
	row.Edges[0].Focused = false
	if base.Row(0).Focused || base.Row(0).Edges[0].Focused || !projected.Row(0).Edges[0].Focused {
		t.Fatal("focus overlay aliases input/base/returned rows")
	}
}

func TestHistoryFindDecoratesOnlyRowsRequestedFromSnapshot(t *testing.T) {
	row := Row{OID: "abc123", Subject: "Plain subject", MessageTooltip: "Plain subject\n\nKeyword 中文 \xff", Author: "You", Committer: "Other Person"}
	base := New(Values{}, []Row{row}, Style{}, nil, nil)
	for _, tc := range []struct{ query, want string }{{"keyword", "Keyword"}, {"PERSON", "Person"}, {"123", "123"}, {"中文", "中文"}, {"�", "�"}} {
		find := NewFindMatcher(tc.query)
		if !find.Matches(row.MessageTooltip, row.Author, row.Committer, row.OID) {
			t.Fatalf("query %q did not count row", tc.query)
		}
		locate := base.Reframe(Values{LocateMode: true}, Style{}, nil, nil).WithFind(find)
		got := locate.Row(0)
		if len(got.FindPreviewMatches) != 1 {
			t.Fatalf("query %q projected %v", tc.query, got.FindPreviewMatches)
		}
		span := got.FindPreviewMatches[0]
		if got.FindPreview[span.Start:span.End] != tc.want || base.Row(0).FindPreview != "" {
			t.Fatalf("query %q projected %q, want %q", tc.query, got.FindPreview, tc.want)
		}
	}
}
