package pages

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/historyread"
	"xggit/internal/repopath"
)

type fileRequest struct {
	cmdexec.Address
	Revision string `json:"revision,omitempty"`
	Path     string `json:"path,omitempty"`
}

func fileHistory(h Host, r fileRequest) (feature.Intent[Host], error) {
	return h.Read(File(r.Address, r.Revision, r.Path, false))
}
func fileBlame(h Host, r fileRequest) (feature.Intent[Host], error) {
	return h.Read(File(r.Address, r.Revision, r.Path, true))
}

// File preserves an explicit pair even if another file is on screen. Only
// an implicit revision needs the detail job to have settled.
func File(owner cmdexec.Address, revision, path string, blame bool) Request {
	command := "file.history"
	if blame {
		command = "file.blame"
	}
	return Request{Command: command, Owner: owner, Prepare: func(s Source) (Step, error) {
		c := s.Conditions()
		if c.RestorePending || revision == "" && c.DetailPending {
			return Step{}, waiting()
		}
		rev, name := s.Locations().File(!blame, revision, path)
		if !ValidFile(c.EmptyTree, rev, name) {
			return Step{}, unavailableVersion()
		}
		if err := repopath.Validate(name); err != nil {
			return Step{}, err
		}
		if blame && name == c.CurrentPath && c.Module {
			return Step{}, fmt.Errorf("子模块不支持文件 Blame")
		}
		return Step{LeavesPage: true, Apply: func(d Destination) error { d.File(rev, name, blame); return nil }}, nil
	}}
}
func ValidFile(empty, revision, path string) bool {
	return historyread.FixedRevision(revision) && revision != empty && path != ""
}

type targetRequest struct {
	cmdexec.Address
	Target string `json:"target,omitempty"`
}

func openStash(h Host, r targetRequest) (feature.Intent[Host], error) {
	return h.Read(Stash(r.Address, r.Target))
}
func Stash(owner cmdexec.Address, name string) Request {
	return Request{Command: "stash.open", Owner: owner, Prepare: func(s Source) (Step, error) {
		rev := s.Locations().Stash(name)
		if !historyread.FixedRevision(rev) {
			return Step{}, unavailableVersion()
		}
		return Step{LeavesPage: true, Apply: func(d Destination) error { d.Stash(rev); return nil }}, nil
	}}
}

func openSubmodule(h Host, r fileRequest) (feature.Intent[Host], error) {
	return h.Read(Submodule(r.Address, r.Revision, r.Path))
}
func Submodule(owner cmdexec.Address, revision, path string) Request {
	return Request{Command: "submodule.open", Owner: owner, Prepare: func(s Source) (Step, error) {
		if err := repopath.Validate(path); err != nil {
			return Step{}, err
		}
		rev := revision
		if rev == "" {
			rev = s.Locations().CurrentRevision()
		}
		if !historyread.FixedRevision(rev) {
			return Step{}, unavailableVersion()
		}
		return Step{LeavesPage: true, Apply: func(d Destination) error { d.Module(rev, path); return nil }}, nil
	}}
}
