package commandaudit

import (
	"slices"
	"strings"
	"testing"
)

func TestPageSlotRulesRejectForeignWriters(t *testing.T) {
	for _, item := range []struct{ rel, source, want string }{
		{"internal/app/detail_read_result.go", `func installDetailResult(){p.installPendingDetail(other.detail.Clear())}`, "installation outside detail owner"},
		{"internal/app/detail_read_result.go", `func installDetailResult(){f:=p.installPendingDetail;f(next)}`, "installation outside detail owner"},
		{"internal/app/detail_slot.go", `func installPendingDetail(){p.detail.PendingDetail=other}`, "installation outside detail owner"},
		{"internal/app/detail_read_result.go", `func installDetailResult(){p.detail.PendingDetail=p.detail.Clear()}`, "changes outside its owner"},
		{"internal/app/page_slots.go", `func awaitList(){p.primary=other.primary.Park(value)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.primaryReady=true}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){_=&p.primaryReady}`, "escapes its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.primary.clear()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){end:=p.endPrimary;end(1)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.awaitList(saved)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.primary=slotWait[primaryTarget]{}}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.primary.next.saved=nil}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.next.selected=false}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.shown=nil}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.Begin(next,1)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){f:=p.detail.KeepReading;f(saved)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.ExpectSelection(false)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.ClearSide()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.primary.Start(next,1,true,true)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.primary.Finish(1,true)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.Retarget(true)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.ChangeSelection()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.primary.ResetForRestore(kind)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){w:=&p.detail.PendingDetail;w.Clear()}`, "escapes its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.begin(next,1)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail=detailSlot{}}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.slotWait.clear()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.slotWait.next.path=""}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){w:=&p.primary;w.clear()}`, "escapes its owner"},
		{"internal/app/helper.go", `func helper(p *page){w:=&p.detail.slotWait;w.clear()}`, "escapes its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.next.side=nil}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.next.reading=saved}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.wait=readwait.Wait{}}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.wait.Clear()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.primary.slotWait.wait.Park()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){w:=&p.detail.wait;w.Clear()}`, "escapes its owner"},
		{"internal/app/helper.go", `func helper(p *page){(p.detail.wait).Clear()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){(p.primary).clear()}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){(p.detail).next.path=""}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){w:=&(p.detail);w.clear()}`, "escapes its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.detail.replace(next)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.dropReading()}`, "changes outside its owner"},
		{"internal/app/search_read_result.go", `func(a *App) beginSearchRead(){p.beginPrimary(next,nil)}`, "read is not followed"},
		{"internal/app/helper.go", `func helper(p *page){p.retargetDetail(true)}`, "changes outside its owner"},
		{"internal/app/page_restore_read.go", `func(a *App) beginPageRestore(){a.runTask(e,parent,&p.primaryJob)}`, "read is not followed"},
		{"internal/app/history_read_result.go", `func(a *App) beginHistoryRead(){p.beginPrimary(next,nil)}`, "read is not followed"},
		{"internal/app/detail_read_result.go", `func(a *App) beginDetailRead(){p.detail.begin(p.detail.next,plan.generation)}`, "read is not followed"},
	} {
		root := t.TempDir()
		writeSource(t, root, strings.TrimPrefix(item.rel, "internal/app/"), "package app\n"+item.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(r.Violations, func(v string) bool { return strings.Contains(v, "Page slot") && strings.Contains(v, item.want) }) {
			t.Fatal("missed", item.source, r.Violations)
		}
	}
}
