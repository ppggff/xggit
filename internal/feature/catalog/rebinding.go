package catalog

import (
	"errors"
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

const (
	ConfigureSourceCommand = "repo.source.configure"
	SelectSourceCommand    = "repo.source.select"
)

// Rebinding makes an entry open another source, which may be one that it has or
// one that the user describes.
type Rebinding struct {
	proposal
	command string
	fields  Fields
	base    repocatalog.Reference // that the entry opened before
	target  repocatalog.Reference // empty until the new one is known
	choice  string                // what was saved
}

// PrepareConfigured prepares the source that the user describes, starting from
// the one that the entry has.
func PrepareConfigured(h Host, repository string, fields Fields, token string) (*Rebinding, error) {
	v, err := rebind(h, ConfigureSourceCommand, repository, token)
	if err != nil {
		return nil, err
	}
	v.fields = fields
	d := h.Catalog().Fresh(v.base.SourceID)
	d.changeKind(fields.Kind)
	fields.into(&d)
	// A program or an address of its own replaces that of a shared profile,
	// unless the user chose a profile in the same change.
	if fields.Execution == nil && fields.namesProgram() {
		d.Execution = ""
	}
	if fields.Connection == nil && (fields.Host != nil || fields.User != nil || fields.Port != nil) {
		d.Connection = ""
	}
	v.candidate = d
	v.submission = h.Catalog().submitting(v.base.SourceID, &v.candidate)
	return v, nil
}

// PrepareSelected prepares another source that the entry has.
func PrepareSelected(h Host, repository, source, token string) (*Rebinding, error) {
	v, err := rebind(h, SelectSourceCommand, repository, token)
	if err != nil {
		return nil, err
	}
	s, ok := v.before.Entries[v.base.EntryID].Sources[source]
	if !ok {
		return nil, fmt.Errorf("来源不属于此仓库")
	}
	v.target, v.expected = repocatalog.Reference{EntryID: v.base.EntryID, SourceID: s.ID}, s.CanonicalIdentity
	v.candidate = h.Catalog().Fresh(s.ID)
	v.submission = h.Catalog().submitting(v.base.SourceID, nil)
	return v, nil
}

func rebind(h Host, command, repository, token string) (*Rebinding, error) {
	p, err := propose(h, token)
	if err != nil {
		return nil, err
	}
	v := &Rebinding{proposal: p, command: command}
	v.base, _, _, err = v.before.Lookup(repository)
	return v, err
}

// Reopen reads the source where it was last read, which can be another worktree
// of the same repository.
func (v *Rebinding) Reopen(path string) { v.candidate.Path = path }

// Reach decides what to read. The application's own program is passed in.
func (v *Rebinding) Reach(application gitread.Executor) error {
	var err error
	if v.location, v.executor, err = v.candidate.Candidate(v.before, application); err != nil {
		return err
	}
	if ref, ok := v.before.Resolve(v.location); ok {
		if ref.EntryID != v.base.EntryID {
			return fmt.Errorf("目标已由其他仓库条目管理")
		}
		v.target, v.expected = ref, v.before.Entries[ref.EntryID].Sources[ref.SourceID].CanonicalIdentity
	}
	return nil
}

func (*Rebinding) WriteStages() feature.EffectPlan    { return bindEntry }
func (v *Rebinding) Command() string                  { return v.command }
func (v *Rebinding) Base() repocatalog.Reference      { return v.base }
func (v *Rebinding) Reference() repocatalog.Reference { return v.target }
func (v *Rebinding) Archived() bool                   { return v.before.Entries[v.base.EntryID].Archived }
func (v *Rebinding) Target() cmdkernel.Target {
	return sourceTarget(v.before, v.base, v.command, "prepared")
}

// Settled is what the window comes to once the pages of the source are there.
func (v *Rebinding) Settled(h Host) Settled {
	return h.Catalog().afterMove(v.submission, v.base.EntryID, v.target.SourceID)
}

// Valid reports whether the change can still be saved, or whether the entry
// still opens what was saved.
func (v *Rebinding) Valid(h Host) error {
	if !v.sameStore(h) {
		return fmt.Errorf("来源目录或存储已变化")
	}
	if v.saved {
		if v.choice == "" || choice(v.store.Snapshot(), v.target) != v.choice {
			return fmt.Errorf("已保存的来源选择已变化")
		}
		return nil
	}
	if v.store.Snapshot().Revision != v.before.Revision {
		return fmt.Errorf("来源目录已变化，请重新查询")
	}
	if !h.Catalog().holds(v.submission) {
		return fmt.Errorf("原来源管理会话或草稿已变化")
	}
	return nil
}

func (v *Rebinding) Guard(generation uint64) cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: fmt.Sprintf("catalog-source:%s:%d", v.base.EntryID, v.before.Revision), Generation: generation}}}
}

// Observed goes on with the repository that was found, and returns the source
// that the entry will open.
func (v *Rebinding) Observed(r Found) (repocatalog.Reference, error) {
	none := repocatalog.Reference{}
	if err := v.found(r); err != nil {
		return none, err
	}
	next := v.before.Clone()
	source, err := v.source(v.candidate, &next, r)
	if err != nil {
		return none, err
	}
	ref, err := next.BindSource(v.base.SourceID, source, []string{v.location, r.Location})
	if err != nil {
		return none, err
	}
	if v.command == ConfigureSourceCommand {
		if _, err := next.Manage(ref.SourceID, v.fields.Name, v.fields.Group, v.fields.Favorite, "", nil); err != nil {
			return none, err
		}
	}
	if ref.EntryID != v.base.EntryID || choice(next, ref) == "" {
		return none, errors.New("来源绑定缺少确切验证及选择合同")
	}
	v.next, v.target = next, ref
	return ref, nil
}

// Save writes the change to the catalog. The window follows with Settled, once
// the pages of the source are there.
func (v *Rebinding) Save() (Written, error) {
	if v.observed == "" {
		return Written{}, errUnread
	}
	after, changed, err := v.save()
	if err != nil {
		return Written{}, err
	}
	w := Written{Wrote: changed, install: func(Host) { v.saved, v.choice = true, choice(after, v.target) }}
	if changed {
		w.Effects = []cmdkernel.Effect{{Kind: "catalog.source.bound", Before: sourceTarget(v.before, v.base, v.command, "registered"), After: sourceTarget(after, v.target, v.command, "saved")}}
	}
	return w, nil
}

// choice changes with the source that an entry opens and with its profiles. It
// is empty when the entry opens another one.
func choice(c repocatalog.Catalog, ref repocatalog.Reference) string {
	entry, ok := c.Entries[ref.EntryID]
	source, has := entry.Sources[ref.SourceID]
	if !ok || !has || entry.DefaultSourceID != ref.SourceID {
		return ""
	}
	execution, ok := c.Executions[source.ExecutionID]
	if !ok {
		return ""
	}
	var connection repocatalog.ConnectionProfile
	if source.SSH != nil {
		if connection, ok = c.Connections[source.SSH.ConnectionID]; !ok {
			return ""
		}
	}
	return cmdkernel.Key(struct {
		Source     repocatalog.Source
		Execution  repocatalog.ExecutionProfile
		Connection repocatalog.ConnectionProfile
		Archived   bool
	}{source, execution, connection, entry.Archived})
}
