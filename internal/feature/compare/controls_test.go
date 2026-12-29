package compare

import (
	"errors"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func TestHistoryControlsUseComparisonStateAndOriginalPanels(t *testing.T) {
	text := func(s string) string { return s }
	controls := HistoryControls{Text: text, Count: 6, Control: func(label, icon, id string, args HistoryInput, blocked, selected bool) historyview.Control {
		if id == "layout.panel" && (args.Panel == "" || args.Visible == nil) {
			t.Fatal(args)
		}
		return historyview.Control{Key: id + ":" + args.Panel, Label: label, Selected: selected, Disabled: blocked}
	}}
	draw := func(p Page) historyview.Values {
		v := historyview.Values{}
		v.Reading.RevealIndex = 8
		p.Controls(&v, controls)
		return v
	}
	p := fixed()
	if v := draw(p); v.ComparisonNew != oidB || v.Reading.RevealIndex != 8 {
		t.Fatal("implicit table lost labels")
	}
	controls.Mode = "compare"
	if v := draw(p); v.Count != "6 条" || v.LoadControls[0].Key != "layout.panel:"+Items || v.Reading.RevealIndex != -1 {
		t.Fatal(v.Count)
	}
	if v := draw(visiting(p)); v.LoadControls[0].Key != "comparison.inspect:" {
		t.Fatal(v.LoadControls)
	}
	controls.Fixed = true
	controls.FindReveal, controls.RevealSerial = 1, 1
	if v := draw(visiting(p)); v.Reading.RevealIndex != 8 || v.Compact.Key != "layout.panel:"+Compact || len(v.LoadControls) != 1 {
		t.Fatal(v.Compact)
	}
	p = listing(p)
	if v := draw(p); v.Empty != "正在读取比较历史…" || !v.ComparisonOpen {
		t.Fatal(v.Empty)
	}
	p.State.timeline = timelineOf(t, p)
	p.State.timeline.err = "read failed"
	if v := draw(p); !strings.Contains(v.JobError, "read failed") {
		t.Fatal(v.JobError)
	}
	p.State.file = true
	p.Path = ""
	if v := draw(p); v.Empty != "选择文件以筛选比较历史" || !v.ScopeControls[0].Disabled || v.ScopeControls[1].Disabled {
		t.Fatal(v.ScopeControls)
	}
	p.Path = "b.txt"
	p.State.timeline = timelineOf(t, p)
	p.State.timeline.history.Shallow = true
	p.State.timeline.history.OldCount = gitread.ComparisonHistoryLimit
	if v := draw(p); v.ComparisonPath != "b.txt" || !strings.Contains(v.ComparisonNotice, "浅克隆") || !strings.Contains(v.SelectionWarning, "独有提交") || !v.ScopeControls[0].Disabled {
		t.Fatal(v.SelectionWarning)
	}
}
func TestComparisonSourcesStayBound(t *testing.T) {
	p := fixed()
	if OptionsFor(pagekind.Todo, nil) != nil || OptionsFor(pagekind.Compare, fixed) == nil {
		t.Fatal("page options")
	}
	if v := Configuration(readtarget.ReadingTarget{Comparison: p.Target, Scope: "all"}, 2, 0, "date"); v.Comparison != p.Target || v.Parent != 1 || v.Part != 2 || v.Order != "date" {
		t.Fatal(v)
	}
	if co := p.FindCommit(oidA, nil); co.OID != oidA {
		t.Fatal(co)
	}
	if co := p.FindCommit(oidC, func(id string) gitread.Commit { return gitread.Commit{OID: id} }); co.OID != oidC {
		t.Fatal(co)
	}
	if SourceKey("repo", gitread.Executor{}, nil) == SourceKey("repo", gitread.Executor{}, errors.New("failed")) {
		t.Fatal("stale execution source")
	}
}
