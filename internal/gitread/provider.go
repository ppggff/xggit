package gitread

import (
	"errors"
	"fmt"
	"strings"
)

type CapabilityID string

const (
	CapHistory         CapabilityID = "history"
	CapReferences      CapabilityID = "references"
	CapTree            CapabilityID = "tree"
	CapBlob            CapabilityID = "blob"
	CapDiff            CapabilityID = "diff"
	CapBlame           CapabilityID = "blame"
	CapSearch          CapabilityID = "search"
	CapPatchExport     CapabilityID = "patch-export"
	CapWorktrees       CapabilityID = "worktrees"
	CapWorkingTree     CapabilityID = "working-tree"
	CapStash           CapabilityID = "stash"
	CapSubmodule       CapabilityID = "submodule-inspection"
	CapRestrictedFiles CapabilityID = "restricted-files"
)

type Capability struct {
	ID        CapabilityID `json:"id"`
	Available bool         `json:"available"`
	Reason    string       `json:"reason,omitempty"`
}
type ProviderInfo struct {
	Kind         string         `json:"kind"`
	Backend      string         `json:"backend"`
	Identity     string         `json:"identity"`
	Location     string         `json:"location"`
	Verified     bool           `json:"verified"`
	ObservedGit  Capabilities   `json:"observedGit"`
	Capabilities []Capability   `json:"capabilities"`
	Files        FileAccessInfo `json:"files"`
}

var ErrUnsupported = errors.New("repository capability unsupported")

type UnsupportedError struct {
	Capability CapabilityID
	Reason     string
}

func (e *UnsupportedError) Error() string { return e.Reason }
func (e *UnsupportedError) Unwrap() error { return ErrUnsupported }

func (r *Repo) Capability(id CapabilityID) Capability {
	c := Capability{ID: id}
	if r.binding != nil && r.binding.info.Backend == "ssh-direct-prototype" {
		switch id {
		case CapWorkingTree, CapSubmodule, CapRestrictedFiles:
			c.Reason = "直接 SSH 原型尚未提供此读取能力"
			return c
		}
	}
	switch id {
	case CapHistory, CapReferences, CapTree, CapBlob, CapDiff, CapBlame, CapSearch, CapPatchExport, CapWorktrees, CapStash, CapRestrictedFiles:
		c.Available = true
	case CapWorkingTree, CapSubmodule:
		c.Available = !r.Bare
		if !c.Available {
			c.Reason = "裸仓库没有工作区"
		}
	default:
		c.Reason = fmt.Sprintf("当前提供者不支持 %s", id)
	}
	return c
}
func (r *Repo) Require(id CapabilityID) error {
	c := r.Capability(id)
	if c.Available {
		return nil
	}
	return &UnsupportedError{id, c.Reason}
}

// ProviderInfo describes the current CLI implementation. Capability support is
// distinct from repository reachability and from a fresh program/version probe.
// Future HTTP providers implement semantic reads, not this CLI's gitRunner.
func (r *Repo) ProviderInfo() ProviderInfo {
	backend := "local"
	if r.Endpoint.Host != "" {
		backend = "ssh-helper"
		if r.binding != nil {
			backend = r.binding.info.Backend
		}
	}
	info := ProviderInfo{Kind: "git-cli", Backend: backend, Identity: r.Identity(), Location: r.Location(), Verified: strings.HasPrefix(r.Capabilities.GitVersion, "git version "), ObservedGit: r.Capabilities}
	if r.binding != nil {
		info.Files = r.binding.Info().Files
		if files, ok := r.binding.files.(interface{ LastObservedInfo() FileAccessInfo }); ok {
			info.Files = files.LastObservedInfo()
		}
	}
	for _, id := range []CapabilityID{CapHistory, CapReferences, CapTree, CapBlob, CapDiff, CapBlame, CapSearch, CapPatchExport, CapWorktrees, CapWorkingTree, CapStash, CapSubmodule, CapRestrictedFiles} {
		info.Capabilities = append(info.Capabilities, r.Capability(id))
	}
	return info
}
