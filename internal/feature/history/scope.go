package history

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"xggit/internal/pagekind"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

type ScopeSummary struct {
	Mode            string   `json:"mode"`
	Included        []string `json:"included"`
	Hidden          []string `json:"hidden"`
	IncludedCount   int      `json:"includedCount"`
	HiddenCount     int      `json:"hiddenCount"`
	IncludedOmitted int      `json:"includedOmitted"`
	HiddenOmitted   int      `json:"hiddenOmitted"`
	Key             string   `json:"key"`
}

var ScopeFact = cmdkernel.NewFactWith(320, "referenceScope", ScopeSummary.clone, ScopeSummary.equal)

func (v ScopeSummary) clone() ScopeSummary {
	v.Included, v.Hidden = slices.Clone(v.Included), slices.Clone(v.Hidden)
	return v
}

func (v ScopeSummary) equal(other ScopeSummary) bool {
	return v.Mode == other.Mode && v.Key == other.Key && v.IncludedCount == other.IncludedCount && v.HiddenCount == other.HiddenCount &&
		v.IncludedOmitted == other.IncludedOmitted && v.HiddenOmitted == other.HiddenOmitted &&
		slices.Equal(v.Included, other.Included) && slices.Equal(v.Hidden, other.Hidden)
}

const summaryLimit = 128
const SummaryBytes = 8 << 10

func SummarizeScope(included, hidden map[string]bool, modes ...string) ScopeSummary {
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
	v := ScopeSummary{Mode: mode, IncludedCount: len(i), HiddenCount: len(h), Key: hex.EncodeToString(hash[:])}
	bounded := func(names []string) []string {
		count, size := 0, 0
		for count < len(names) && count < summaryLimit && size+len(names[count]) <= SummaryBytes {
			size += len(names[count])
			count++
		}
		return slices.Clone(names[:count])
	}
	v.Included, v.Hidden = bounded(i), bounded(h)
	v.IncludedOmitted, v.HiddenOmitted = len(i)-len(v.Included), len(h)-len(v.Hidden)
	return v
}

type ScopeChange struct {
	target           string
	mode             string
	included, hidden map[string]bool
	before, after    ScopeSummary
	conditions       []string
	onlyReferences   bool
}

func (p State) PrepareScope(id string, args ScopeRequest, c Conditions, main bool, keys []string, refs []gitread.Ref) (*ScopeChange, error) {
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
		case target == "all" && main && (p.ReferenceMode() == "selected" || p.IncludedCount()+p.HiddenCountRefs() > 0):
			mode, target = "all", ""
		default:
			return nil, nil
		}
		for _, c := range keys {
			if args.Target == "all" || c == args.Target {
				conditions = append(conditions, c)
			}
		}
	} else if id != "history.scope" {
		return nil, nil
	}
	if !c.Dynamic || c.Restoring {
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
			for _, ref := range refs {
				found = found || ref.Name == target && ref.IsCommit() && refname.IsReference(ref.Kind)
			}
			if !found {
				return nil, fmt.Errorf("引用已不存在或不指向提交，请刷新后重试")
			}
		}
	}
	v := &ScopeChange{target: target, mode: p.ReferenceMode(), included: ActiveFlags(p.included), hidden: ActiveFlags(p.hidden), before: p.Scope(), conditions: conditions}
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
	v.after = SummarizeScope(v.included, v.hidden, v.mode)
	return v, nil
}

func ScopeField(mode, name string) bool {
	if name == "enabled" {
		return mode == "include" || mode == "hide"
	}
	if name == "target" {
		return mode != "all"
	}
	return true
}

// ActiveFlags removes disabled references and keeps the empty set non-nil
// for query checkpoints and inverse identities.
func ActiveFlags(v map[string]bool) map[string]bool {
	m := make(map[string]bool)
	for id, on := range v {
		if on {
			m[id] = true
		}
	}
	return m
}
func (s State) Scope() ScopeSummary { return SummarizeScope(s.included, s.hidden, s.referenceMode) }
func (s State) AppliedScope() *ScopeSummary {
	if s.appliedFilter == nil {
		return nil
	}
	v := SummarizeScope(s.appliedFilter.Included, s.appliedFilter.Hidden, s.appliedFilter.ReferenceMode)
	return &v
}
func (s State) WithScope(v *ScopeChange) State {
	s.included, s.hidden, s.referenceMode = v.included, v.hidden, v.mode
	return s
}
func (v *ScopeChange) Target() string       { return v.target }
func (v *ScopeChange) OnlyReferences() bool { return v.onlyReferences }
func (v *ScopeChange) HasChanges() bool     { return v.before.Key != v.after.Key || len(v.conditions) > 0 }
func (v *ScopeChange) Removed() []string    { return slices.Clone(v.conditions) }
func (v *ScopeChange) Targets(before, after feature.LifecycleSummary) (cmdkernel.Target, cmdkernel.Target) {
	target := func(l feature.LifecycleSummary, s ScopeSummary) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&l), ScopeFact.Of(&s)}, Reference: v.target}
	}
	return target(before, v.before.clone()), target(after, v.after.clone())
}

func NormalizeScope(out map[string]string) {
	if out["enabled"] == "" {
		out["enabled"] = "true"
	}
}

type ReferenceState struct {
	Input         ScopeSummary  `json:"input"`
	Applied       *ScopeSummary `json:"applied,omitempty"`
	HistoryPageID string        `json:"historyPageId"`
	Loading       bool          `json:"loading"`
	Error         string        `json:"error,omitempty"`
}

func (s State) ReferenceState(kind pagekind.Kind, id string, busy bool, err string) *ReferenceState {
	if !s.PageReferences(kind) {
		return nil
	}
	return &ReferenceState{Input: s.Scope(), HistoryPageID: id, Loading: busy, Error: err, Applied: s.AppliedScope()}
}
func ScopeCommand(id string) bool { return id == "history.condition.remove" || id == "history.scope" }
func (s State) PlanScope(id string, args Plan, c Conditions, kind pagekind.Kind, refs []gitread.Ref, text func(string) string) (*ScopeChange, error) {
	if !ScopeCommand(id) {
		return nil, nil
	}
	var keys []string
	if id == "history.condition.remove" {
		keys = s.conditionKeys(kind, text)
	}
	return s.PrepareScope(id, ScopeRequest{Mode: args.Mode, Enabled: args.Enabled, Target: args.Target}, c, kind == pagekind.History, keys, refs)
}

// Refresh runs after publication. The new tips and current edit base are
// sampled at that point so an interrupted Undo cannot leak a transient scope.
func (v *ScopeChange) Refresh(target string, base gitread.Query, kind pagekind.Kind, tips []string, batch int, all bool) (gitread.Query, bool) {
	keys := v.Removed()
	if target == "all" {
		keys = []string{"all"}
	}
	q := WithoutConditions(base, kind == pagekind.File, keys...)
	q.Tips, q.Skip, q.Limit = tips, 0, batch
	return q, !v.OnlyReferences() && all
}
