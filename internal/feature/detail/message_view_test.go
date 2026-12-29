package detail

import (
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyrow"
	"xggit/internal/pageview"
)

func TestMessagePanelCopiesTheShownSource(t *testing.T) {
	id := strings.Repeat("a", 40)
	r := MessageRequest{Target: id}
	if _, ok := r.MessageRow(false, true, nil); ok {
		t.Fatal("unverified source")
	}
	co, ok := r.MessageRow(false, false, func(id string) gitread.Commit { return gitread.Commit{OID: id, SummaryOnly: true, Message: "shown"} })
	if !ok {
		t.Fatal(co)
	}
	g := cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "page"}, PageIncarnation: 1}
	v := Panel{}.Showing(co, g)
	if row, ok := v.Metadata(); !ok || row.OID != id || v.Check(g) != nil || v.Check(cmdkernel.Guard{}) == nil {
		t.Fatal(row, ok)
	}
	co.SummaryOnly = false
	v = Panel{}.Showing(co, g)
	if _, ok := v.Metadata(); ok {
		t.Fatal("scheduled complete metadata")
	}
	var requests []MessageInput
	p := v.NewPanel().View("s", "t", pageview.Reading{Y: 45}, historyrow.Format{}, func(k string) string { return k }, func(label, icon, id string, args MessageInput) pageview.Control {
		requests = append(requests, args)
		return pageview.Control{Key: id}
	}, nil)
	if len(requests) != 3 || requests[0].Kind != "hash" || requests[1].Target != id || requests[1].Scope != "message-panel" || requests[2].Panel != "message" || p.Values().Reading.Y != 45 || p.Values().Message != "shown" {
		t.Fatal(requests)
	}
}

func TestNativeMessageCloseCannotInvokeACopyControl(t *testing.T) {
	for _, tc := range []struct {
		source, command string
		known           bool
		want            string
	}{
		{"internal", "panel.close", true, ""}, {"button", "clipboard.copy", true, ""}, {"button", "panel.close", true, ""},
		{"internal", "clipboard.copy", true, "未知消息原生关闭来源"}, {"internal", "", false, "消息控件缺少正式命令"}, {"other", "panel.close", true, "原消息意图已失效"},
	} {
		err := CheckMessageControl(tc.source, tc.command, tc.known)
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || err.Error() != tc.want) {
			t.Fatal(tc, err)
		}
	}
}
