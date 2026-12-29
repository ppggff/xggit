package cli

import (
	"xggit/internal/address"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/readtarget"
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

// A change identifies the whole patch. A version tree identifies a source
// object. The preview and active diff side belong to displayedReading only.
func ListedAddress(repo *gitread.Repo, reading readtarget.ReadingTarget, mode int, directory, single bool, file gitread.File) ReadingAddress {
	if mode == 1 {
		rev, path := reading.Comparison.New, file.Path
		if !directory && single {
			rev, path = detailread.FileSource(repo, reading.Comparison, file, reading.Scope, reading.Side)
		}
		return ReadingAddress{ViewTarget: ViewTarget{Kind: "source", Version: rev, Path: path}}
	}
	return ReadingAddress{ViewTarget: ViewTarget{Kind: "file", Old: reading.Comparison.Old, New: reading.Comparison.New}, ListPath: file.Path}
}
