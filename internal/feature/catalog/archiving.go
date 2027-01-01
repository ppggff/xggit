package catalog

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
)

const (
	archivedEntry  = "catalog.archived"
	restoredEntry  = "catalog.restored"
	CloseCommand   = "catalog.close"
	RemoveCommand  = "catalog.remove"
	RestoreCommand = "catalog.restore"
)

// Archiving puts an entry away or brings it back. Closing a source leaves the
// catalog as it is.
type Archiving struct {
	proposal
	command string
	ref     repocatalog.Reference
}

func PrepareArchiving(h Host, command, repository, token string) (*Archiving, error) {
	p, err := propose(h, token)
	if err != nil {
		return nil, err
	}
	v := &Archiving{proposal: p, command: command}
	var entry repocatalog.Entry
	if v.ref, entry, _, err = v.before.Lookup(repository); err != nil {
		return nil, err
	}
	if archived := command == RemoveCommand; command != CloseCommand && archived != entry.Archived {
		if _, err := v.next.Manage(v.ref.SourceID, nil, nil, nil, "", &archived); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func (v *Archiving) Command() string                  { return v.command }
func (v *Archiving) Reference() repocatalog.Reference { return v.ref }
func (v *Archiving) Archived() bool                   { return v.archived(v.before) }

func (v *Archiving) archived(c repocatalog.Catalog) bool { return c.Entries[v.ref.EntryID].Archived }

// Closes reports whether the command closes a source that is open.
func (v *Archiving) Closes(ref repocatalog.Reference) bool {
	return v.command == RemoveCommand && ref.EntryID == v.ref.EntryID || v.command == CloseCommand && ref == v.ref
}

// Targets describe the entry as it is and as the command wants it.
func (v *Archiving) Targets() (before, after cmdkernel.Target) {
	return sourceTarget(v.before, v.ref, v.command, "registered"), sourceTarget(v.next, v.ref, v.command, "requested")
}

func (v *Archiving) Valid(h Host) error {
	if !v.sameStore(h) || v.store.Snapshot().Revision != v.before.Revision {
		return fmt.Errorf("仓库目录或目标已变化，请重新查询")
	}
	return nil
}

func (v *Archiving) WriteStages() feature.EffectPlan {
	switch v.command {
	case RemoveCommand:
		return removeEntry
	case RestoreCommand:
		return restoreEntry
	default:
		return closeEntry
	}
}

// Save writes the change to the catalog. There is none when the entry is
// already where it should be.
func (v *Archiving) Save() (w Written, archived bool, err error) {
	after, changed, err := v.save()
	if err != nil {
		return Written{}, v.Archived(), err
	}
	w = Written{Wrote: changed, install: func(Host) { v.saved = true }}
	if changed {
		kind, phase := restoredEntry, "restored"
		if v.command == RemoveCommand {
			kind, phase = archivedEntry, "archived"
		}
		w.Effects = []cmdkernel.Effect{{Kind: kind, Before: sourceTarget(v.before, v.ref, v.command, "registered"), After: sourceTarget(after, v.ref, v.command, phase)}}
	}
	return w, v.archived(after), nil
}
