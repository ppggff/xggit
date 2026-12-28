package operations

import (
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func TestReceiptOwnerUsesThePublishedTargetInEffectOrder(t *testing.T) {
	root := cmdkernel.Owner{RepoIdentity: "root", PageID: "initial"}
	if got := ReceiptOwner(root, cmdkernel.Receipt{}); got != root {
		t.Fatal(got)
	}
	change := cmdkernel.Target{Owner: cmdkernel.Owner{RepoIdentity: "actual", Worktree: "work"}, DestinationPageID: "page"}
	if got := ReceiptOwner(root, cmdkernel.Receipt{Effects: []cmdkernel.Effect{{After: change}}}); got.RepoIdentity != "actual" || got.Worktree != "work" || got.PageID != "page" {
		t.Fatal(got)
	}
	fact := feature.LifecycleSummary{SourceID: "src", Repository: "owner", Worktree: "dir", PageID: "chosen"}
	feature.LifecycleFact.Set(&change, &fact)
	r := cmdkernel.Receipt{Effects: []cmdkernel.Effect{{After: change}, {After: cmdkernel.Target{DestinationPageID: "next"}}}}
	if got := ReceiptOwner(root, r); got != (cmdkernel.Owner{SourceID: "src", RepoIdentity: "owner", Worktree: "dir", PageID: "next"}) {
		t.Fatal(got)
	}
}
