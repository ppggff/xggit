package app

import (
	"fmt"
	"strconv"

	"xggit/internal/gitread"
)

var stashPartNames = []string{"all", "staged", "unstaged", "untracked"}

type commandKernelReadingConfiguration struct {
	Comparison gitread.Comparison `json:"comparison"`
	Scope      string             `json:"scope,omitempty"`
	Part       int                `json:"stashPart"`
	Parent     int                `json:"parent"`
	Order      string             `json:"order,omitempty"`
}

func readingConfiguration(p *page) commandKernelReadingConfiguration {
	return commandKernelReadingConfiguration{Comparison: p.comparison, Scope: p.scope, Part: p.stashPart, Parent: p.parent + 1, Order: p.query.Order}
}

type UIComparisonOptions struct {
	Metadata        bool                   `json:"metadata,omitempty"`
	InspectedCommit string                 `json:"inspectedCommit,omitempty"`
	SwapAvailable   bool                   `json:"swapAvailable"`
	Parent          int                    `json:"parent"` // one based, zero when inapplicable
	ParentCount     int                    `json:"parentCount"`
	Part            string                 `json:"part,omitempty"`
	Parts           []string               `json:"parts,omitempty"`
	Endpoints       []UIComparisonEndpoint `json:"endpoints,omitempty"`
	OnlyItems       bool                   `json:"onlyItems,omitempty"`
	History         *UIComparisonHistory   `json:"history,omitempty"`
}

type UIComparisonEndpoint struct {
	Side    string `json:"side"`
	OID     string `json:"oid"`
	Subject string `json:"subject,omitempty"`
}

func comparisonOptions(p *page) *UIComparisonOptions {
	if !readingPage(p) {
		return nil
	}
	v := &UIComparisonOptions{SwapAvailable: comparisonSwapDisabled(p) == ""}
	if pair, commits, paired := p.comparisonListPair(); paired {
		v.Endpoints = []UIComparisonEndpoint{{Side: "old", OID: pair.Old, Subject: commits[0].Subject()}, {Side: "new", OID: pair.New, Subject: commits[1].Subject()}}
		if p.comparisonInspection != nil {
			v.InspectedCommit = p.commit.OID
			v.SwapAvailable = false
		}
		v.Metadata = p.comparisonMetadata
		v.OnlyItems = p.comparisonOnly
		v.History = p.comparisonHistoryObservation()
	}
	if len(p.stashParts) > 0 {
		v.Parts = append([]string(nil), stashPartNames[:min(len(stashPartNames), len(p.stashParts))]...)
		if p.stashPart >= 0 && p.stashPart < len(v.Parts) {
			v.Part = v.Parts[p.stashPart]
		}
	} else if len(p.commit.Parents) > 1 && p.selected.Len() != 2 && (p.kind != "compare" || p.comparisonInspection != nil) {
		v.Parent, v.ParentCount = p.parent+1, len(p.commit.Parents)
	}
	return v
}

func validateReadingConfiguration(id string, args uiCommandArgs, s *session, p *page) error {
	switch id {
	case "comparison.swap":
		if reason := comparisonSwapDisabled(p); reason != "" {
			return fmt.Errorf("%s", reason)
		}
	case "history.order", "history.condition.remove":
		if !hasHistory(p) || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil {
			return fmt.Errorf("当前页面不支持历史筛选")
		}
		if id == "history.condition.remove" && args.Target != "all" {
			for _, c := range historyConditions(s, p) {
				if c.key == args.Target {
					return nil
				}
			}
			return fmt.Errorf("筛选条件已变化，请重新选择")
		}
	case "comparison.configure":
		if reason := readingPageDisabled(p, id); reason != "" {
			return fmt.Errorf("%s", reason)
		}
		if args.Scope == "" && args.Part == "" && args.Parent == "" && args.IgnoreSpace == nil {
			return fmt.Errorf("请至少指定一项比较设置")
		}
		if args.Scope != "" && p.kind != "working" {
			return fmt.Errorf("范围只适用于工作区页面")
		}
		if args.Part != "" {
			found := false
			for i, part := range stashPartNames {
				found = found || part == args.Part && i < len(p.stashParts)
			}
			if p.kind != "stash" || !found {
				return fmt.Errorf("当前 Stash 没有此分段")
			}
		}
		if args.Parent != "" {
			n, err := strconv.Atoi(args.Parent)
			if err != nil || n < 1 || n > len(p.commit.Parents) || len(p.commit.Parents) < 2 || p.kind == "compare" && p.comparisonInspection == nil || p.kind == "stash" || p.selected.Len() == 2 {
				return fmt.Errorf("请选择有效的父版本序号")
			}
		}
	}
	return nil
}

func (a *App) applyReadingConfiguration(v *readLifecycleIntent) error {
	s, p, args := v.owner, v.origin, v.args
	if v.id == "comparison.swap" {
		if err := validateReadingConfiguration(v.id, args, s, p); err != nil {
			return err
		}
		if v.swap == nil || v.swap.Comparison != p.comparison || !v.originGuard.matches(a.liveOpenPageGuard(s, p)) {
			return fmt.Errorf("比较目标已变化，请重新选择")
		}
	}
	before, after := a.lifecycleValue(s, p, p.repo, "reading"), a.lifecycleValue(s, p, p.repo, "configured")
	old, next := readingConfiguration(p), readingConfiguration(p)
	if v.id == "comparison.swap" {
		next.Comparison.Old, next.Comparison.New = old.Comparison.New, old.Comparison.Old
	}
	if v.id == "history.order" {
		next.Order = args.Sort
	}
	if v.id == "comparison.configure" {
		if args.Scope != "" {
			next.Comparison.Old, next.Comparison.New = "", ""
			next.Scope, next.Comparison.Scope = args.Scope, args.Scope
			if args.Scope == "untracked" || args.Scope == "conflicts" {
				next.Comparison.Scope = "unstaged"
			}
		}
		if args.Part != "" {
			for i, name := range stashPartNames {
				if args.Part == name {
					next.Part, next.Comparison = i, p.stashParts[i]
					next.Comparison.IgnoreSpace = old.Comparison.IgnoreSpace
				}
			}
		}
		if args.Parent != "" {
			next.Parent, _ = strconv.Atoi(args.Parent)
			next.Comparison.Old, next.Comparison.New = p.commit.Parents[next.Parent-1], p.commit.OID
		}
		if args.IgnoreSpace != nil {
			next.Comparison.IgnoreSpace = *args.IgnoreSpace
		}
	}
	if !a.publishReadLifecycle(a.commands.active, "reading.configuration.applied", before, after, func() {
		switch v.id {
		case "history.order":
			p.query.Order = next.Order
		case "history.condition.remove":
			if args.Target == "all" {
				for _, c := range historyConditions(s, p) {
					removeHistoryCondition(s, p, c.key)
				}
			} else {
				removeHistoryCondition(s, p, args.Target)
			}
		case "comparison.configure", "comparison.swap":
			if v.id == "comparison.swap" && p.explicitCommitComparison() || p.kind == "working" && old.Scope != next.Scope {
				p.selectionPending = true
			}
			p.configureReading(next, v.id == "comparison.swap")
			p.stashPart, p.parent = next.Part, next.Parent-1
			p.pendingDetailMode = nil
			p.restoreFile, p.restoreReading = p.currentPath, nil
		}
	}, old, next) {
		return nil
	}
	if v.id == "comparison.configure" || v.id == "comparison.swap" {
		a.readCommandDetail(a.commands.active, p)
	} else if v.id == "history.order" {
		q := cloneUIQuery(p.query)
		q.Skip, q.Limit = 0, a.historyBatchSize()
		if p.dynamicReferences() {
			q.Tips = s.tips(p)
		}
		a.historyMode(s, p, false, a.prefs.HistoryBatch == 0, q)
	} else {
		a.history(s, p, false)
	}
	return nil
}

func comparisonSwapDisabled(p *page) string {
	if p.comparisonInspection != nil {
		return "请先返回比较"
	}
	if reason := readingPageDisabled(p, "comparison.swap"); reason != "" {
		return reason
	}
	if p.comparison.Scope != "" || p.comparison.Old == "" || p.comparison.New == "" || p.comparison.Old == p.repo.EmptyTree || p.comparison.New == p.repo.EmptyTree {
		return "请选择两个可比较的提交版本"
	}
	return ""
}

// Preserve the old clear-history action: it does not remove reference scope.
func clearHistoryInputs(p *page) {
	p.queryKind, p.queryText, p.searchRegexp = "提交", "", false
	p.historyFilters, p.filterDraft = nil, gitread.HistoryFilter{}
	p.queryPath, p.since, p.until = "", "", ""
}
