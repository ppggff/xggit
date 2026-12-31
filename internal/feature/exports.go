package feature

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

type BindingRule = commandschema.BindingRule

// Exports names the facts a command can contribute to a sequence. Content is
// supplied by the feature that knows their meaning. A successful operation may
// confirm its prepared subject without publishing a change, if it opts in.
type Exports struct {
	Fields    commandschema.Outputs
	Confirmed bool
	Content   func(cmdkernel.Target) (commit, path string) `json:"-"`
}

func PageExports() Exports       { return Exports{Fields: commandschema.Location} }
func RepositoryExports() Exports { return Exports{Fields: commandschema.Repository} }

// FileExports is for commands whose own target path is a repository file.
// A theme filename, a source directory or a collaboration space is not one.
func FileExports() Exports {
	return Exports{Fields: commandschema.Location | commandschema.Path, Content: func(t cmdkernel.Target) (string, string) {
		return "", t.Path
	}}
}

// ConcreteCommit excludes working-tree markers and all-zero blame rows.
// Call only on a value already identified as a commit by the producer.
func ConcreteCommit(oid string) bool {
	if len(oid) != 40 && len(oid) != 64 {
		return false
	}
	nonzero := false
	for _, r := range oid {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
		nonzero = nonzero || r != '0'
	}
	return nonzero
}

// HistoryExports reads the history cursor, never arbitrary object IDs. The
// detail reader can additionally publish the selected file for that cursor.
func HistoryExports() Exports {
	return Exports{Fields: commandschema.Location | commandschema.Commit | commandschema.Path, Content: func(t cmdkernel.Target) (string, string) {
		var commit string
		if ConcreteCommit(t.CursorOID) {
			commit = t.CursorOID
		}
		if l := LifecycleFact.In(t); l != nil {
			return commit, l.Path
		}
		return commit, t.Path
	}}
}

// StepExports installs the envelope and the command's location contract once.
// Receipt-only outputs never use the foreground from the admission snapshot.
func (d Definition) StepExports(query bool) Exports {
	v := d.Exports
	if query {
		if v.Fields != 0 || v.Confirmed || v.Content != nil {
			panic("query exports a mutation subject: " + d.ID)
		}
		return Exports{Fields: commandschema.Envelope}
	}
	if (v.Fields&(commandschema.Commit|commandschema.Path) != 0) != (v.Content != nil) ||
		v.Fields & ^(commandschema.Location|commandschema.Commit|commandschema.Path) != 0 {
		panic("invalid command exports: " + d.ID)
	}
	v.Fields |= commandschema.Envelope | commandschema.ActionID
	if d.Needs == NeedsPage && d.Result != ResultExternal || d.Result == ResultRepository || d.Result == ResultUndo {
		v.Fields |= commandschema.Location
	}
	return v
}

// Outputs keeps the source address alongside the values only for the live
// invocation. Later incidental effects cannot replace an actual destination.
func (v Exports) Outputs(r cmdexec.Result) (map[string]string, cmdkernel.Owner) {
	out := map[string]string{"requestId": r.RequestID, "commandId": r.CommandID, "status": r.Status}
	put := func(field commandschema.Outputs, key, value string) {
		if v.Fields&field != 0 && value != "" {
			out[key] = value
		}
	}
	put(commandschema.ActionID, "actionId", r.ActionID)
	var page PageResult
	var commit, path string
	content := func(t cmdkernel.Target) {
		if v.Content == nil {
			return
		}
		c, p := v.Content(t)
		if c != "" {
			commit = c
		}
		if p != "" {
			path = p
		}
	}
	if v.Confirmed && r.Status == "completed" && r.Target != nil {
		page.Address = r.Target.Owner
		content(*r.Target)
	}
	for _, receipt := range r.Receipts {
		for _, effect := range receipt.Effects {
			next := PublishedPage(effect)
			if next.Handoff || next.Workspace || !page.Handoff && !page.Workspace && next.Address != (cmdkernel.Owner{}) {
				if next.Address.PageID != page.Address.PageID || next.Address.RepoIdentity != page.Address.RepoIdentity {
					commit, path = "", ""
				}
				page = next
			}
			if next.Address.PageID == page.Address.PageID && next.Address.RepoIdentity == page.Address.RepoIdentity {
				content(effect.After)
			}
		}
	}
	// An unchanged foreground after closing a background tab isn't a
	// destination. Closing a repository cannot confer its neighbour's identity.
	if page.Workspace && !page.Handoff {
		return out, cmdkernel.Owner{}
	}
	put(commandschema.Page, "page", page.Address.PageID)
	put(commandschema.Repository, "repository", page.Address.RepoIdentity)
	put(commandschema.Commit, "commit", commit)
	put(commandschema.Path, "path", path)
	return out, page.Address
}

// From attaches a semantic binding policy without changing the wire format
// or restricting ordinary literal and runtime input values.
func From(p Parameter, source commandschema.Outputs) Parameter {
	p.From = source
	return p
}

const (
	FromCommit  = commandschema.Commit
	FromPath    = commandschema.Path
	FromCommand = commandschema.CommandID
	FromAction  = commandschema.ActionID
	FromRequest = commandschema.RequestID
)
