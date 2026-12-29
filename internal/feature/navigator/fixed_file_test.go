package navigator

import (
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

func TestFixedFileReusePreservesPriorOwnerAndReading(t *testing.T) {
	for _, v := range []struct {
		closing, owner, window bool
		reason                 string
	}{
		{true, false, false, "应用正在关闭"}, {false, false, false, "当前仓库已变化，请重新选择"}, {false, true, false, "此命令需要应用窗口"},
	} {
		if err := AdmitFixedFile(v.closing, v.owner, v.window); err == nil || err.Error() != v.reason {
			t.Fatal(err, v)
		}
	}
	if err := AdmitFixedFile(false, true, true); err != nil {
		t.Fatal(err)
	}
	if ReuseFile(false, false, false) != (FileReuse{NeedsBinding: true, Handoff: true}) || ReuseFile(true, true, true) != (FileReuse{}) || ReuseFile(true, true, false) != (FileReuse{Handoff: true}) || ReuseFile(true, false, true) != (FileReuse{NeedsBinding: true, Handoff: true, Restore: true}) {
		t.Fatal("reuse policy")
	}
	original := 42
	if saved := RecoverFile(true, func() int { t.Fatal("parked"); return 0 }, nil); saved != nil {
		t.Fatal(*saved)
	}
	saved := RecoverFile(false, func() int { return 23 }, func() *int { return &original })
	original++
	if *saved != 42 {
		t.Fatal(*saved)
	}
	if saved := RecoverFile(false, func() int { return 23 }, func() *int { return nil }); *saved != 23 {
		t.Fatal(*saved)
	}
	if RetireFile(true, false, true, nil) != "" || RetireFile(false, true, false, nil) != "" || RetireFile(false, true, true, nil) == "" || RetireFile(false, false, true, func() bool { return true }) != "" || RetireFile(false, false, false, func() bool { return false }) == "" {
		t.Fatal("retired the wrong choice")
	}
}
func TestFixedFileActivationKeepsRequestAndReceiptBound(t *testing.T) {
	v := Record{Common: "base", Target: "abc", Path: "src/a.go", PageKind: pagekind.Blame}
	q, request := v.FixedRequest("read", "repo", 0, 12)
	if !q.All || q.AutoLimit != 12 || q.Common != "base" || q.Location != "repo" || q.Path != request.Path || q.Revision != request.Revision || q.Kind != "blame" || v.FileTitle() != "blame · a.go" {
		t.Fatal(v, q, request)
	}
	owner := cmdkernel.Owner{PageID: "orig"}
	activate := func(p FixedPublication) (feature.LifecycleSummary, []cmdkernel.Effect) {
		return v.FileActivation(owner, "read", request, feature.LifecycleSummary{Phase: "activated"}, p)
	}
	if _, e := activate(FixedPublication{Same: true}); len(e) != 0 {
		t.Fatal(e)
	}
	if after, e := activate(FixedPublication{}); after.Operation != "read" || len(e) != 1 || e[0].Kind != "page.activated" || feature.BodyFact.In(e[0].After) != nil {
		t.Fatal(e)
	}
	if _, e := activate(FixedPublication{Created: true}); feature.BodyFact.In(e[0].After).Kind != "history" || e[0].After.ObjectIDs != nil {
		t.Fatal(e)
	}
	after, e := activate(FixedPublication{Created: true, Blame: true, Rows: 2, Lines: 23, First: func() string { return "first" }})
	target := e[0].After
	body := feature.BodyFact.In(target)
	if after.Phase != "rebuilt" || e[0].Kind != "page.rebuilt" || e[0].Before.Owner != owner || target.Owner != owner || target.Path != q.Path || target.Revision != q.Revision || len(target.ObjectIDs) != 1 || target.ObjectIDs[0] != "first" || body.Kind != "blame" || body.Count != 23 {
		t.Fatal(e)
	}
}
