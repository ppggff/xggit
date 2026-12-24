package app

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"xggit/internal/connectionform"
	"xggit/internal/repocatalog"
)

func (a *App) catalogPanelSnapshot() catalogPanelState {
	p := a.catalog.panel
	p.interactionError = ""
	p.interactionRequest = ""
	reading := a.catalogReadingValue()
	p.Position = reading.Position
	p.ScrollX, p.ScrollY = reading.X, reading.Y
	p.ProfileDrafts = map[string]*connectionform.Draft{}
	for key, d := range a.catalog.panel.ProfileDrafts {
		if d != nil {
			copy := *d
			p.ProfileDrafts[key] = &copy
		}
	}
	p.Drafts = map[string]*catalogDraft{}
	for key, d := range a.catalog.panel.Drafts {
		if d != nil {
			copy := *d
			p.Drafts[key] = &copy
		}
	}
	return p
}
func (a *App) catalogPrepareRestore() {
	if a.catalog.store == nil {
		return
	}
	c := a.catalog.store.Snapshot()
	resolve := func(saved savedSession) (repocatalog.Reference, bool) {
		ref, ok := c.Resolve(saved.SourceID)
		if !ok {
			ref, ok = c.Resolve(saved.Path)
		}
		return ref, ok
	}
	preferred := map[string]savedSession{}
	for _, saved := range a.prefs.OpenSessions {
		if ref, ok := resolve(saved); ok && c.Entries[ref.EntryID].DefaultSourceID == ref.SourceID {
			if prior, exists := preferred[ref.EntryID]; !exists || len(saved.Pages) > len(prior.Pages) {
				preferred[ref.EntryID] = saved
			}
		}
	}
	var sessions []savedSession
	seen := map[string]bool{}
	remember := func(ref repocatalog.Reference, saved savedSession) {
		if a.catalog.readings == nil {
			a.catalog.readings = map[string]savedSession{}
		}
		saved.EntryID, saved.SourceID = ref.EntryID, ref.SourceID
		a.catalog.readings[catalogSessionKey(ref)] = saved
	}
	for _, saved := range a.prefs.OpenSessions {
		ref, ok := resolve(saved)
		if ok {
			entry := c.Entries[ref.EntryID]
			if entry.Archived {
				remember(ref, saved)
				continue
			}
			if ref.SourceID != entry.DefaultSourceID {
				remember(ref, saved)
				selected := repocatalog.Reference{EntryID: entry.ID, SourceID: entry.DefaultSourceID}
				replacement, found := preferred[entry.ID]
				if !found {
					replacement, found = a.catalogReading(selected)
				}
				if !found {
					replacement = savedSession{Path: catalogSourceLocation(c, entry.Sources[entry.DefaultSourceID]), EntryID: selected.EntryID, SourceID: selected.SourceID}
				}
				if a.prefs.ActiveRepo == saved.Path {
					a.prefs.ActiveRepo = replacement.Path
				}
				saved = replacement
			}
			if seen[entry.ID] {
				continue
			}
			seen[entry.ID] = true
		}
		sessions = append(sessions, saved)
	}
	a.prefs.OpenSessions = sessions
}
func (a *App) savedCatalogSources() []string {
	keys := make([]string, 0, len(a.catalog.readings))
	for key := range a.catalog.readings {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
func (a *App) backupWorkspaceSchema() error {
	w := a.resume
	if w == nil || len(w.legacySchema) == 0 {
		return nil
	}
	dir := filepath.Join(workspacePath(), "schema-backups")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	name := filepath.Join(dir, fmt.Sprintf("session-v1-%x.json", sha256.Sum256(w.legacySchema)))
	if data, err := os.ReadFile(name); err == nil {
		if !bytes.Equal(data, w.legacySchema) {
			return fmt.Errorf("会话版本备份不匹配")
		}
		w.legacySchema = nil
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(dir, ".session-migration-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(w.legacySchema)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(f.Name(), name)
	}
	if err == nil {
		w.legacySchema = nil
	}
	return err
}

func (a *App) catalogRefForSession(s *session) (repocatalog.Reference, bool) {
	if a.catalog.store == nil {
		return repocatalog.Reference{}, false
	}
	keys := make([]string, 0, 3)
	if s.unavailable != nil && s.unavailable.SourceID != "" {
		keys = append(keys, s.unavailable.SourceID)
	}
	if s.repo != nil {
		keys = append(keys, s.repo.Identity(), s.repo.Location())
	}
	return a.catalog.store.ResolveFirst(keys...)
}

// Install saved panel data independently of user intent. Alias/input-key
// normalization happens once here, never as a side effect of painting/querying.
func (a *App) installCatalogPanelSnapshot(saved catalogPanelState) {
	if a.catalog.fromPanel && a.catalog.job.Busy {
		a.catalog.job.Stop()
	}
	saved.Drafts = cloneCatalogDrafts(saved.Drafts)
	saved.ProfileDrafts = cloneProfileDrafts(saved.ProfileDrafts)
	saved.interactionError = ""
	saved.interactionRequest = ""
	a.catalog.readingVersion++
	a.catalog.panel = saved
	// Only the selected alias owns the currently visible draft/input identity.
	// Unselected aliases retain their raw data until explicitly selected; merging
	// them first could replace the selected draft with an arbitrary map entry.
	a.catalog.panel.Selected = a.catalogDraftKey(saved.Selected)
	for key, d := range a.catalog.panel.Drafts {
		if d != nil {
			d.Baseline = normalizeCatalogBaseline(d.Baseline)
			if d.Baseline == "" && key != "new" {
				d.Baseline = catalogTargetKey(a.initialCatalogDraft(key))
			}
		}
	}

	a.catalog.inputSession++
	a.catalog.panelEpoch++
}
