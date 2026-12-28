package undo

import (
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
)

func TestReceiptQueueAdmitsExactSequenceAndCommitsEachOriginOnce(t *testing.T) {
	q := Queue{}.Staged(1).Staged(2).Staged(3)
	payloads := []string{"expired", "present", "later"}
	event := cmdkernel.Receipt{ExecutionID: "active", Sequence: 2, CommittedToken: cmdkernel.StateToken{Run: "run", Revision: 7}, Effects: []cmdkernel.Effect{{Kind: "other"}, {Kind: "changed"}}}
	if _, _, ok := q.Advance("foreign", event); ok {
		t.Fatal("wrong request")
	}
	if _, _, ok := q.Advance("active", cmdkernel.Receipt{ExecutionID: "active"}); ok {
		t.Fatal("missing sequence")
	}
	next, delivery, ok := q.Advance("active", event)
	pending, due := Release(delivery, payloads)
	if !ok || !slices.Equal(due, []string{"present"}) {
		t.Fatal(due)
	}
	if _, _, ok := next.Advance("active", event); ok {
		t.Fatal("duplicate receipt")
	}
	later := event
	later.Sequence++
	_, batch, ok := next.Advance("active", later)
	waiting, due := Release(batch, pending)
	if !ok || len(waiting) != 0 || !slices.Equal(due, []string{"later"}) {
		t.Fatal(due)
	}
	_, again, ok := q.Advance("active", event)
	_, due = Release(again, payloads)
	if !ok || len(due) != 1 {
		t.Fatal("mutated earlier queue")
	}
	p := Publication{Action: "action", Command: "edit.apply", Receipt: event}
	c := record("")
	c.Meta.Origin = nil
	if _, ok := Origin(p, c, rule{"edit", "absent"}); ok {
		t.Fatal("no matching effect")
	}
	linked, ok := Origin(p, c, rule{"edit", "changed"})
	if !ok || linked.Meta.ID == "" || c.Meta.ID != "" || c.Meta.Origin != nil || !linked.Meta.Origin.Valid(Key(c)) || linked.Meta.Origin.Effect != "changed" || linked.Meta.Origin.OperationID != "action" {
		t.Fatal(linked)
	}
}
func TestReplayGuardAndReceiptRequireTheSameStackAndOwner(t *testing.T) {
	request := Request{ProjectionToken: "one"}
	key := func() string { return "one" }
	if request.Resolve(true, true, key) == nil || request.Resolve(false, false, key) == nil || request.Resolve(false, true, func() string { return "two" }) == nil || request.Resolve(false, true, key) != nil || (Request{}).Resolve(false, true, nil) != nil || request.RequireStore(true) == nil || request.RequireStore(false) != nil {
		t.Fatal("admission")
	}
	g := cmdkernel.Guard{PageIncarnation: 4, SourceEpoch: 3}
	g.Owner.PageID = "tab"
	if scoped := GuardFor(g, true); scoped.PageIncarnation != 0 || scoped.Owner.PageID != "" || scoped.SourceEpoch != 3 || GuardFor(g, false).Owner.PageID != "tab" {
		t.Fatal(scoped)
	}
	c := record("sample")
	s := stack(c)
	before := Target("repo", c)
	after := before.Clone()
	UndoFact.In(before).StateKey = "old"
	UndoFact.In(after).StateKey = "new"
	if !s.ReplayCurrent(false, false, c, before, func() cmdkernel.Target { return before }) || s.ReplayCurrent(false, false, c, before, func() cmdkernel.Target { return after }) || s.ReplayCurrent(true, false, c, before, nil) {
		t.Fatal("guard accepted changed endpoint")
	}
	dst, effect := s.PrepareMove(false, c, before, after)
	if !dst.ReplayCurrent(false, true, c, before, nil) || dst.Len(true) != 1 || s.Len(false) != 1 {
		t.Fatal("stack")
	}
	q := Queue{}.Moving(6)
	p := Publication{Action: "replay", Command: "history.undo", Receipt: cmdkernel.Receipt{ExecutionID: "exec", Sequence: 6}}
	if _, ok := q.Link(p, effect, func() string { return "other" }); ok {
		t.Fatal("foreign repository")
	}
	if _, ok := q.Link(p, cmdkernel.Effect{Kind: "undo.applied"}, nil); ok {
		t.Fatal("missing proof")
	}
	if _, ok := q.Moving(7).Link(p, effect, nil); ok {
		t.Fatal("stale proof")
	}
	link, ok := q.Link(p, effect, func() string { return "repo" })
	if !ok || !link.Future || link.Entry != "sample" || link.Reference.PayloadKey != Key(c) || link.Reference.Effect != "undo.applied" {
		t.Fatal(link)
	}
}

func TestReceiptDeliveryPreservesOrderAndRejectsMissingHostSlots(t *testing.T) {
	q := Queue{}.Staged(2).Staged(3).Staged(2)
	_, d, ok := q.Advance("id", cmdkernel.Receipt{ExecutionID: "id", Sequence: 2})
	pending, due := Release(d, []int{11, 22, 33})
	if !ok || !slices.Equal(pending, []int{22}) || !slices.Equal(due, []int{11, 33}) {
		t.Fatal(pending, due)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("accepted mismatched slots")
		}
	}()
	Release(d, []int{1})
}
