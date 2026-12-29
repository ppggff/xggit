package history

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
	"xggit/internal/listfind"
	"xggit/internal/workspacesnapshot"
)

func TestHistoryDisplayedNavigationUsesTheRightRowSpace(t *testing.T) {
	c, seen := toolbarProbe()
	s := linear()
	for _, tc := range []struct {
		local, locate bool
		want          int
	}{{true, false, 0}, {true, true, 2}, {false, true, 6}} {
		v := historyview.Values{LocateMode: tc.locate, LocalSearch: tc.local, Reading: historyview.Reading{RevealSerial: 4}}
		status := NavigationStatus{Query: workspacesnapshot.AppListFind{Query: "word", Current: mid}, Find: FindResult{hits: []listfind.Hit{{ID: mid, Row: 2}}}, Reveal: 4}
		n := c.Navigation(&v, s, status, probeField, func(id string) (int, bool) {
			if tc.local || id != mid {
				t.Fatal(tc, id)
			}
			return 6, true
		})
		if n != 1 || v.FindStatus != "1 / 1" || v.FindTarget != mid || v.Reading.RevealIndex != tc.want || seen[v.Search.Key].Direction != "next" || seen[v.Navigation[0].Key].Direction != "previous" {
			t.Fatal(tc, v.FindStatus, v.Reading)
		}
	}
	for _, tc := range []struct {
		state   State
		indexed bool
		want    string
	}{{s, true, "无匹配"}, {s.WithMore(true), false, "已加载 3 条中无匹配"}, {s.WithGraph(graph.Layout{}), false, "可见提交中无匹配"}} {
		v := historyview.Values{LocateMode: true}
		c.Navigation(&v, tc.state, NavigationStatus{Indexed: tc.indexed, Query: workspacesnapshot.AppListFind{Query: "missing"}}, probeField, nil)
		if v.FindStatus != tc.want {
			t.Fatal(v.FindStatus, tc.want)
		}
	}
	v := historyview.Values{}
	c.Navigation(&v, s.WithQuery(gitread.Query{Text: "applied"}).WithRow(0), NavigationStatus{}, nil, nil)
	if len(v.Navigation) != 2 || !v.Navigation[0].Disabled || v.Navigation[1].Disabled {
		t.Fatal(v.Navigation)
	}
}

func TestHistoryLoadingAndProgressUseOnlyActiveJob(t *testing.T) {
	c, seen := toolbarProbe()
	v := historyview.Values{Projection: "original"}
	s := linear().Adding(tip).Adding(mid).WithMore(true)
	c.Loading(&v, s, LoadStatus{}, func() bool { return true }, nil, nil)
	c.Folding(&v, mid)
	if v.HiddenOwner != mid || seen[v.LoadControls[0].Key].ProjectionToken != "original" || seen[v.LoadControls[1].Key].Mode != "next" || seen[v.LoadControls[2].Key].Mode != "all" || len(v.LoadControls) != 4 || len(v.TableMenu) != 2 || v.Compare.Key == "" {
		t.Fatal(v.LoadControls, v.Compare)
	}
	v = historyview.Values{ComparisonView: "pair"}
	c.Folding(&v, "")
	c.Loading(&v, s.Adding(base), LoadStatus{Error: "failed"}, nil, nil, func() string { return "failure" })
	if v.SelectionWarning == "" || v.JobError != "failure" || len(v.TableMenu) != 0 {
		t.Fatal(v.SelectionWarning, v.JobError)
	}
	for _, status := range []string{"canceled", "failed"} {
		v = historyview.Values{}
		c.Loading(&v, State{}, LoadStatus{Filter: FilterStatus{Status: status, Action: "retry", Failure: &QueryFailure{Error: "details"}}}, nil, c.Text, nil)
		if v.Empty == "" || len(v.JobControls) != 1 || v.JobControls[0].Disabled || (status == "failed") != strings.Contains(v.JobError, "details") {
			t.Fatal(v.Empty, v.JobError, v.JobControls)
		}
	}
	v = historyview.Values{}
	active := gitread.NewHistoryProgress(3)
	if ShowProgress(&v, active, true, nil) {
		t.Fatal("unsolicited progress")
	}
	v.Progress = "busy"
	if !ShowProgress(&v, active, true, nil) || v.Progress != "busy 0/3" {
		t.Fatal(v.Progress)
	}
	v.LocateMode = true
	v.Progress = "locate"
	if ShowProgress(&v, active, true, nil) || !ShowProgress(&v, active, false, gitread.NewHistoryProgress(5)) || v.Progress != "locate 0/5" {
		t.Fatal(v.Progress)
	}
}
