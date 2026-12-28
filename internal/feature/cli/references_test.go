package cli

import (
	"testing"
	"xggit/internal/sourceread"
)

func TestSourceReferencesAreBoundedAndKeepEarlierVersions(t *testing.T) {
	var book ReferenceBook
	before := book.window
	head := "at capture"
	binding := SourceBinding{Identity: "r"}
	source := sourceread.Reference{Target: sourceread.Target{WorktreeHead: &head}}
	first := book.Remember("i", "r", binding, &source)
	head = "after capture"
	if before.count != 0 || before.incoming != nil || before.first != nil {
		t.Fatal("mutated earlier table")
	}
	got, err := book.Reference(first)
	if err != nil || *got.Reference.Target.WorktreeHead != "at capture" {
		t.Fatal(got, err)
	}
	*got.Reference.Target.WorktreeHead = "after read"
	if empty := book.Remember("i", "r", binding, nil); empty != "" || book.window.count != 1 {
		t.Fatal("nil ref")
	}
	target := book.Selection("i", "r", binding, source, "doc", 2, ViewTarget{Start: 1, End: 3})
	two := book.window
	again := book.Selection("i", "r", binding, source, "doc", 2, ViewTarget{Start: 1, End: 3})
	if again != target || book.window.count != 2 || target.Ref == first {
		t.Fatal("selection reference unstable")
	}

	for i := 2; i < referenceLimit; i++ {
		book.Remember("i", "r", binding, &source)
	}
	if v, err := book.Reference(first); err != nil || *v.Reference.Target.WorktreeHead != "at capture" {
		t.Fatal("overwrote old ref", err)
	}
	full := book.window
	book.Remember("i", "r", binding, &source)
	if _, err := book.Reference(first); err == nil {
		t.Fatal("kept expired ref")
	}
	if cached, err := book.Reference(target.Ref); err != nil || cached.SelectionTarget != target || cached.SelectionPose != 2 || cached.SelectionDocument != "doc" {
		t.Fatal(cached, err)
	}
	oldest := full.incoming
	for oldest.next != nil {
		oldest = oldest.next
	}
	if oldest.entry.key != first || *oldest.entry.value.Reference.Target.WorktreeHead != "at capture" || len(book.byKey) != referenceLimit {
		t.Fatal("eviction mutated an earlier value")
	}
	book.Remember("i", "r", binding, &source)
	replacement := book.Selection("i", "r", binding, source, "doc", 2, ViewTarget{Start: 1, End: 3})
	if replacement.Ref == target.Ref || book.window.count != referenceLimit || two.incoming.entry.value.SelectionTarget != target {
		t.Fatal("reused an evicted selection")
	}
	// Exercise several complete reversals and compare every eviction with
	// the corresponding insertion, including the transition between runs.
	var rolling ReferenceBook
	keys := make([]string, 0, 3*referenceLimit)
	for i := range 3 * referenceLimit {
		key := rolling.Remember("i", "r", binding, &source)
		keys = append(keys, key)
		if i < referenceLimit {
			continue
		}
		if _, err := rolling.Reference(keys[i-referenceLimit]); err == nil {
			t.Fatal("stale reference", i)
		}
		if _, err := rolling.Reference(keys[i-referenceLimit+1]); err != nil || len(rolling.byKey) != referenceLimit {
			t.Fatal("out of order expiry", i)
		}
	}
}

func TestSelectionReferenceTracksEveryCoordinateAndBinding(t *testing.T) {
	var book ReferenceBook
	pick := func(repo, doc, side, identity string, pose, start, end int) string {
		v := book.Selection("instance", repo, SourceBinding{Identity: identity}, sourceread.Reference{}, doc, pose, ViewTarget{Side: side, Start: start, End: end})
		stored, err := book.Reference(v.Ref)
		if err != nil || stored.SelectionTarget != v || stored.Binding.Identity != identity || stored.SelectionDocument != doc || stored.SelectionPose != pose || stored.Repository != repo {
			t.Fatalf("wrong coordinates for %s %d..%d", side, start, end)
		}
		return v.Ref
	}
	first := pick("r", "doc", "new", "a", 1, 1, 4)
	seen := map[string]bool{first: true}
	for _, next := range []string{
		pick("r", "doc", "new", "a", 1, 1, 2), pick("r", "doc", "new", "a", 1, 2, 4),
		pick("r", "doc", "old", "a", 1, 1, 4), pick("r", "doc", "source", "a", 1, 1, 4),
		pick("r", "doc", "new", "a", 2, 1, 4), pick("r", "second", "new", "a", 1, 1, 4),
		pick("other", "doc", "new", "a", 1, 1, 4),
	} {
		if seen[next] {
			t.Fatal("different selections shared a reference")
		}
		seen[next] = true
	}
	if pick("r", "doc", "new", "a", 1, 1, 4) != first || pick("r", "doc", "new", "b", 1, 1, 4) == first {
		t.Fatal("wrong reuse after source change")
	}
}
