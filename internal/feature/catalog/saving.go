package catalog

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

const (
	registeredEntry = "catalog.entry.registered"
	configuredEntry = "catalog.entry.configured"
	orderedEntry    = "catalog.order.applied"
	AddCommand      = "catalog.add"
	EditCommand     = "catalog.edit"
)

// Properties change an entry. Fields that are not its own, such as the path,
// belong to a source and are changed by a Rebinding.
type Properties struct {
	Repository string
	Fields     Fields  // name, group, favorite, git and python
	Alias      *string // for the command line
	Direction  string  // "up" or "down", among the entries that the window lists
	Token      string
}

// Saving adds a repository to the catalog or changes the properties of one.
type Saving struct {
	proposal
	command   string
	fields    Fields
	direction string
	verifies  bool
	ref       repocatalog.Reference // empty for a repository that is not known
	target    repocatalog.Reference // what it comes to
}

// PrepareAdding prepares a repository that has to be read first.
func PrepareAdding(h Host, fields Fields, token string) (*Saving, error) {
	p, err := propose(h, token)
	if err != nil {
		return nil, err
	}
	v := &Saving{proposal: p, command: AddCommand, fields: fields, verifies: true}
	fields.into(&v.candidate)
	v.submission = h.Catalog().submitting(NewEntry, &v.candidate)
	return v, nil
}

// PrepareProperties prepares a change of an entry. Only another program makes it
// necessary to read the repository.
func PrepareProperties(h Host, args Properties) (*Saving, error) {
	p, err := propose(h, args.Token)
	if err != nil {
		return nil, err
	}
	v := &Saving{proposal: p, command: EditCommand, direction: args.Direction}
	f := args.Fields
	v.fields = Fields{Name: f.Name, Group: f.Group, Favorite: f.Favorite, Git: f.Git, Python: f.Python}
	v.verifies = f.Git != nil || f.Python != nil
	ref, _, source, err := v.before.Lookup(args.Repository)
	if err != nil {
		return nil, err
	}
	v.ref, v.target, v.expected, v.location = ref, ref, source.CanonicalIdentity, sourceaccess.Location(v.before, source)
	if args.Alias != nil {
		if v.verifies || v.direction != "" {
			return nil, fmt.Errorf("请单独设置 CLI 别名")
		}
		if err := v.next.SetCLIAlias(ref.EntryID, *args.Alias); err != nil {
			return nil, err
		}
	}
	c := h.Catalog()
	v.candidate = c.Fresh(ref.SourceID)
	v.fields.into(&v.candidate)
	submitted := v.candidate
	if v.verifies {
		// Another program is one of this source alone, not of its profile.
		v.candidate.Execution = ""
	}
	switch {
	case v.direction != "":
		if v.verifies || f.Name != nil || f.Group != nil || f.Favorite != nil {
			return nil, fmt.Errorf("排序与属性编辑请分开提交")
		}
		if v.next, err = repocatalog.PlanVisibleMove(v.before, ref.SourceID, v.direction, c.listed(v.before)); err != nil {
			return nil, err
		}
		v.submission = c.submitting(ref.SourceID, nil)
		return v, nil
	case !v.verifies:
		if _, err := v.next.Manage(ref.SourceID, f.Name, f.Group, f.Favorite, "", nil); err != nil {
			return nil, err
		}
	}
	v.submission = c.submitting(ref.SourceID, &submitted)
	return v, nil
}

// listed are the entries that the window lists.
func (c *Engine) listed(catalog repocatalog.Catalog) []string {
	var ids []string
	for _, entry := range Entries(catalog, c.State.window.Query, c.State.window.Mode) {
		ids = append(ids, entry.ID)
	}
	return ids
}

// namesProgram reports whether the user has chosen how to run Git.
func (f Fields) namesProgram() bool {
	return f.Execution != nil || f.Git != nil || f.Python != nil || f.Adapter != nil
}

// Reach decides what to read. The application's own program is passed in.
func (v *Saving) Reach(application gitread.Executor) error {
	var err error
	if v.location, v.executor, err = v.candidate.Candidate(v.before, application); err != nil || v.command != AddCommand {
		return err
	}
	ref, known := v.before.Resolve(v.location)
	if !known {
		return nil
	}
	entry := v.before.Entries[ref.EntryID]
	if entry.DefaultSourceID != ref.SourceID {
		return fmt.Errorf("来源已登记，请在访问来源中切换")
	}
	source := entry.Sources[ref.SourceID]
	v.ref, v.expected = ref, source.CanonicalIdentity
	// Adding a repository again does not replace its program.
	if !v.fields.namesProgram() {
		v.candidate.Execution = source.ExecutionID
		v.location, v.executor, err = v.candidate.Candidate(v.before, application)
	}
	return err
}

func (v *Saving) Command() string                  { return v.command }
func (v *Saving) Verifies() bool                   { return v.verifies }
func (v *Saving) Reference() repocatalog.Reference { return v.ref }

// Valid reports whether the change can still be saved.
func (v *Saving) Valid(h Host) error {
	if !v.sameStore(h) {
		return fmt.Errorf("仓库目录或保存目标已变化")
	}
	if v.saved {
		return nil
	}
	if v.store.Snapshot().Revision != v.before.Revision {
		return fmt.Errorf("仓库目录已变化，请重新查询")
	}
	if !h.Catalog().holds(v.submission) {
		return fmt.Errorf("原仓库草稿已变化，请重新提交")
	}
	return nil
}

func (v *Saving) Guard(generation uint64) cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "catalog-write:" + v.lane(), Generation: generation}}}
}

// Observed goes on with the repository that was found. Fields that the user did
// not name stay as they are.
func (v *Saving) Observed(r Found) error {
	if !v.verifies {
		return errUnread
	}
	if err := v.found(r); err != nil {
		return err
	}
	adds, next, d := v.command == AddCommand, v.before.Clone(), v.candidate
	existing, known := v.before.Resolve(r.Identity)
	if adds && known && !v.fields.namesProgram() {
		d.Execution = v.before.Entries[existing.EntryID].Sources[existing.SourceID].ExecutionID
	}
	source, err := v.source(d, &next, r)
	if err != nil {
		return err
	}
	ref, err := next.RegisterObserved(source, []string{v.location, r.Location})
	if err != nil {
		return err
	}
	name := v.fields.Name
	if adds && d.Name == "" && (name != nil || !known && v.ref.SourceID == "") {
		name = &r.Name
	}
	var archived *bool
	if adds {
		archived = new(bool)
	}
	if _, err = next.Manage(ref.SourceID, name, v.fields.Group, v.fields.Favorite, source.ExecutionID, archived); err != nil {
		return err
	}
	if !adds {
		if original, ok := next.Resolve(v.ref.SourceID); !ok || original != ref {
			return fmt.Errorf("目录保存目标已被替换")
		}
	}
	v.next, v.target = next, ref
	return nil
}

func (v *Saving) describe(c repocatalog.Catalog, ref repocatalog.Reference, phase string) cmdkernel.Target {
	if _, ok := c.Entries[ref.EntryID].Sources[ref.SourceID]; ok {
		return sourceTarget(c, ref, v.command, phase)
	}
	return entryTarget(feature.DescribeCatalog(c), feature.LifecycleSummary{Operation: v.command, Phase: phase, SourceID: ref.SourceID, Location: v.location, Repository: v.expected})
}

// Target describes the source before it is saved.
func (v *Saving) Target() cmdkernel.Target { return v.describe(v.before, v.ref, "prepared") }

func (v *Saving) WriteStages() feature.EffectPlan {
	if v.command == AddCommand {
		return addEntry
	}
	return editEntry
}

// Save writes the change to the catalog. The draft that the command saves is
// used up.
func (v *Saving) Save(h Host) (Written, error) {
	if v.verifies && v.observed == "" {
		return Written{}, errUnread
	}
	after, changed, err := v.save()
	if err != nil {
		return Written{}, err
	}
	w := Written{Wrote: changed}
	if changed {
		kind := configuredEntry
		switch {
		case v.command == AddCommand:
			kind = registeredEntry
		case v.direction != "":
			kind = orderedEntry
		}
		w.Effects = []cmdkernel.Effect{{Kind: kind, Before: v.describe(v.before, v.ref, "registered"), After: v.describe(after, v.target, "saved")}}
	}
	settled := h.Catalog().afterSave(v.submission, v.target.SourceID)
	w.Effects = append(w.Effects, settled.Effects()...)
	w.install = func(h Host) {
		v.saved, v.ref = true, v.target
		settled.Install(h)
	}
	return w, nil
}
