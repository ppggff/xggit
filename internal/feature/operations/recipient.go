package operations

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// ReceiptOwner selects the reading that belongs to the committed
// publication. A lifecycle effect may replace a previous owner and a
// later page effect can refine that result. Never use foreground focus.
func ReceiptOwner(identity cmdkernel.Owner, receipt cmdkernel.Receipt) cmdkernel.Owner {
	for _, effect := range receipt.Effects {
		target := effect.After
		if target.Owner.RepoIdentity != "" {
			identity = target.Owner
		}
		if target.DestinationPageID != "" {
			identity.PageID = target.DestinationPageID
		}
		if value := feature.LifecycleFact.In(target); value != nil && value.Repository != "" {
			identity = cmdkernel.Owner{SourceID: value.SourceID, RepoIdentity: value.Repository, Worktree: value.Worktree, PageID: value.PageID}
		}
	}
	return identity
}
