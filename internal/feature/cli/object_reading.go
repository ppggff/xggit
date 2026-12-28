package cli

import (
	"xggit/internal/address"
	"xggit/internal/historyread"
)

// ReadingAddress keeps the listed change path separate from a source path
// on either side of a rename.
type ReadingAddress struct {
	ViewTarget
	ListPath string
}

func (d ReadingAddress) FixedAddress(repo Repository, emptyTree string) (address.Address, bool) {
	listPath := d.ListPath
	switch d.Kind {
	case "diff":
		if loc, ok := FixedDiffAddress(repo, emptyTree, d.Old, d.New, listPath); ok {
			return loc.With("side", d.Side), true
		}
	case "file":
		return FixedDiffAddress(repo, emptyTree, d.Old, d.New, listPath)
	case "source":
		if d.Path != "" && historyread.FixedRevision(d.Version) {
			return GitAddress(repo, "blob/"+d.Path).With("rev", d.Version), true
		}
	}
	return address.Address{}, false
}

// DisplayedReading is a read-only projection. A reference to the opposite
// side reads its path and revision together, without moving the active side.
type DisplayedReading struct {
	Commit, Old, New, Scope, Path, SourcePath, Revision string
	Preview                                             int
	Source, Diff                                        bool
}

func (v DisplayedReading) OnSide(side string, oldActive func() bool, diffSource func(bool) (string, string)) ReadingAddress {
	d := ReadingAddress{ListPath: v.Path, ViewTarget: ViewTarget{Kind: "commit", Commit: v.Commit, Old: v.Old, New: v.New, Scope: v.Scope}}
	switch {
	case v.Preview == 1 && v.Source:
		d.Kind, d.Path, d.Version = "source", v.SourcePath, v.Revision
	case v.Diff:
		if side == "" {
			side = "new"
			if oldActive() {
				side = "old"
			}
		}
		if side != "new" && side != "old" {
			return ReadingAddress{}
		}
		d.Kind, d.Side = "diff", side
		d.Version, d.Path = diffSource(side == "old")
	case v.Path != "":
		d.Kind, d.Path = "file", v.Path
	}
	return d
}
