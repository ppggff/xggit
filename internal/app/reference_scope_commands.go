package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

type referenceScopeSummary struct {
	Mode            string   `json:"mode"`
	Included        []string `json:"included"`
	Hidden          []string `json:"hidden"`
	IncludedCount   int      `json:"includedCount"`
	HiddenCount     int      `json:"hiddenCount"`
	IncludedOmitted int      `json:"includedOmitted"`
	HiddenOmitted   int      `json:"hiddenOmitted"`
	Key             string   `json:"key"`
}

var referenceScopeFact = cmdkernel.NewFactWith(320, "referenceScope", referenceScopeSummary.clone, referenceScopeSummary.equal)

func (v referenceScopeSummary) clone() referenceScopeSummary {
	v.Included, v.Hidden = slices.Clone(v.Included), slices.Clone(v.Hidden)
	return v
}

func (v referenceScopeSummary) equal(other referenceScopeSummary) bool {
	return v.Mode == other.Mode && v.Key == other.Key && v.IncludedCount == other.IncludedCount && v.HiddenCount == other.HiddenCount &&
		v.IncludedOmitted == other.IncludedOmitted && v.HiddenOmitted == other.HiddenOmitted &&
		slices.Equal(v.Included, other.Included) && slices.Equal(v.Hidden, other.Hidden)
}

const referenceScopeSummaryLimit = 128
const referenceScopeSummaryBytes = 8 << 10

func referenceScopeValue(included, hidden map[string]bool, modes ...string) referenceScopeSummary {
	keys := func(values map[string]bool) []string {
		out := []string{}
		for name, enabled := range values {
			if enabled {
				out = append(out, name)
			}
		}
		sort.Strings(out)
		return out
	}
	mode := "all"
	if len(included) > 0 {
		mode = "selected"
	}
	if len(modes) > 0 {
		mode = modes[0]
	}
	i, h := keys(included), keys(hidden)
	data, _ := json.Marshal([]any{mode, i, h})
	hash := sha256.Sum256(data)
	v := referenceScopeSummary{Mode: mode, IncludedCount: len(i), HiddenCount: len(h), Key: hex.EncodeToString(hash[:])}
	bounded := func(names []string) []string {
		count, size := 0, 0
		for count < len(names) && count < referenceScopeSummaryLimit && size+len(names[count]) <= referenceScopeSummaryBytes {
			size += len(names[count])
			count++
		}
		return slices.Clone(names[:count])
	}
	v.Included, v.Hidden = bounded(i), bounded(h)
	v.IncludedOmitted, v.HiddenOmitted = len(i)-len(v.Included), len(h)-len(v.Hidden)
	return v
}

type UIReferenceScopeState struct {
	Input         referenceScopeSummary  `json:"input"`
	Applied       *referenceScopeSummary `json:"applied,omitempty"`
	HistoryPageID string                 `json:"historyPageId"`
	Loading       bool                   `json:"loading"`
	Error         string                 `json:"error,omitempty"`
}

func referenceScopeState(s *session) *UIReferenceScopeState {
	return pageReferenceScopeState(s.current())
}
func pageReferenceScopeState(p *page) *UIReferenceScopeState {
	if p == nil || !p.dynamicReferences() {
		return nil
	}
	v := &UIReferenceScopeState{Input: pageReferenceScopeValue(p), HistoryPageID: p.id, Loading: p.primaryJob.Busy, Error: p.primaryJob.Err}
	if p.appliedFilter != nil {
		scope := p.appliedHistoryRange()
		applied := referenceScopeValue(scope.included, scope.hidden, scope.mode)
		v.Applied = &applied
	}
	return v
}

type referenceScopeIntent struct {
	target           string
	mode             string
	included, hidden map[string]bool
	before, after    referenceScopeSummary
	conditions       []string
	onlyReferences   bool
}

func prepareReferenceScope(id string, args cmdexec.Args, s *session, p *page) (*referenceScopeIntent, error) {
	mode, target, enabled := args.Mode, args.Target, true
	if args.Enabled != nil {
		enabled = *args.Enabled
	}
	var conditions []string
	if id == "history.condition.remove" {
		switch {
		case strings.HasPrefix(target, "include:"):
			mode, target, enabled = "include", strings.TrimPrefix(target, "include:"), false
		case strings.HasPrefix(target, "hide:"):
			mode, target, enabled = "hide", strings.TrimPrefix(target, "hide:"), false
		case target == "all" && p.kind == pagekind.History && (p.referenceMode == "selected" || len(p.included)+len(p.hidden) > 0):
			mode, target = "all", ""
		default:
			return nil, nil
		}
		for _, c := range historyConditions(s, p) {
			if args.Target == "all" || c.key == args.Target {
				conditions = append(conditions, c.key)
			}
		}
	} else if id != "history.scope" {
		return nil, nil
	}
	if !p.dynamicReferences() || p.restoreUnfinished() {
		return nil, fmt.Errorf("此页面没有可编辑的引用范围，或仍在恢复")
	}
	if args.Enabled != nil && mode != "include" && mode != "hide" {
		return nil, fmt.Errorf("enabled 仅适用于 include 或 hide")
	}
	if mode == "all" {
		if target != "" {
			return nil, fmt.Errorf("恢复全部引用不接受 target")
		}
	} else {
		if !strings.HasPrefix(target, "refs/") {
			return nil, fmt.Errorf("请提供完整引用名称")
		}
		// Removing a stale saved name is safe without probing Git. Enabling
		// or restoring scope requires a currently known commit reference.
		if enabled || mode == "only" || mode == "restore" {
			found := false
			for _, ref := range s.refs {
				found = found || ref.Name == target && ref.IsCommit() && refname.IsReference(ref.Kind)
			}
			if !found {
				return nil, fmt.Errorf("引用已不存在或不指向提交，请刷新后重试")
			}
		}
	}
	v := &referenceScopeIntent{target: target, mode: p.referenceMode, included: cloneFlags(p.included), hidden: cloneFlags(p.hidden), before: pageReferenceScopeValue(p), conditions: conditions}
	v.onlyReferences = true
	for _, key := range conditions {
		v.onlyReferences = v.onlyReferences && (strings.HasPrefix(key, "include:") || strings.HasPrefix(key, "hide:"))
	}
	switch mode {
	case "all":
		v.mode = "all"
		v.included, v.hidden = map[string]bool{}, map[string]bool{}
	case "only":
		v.mode = "selected"
		v.included = map[string]bool{target: true}
		delete(v.hidden, target)
	case "include":
		v.mode = "selected"
		if enabled {
			v.included[target] = true
			delete(v.hidden, target)
		} else {
			delete(v.included, target)
		}
	case "hide":
		if enabled {
			v.hidden[target] = true
			delete(v.included, target)
		} else {
			delete(v.hidden, target)
		}
	case "restore":
		delete(v.hidden, target)
		if v.mode == "selected" {
			v.included[target] = true
		}
	default:
		return nil, fmt.Errorf("未知引用范围操作")
	}
	// Removing the last positive branch constraint restores the unrestricted
	// reference set. Remaining exclusions and text/path filters still apply.
	if v.mode == "selected" && len(v.included) == 0 {
		v.mode = "all"
	}
	v.after = referenceScopeValue(v.included, v.hidden, v.mode)
	return v, nil
}

func (a *App) applyReferenceScope(v *readLifecycleIntent) error {
	s, p := v.owner, v.origin
	// Admission steering may have canceled an Undo and restored its pre-state.
	// Resolve the transform from that real pre-state, not its transient input.
	scope, err := prepareReferenceScope(v.id, v.args, s, p)
	if err != nil {
		return err
	}
	v.referenceScope = scope
	if scope == nil {
		// Canceling an Undo can remove the last reference condition. An all
		// action still clears any remaining text/path conditions normally.
		a.applyHistoryConfiguration(v)
		return nil
	}
	changed := scope.before.Key != scope.after.Key || len(scope.conditions) > 0
	if !changed {
		return nil
	}
	if a.foregroundPage(s, p) {
		s.locateJob.Stop()
		s.workJob.Stop()
	}
	before, after := a.lifecycleValue(s, p, p.repo, "reading"), a.lifecycleValue(s, p, p.repo, "scope-applied")
	b := cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before), referenceScopeFact.Of(&scope.before)}, Reference: scope.target}
	z := cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after), referenceScopeFact.Of(&scope.after)}, Reference: scope.target}
	if !a.publishReadModel(a.commands.active, "history.scope.applied", b, z, func() {
		p.included, p.hidden = scope.included, scope.hidden
		p.referenceMode = scope.mode
	}) {
		return nil
	}
	if changed {
		keys := scope.conditions
		if v.args.Target == "all" {
			keys = []string{"all"}
		}
		q := withoutHistoryConditions(p, p.conditionBase(), keys...)
		q.Tips, q.Skip, q.Limit = s.tips(p), 0, a.historyBatchSize()
		// Removing mixed reference/text/path conditions retains the existing
		// whole-filter action and Undo semantics.
		a.historyMode(s, p, false, !scope.onlyReferences && a.prefs.HistoryBatch == 0, q)
	}
	return nil
}

func referenceScopeFormField(mode, name string) bool {
	if name == "enabled" {
		return mode == "include" || mode == "hide"
	}
	if name == "target" {
		return mode != "all"
	}
	return true
}
