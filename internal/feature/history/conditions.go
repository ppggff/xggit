package history

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/pagekind"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/searchterm"
)

type Destination struct{ Target, OID, RefKind string }

// Resolve accepts an unresolved spelling for Git, but a supplied revision
// must identify the current target of a known reference.
func (r LocateRequest) Resolve(path, head string, refs []gitread.Ref) (Destination, error) {
	if r.Worktree != "" && r.Worktree != path {
		return Destination{}, fmt.Errorf("工作区已变化，请重新选择")
	}
	target := strings.TrimSpace(r.Target)
	if target == "" || strings.ContainsRune(target, 0) {
		return Destination{}, fmt.Errorf("请输入提交 ID、分支或 tag")
	}
	v := Destination{Target: target}
	if historyread.FixedRevision(target) {
		v.OID = target
	}
	if target == "HEAD" {
		v.OID = head
	}
	for _, ref := range refs {
		if ref.Name == target {
			if !ref.IsCommit() {
				return Destination{}, fmt.Errorf("引用不指向提交，请查看标签详情")
			}
			v.OID, v.RefKind = ref.OID, ref.Kind
			break
		}
	}
	if r.Revision != "" && (!historyread.FixedRevision(r.Revision) || v.OID == "" || r.Revision != v.OID) {
		return Destination{}, fmt.Errorf("引用目标已变化，请重新查询")
	}
	return v, nil
}

// MayLocate keeps explicit search modes out of reference navigation.
// Decide before asking the window for a draft or resolving an owner.
func (p Plan) MayLocate() bool { return p.Mode == "" }

func (p Plan) SearchDestination(draft historyread.Draft) (string, bool) {
	if !p.MayLocate() {
		return "", false
	}
	kind := searchterm.Kind(p.Kind)
	if kind == "" {
		kind = draft.Kind()
	}
	if kind != "提交 ID / 引用" {
		return "", false
	}
	if p.Query != nil {
		return *p.Query, true
	}
	return draft.Text(), true
}

func (c Conditions) CheckConfiguration(id, target string, keys []string) error {
	if !c.History || c.Restoring {
		return fmt.Errorf("当前页面不支持历史筛选")
	}
	if id == "history.condition.remove" && target != "all" && !slices.Contains(keys, target) {
		return fmt.Errorf("筛选条件已变化，请重新选择")
	}
	return nil
}

// FileOptions describes the two coordinated values. Opening a file and
// scheduling the correct reread are the application's responsibility.
func (v FileRequest) FileOptions(c Conditions, selected, only, follow bool) (before, after feature.PresentationSummary, err error) {
	switch {
	case c.Restoring || c.Busy:
		err = fmt.Errorf("请等待读取完成")
	case !c.File:
		err = fmt.Errorf("请先打开文件历史")
	case v.OnlyFile == nil && v.Follow == nil:
		err = fmt.Errorf("请指定文件历史选项")
	case v.OnlyFile != nil && !selected:
		err = fmt.Errorf("请先选择提交")
	}
	if err != nil {
		return
	}
	before = feature.PresentationSummary{Kind: "file-history", OnlyFile: only, Follow: follow}
	after = before
	if v.OnlyFile != nil {
		after.OnlyFile = *v.OnlyFile
	}
	if v.Follow != nil {
		after.Follow = *v.Follow
	}
	return
}

func ReadNotReady() *feature.Rejection {
	return &feature.Rejection{Code: "view_not_ready", Message: ReadingReason}
}

// Only a pending filter may be superseded by another edit.
type Filtering struct {
	Restoring, Busy, Running, Finding, Comparing bool
	Failed, Interrupted, Retry                   bool
}
type FilterStatus struct {
	Failure                   *QueryFailure
	Status, Action            string
	Reading, Editable, Inline bool
}

func (f Filtering) Status() FilterStatus {
	v := FilterStatus{Status: "complete", Inline: f.Running && !f.Finding && !f.Comparing, Reading: f.Restoring || f.Busy, Editable: !f.Restoring && (!f.Busy || f.Running)}
	if f.Busy {
		v.Status = "running"
		if v.Editable {
			v.Action = "cancel"
		}
	} else if f.Failed {
		v.Status = "failed"
		if f.Interrupted {
			v.Status = "canceled"
		}
		if f.Retry {
			v.Action = "retry"
		}
	}
	return v
}

func ConditionBase(applied gitread.Query, running *gitread.Query, follow bool) gitread.Query {
	q := applied
	if running != nil {
		q = running.Clone()
	}
	q.Follow = follow
	if q.Kind == "" {
		q.Kind = "提交"
	}
	return q
}

// LocationProgress describes the independent editor, scan and jump. A
// completed list of matches may still be reading one target's full body.
type LocationProgress struct {
	Enabled, Invalid, Empty, Canceled, Current, HasMatches, Pending, Reading, Indexed bool
	Problem                                                                           string
}
type LocateStatus struct {
	Status, Action, Failure   string
	WaitForHits, ShowProgress bool
}

func (p LocationProgress) Status() LocateStatus {
	v := LocateStatus{}
	switch {
	case !p.Enabled:
		v.Status = "inactive"
	case p.Invalid:
		v.Status = "invalid"
	case p.Empty:
		v.Status = "complete"
	case p.Canceled:
		v.Status = "canceled"
	case !p.Current:
		v.Status = "running"
	case p.Problem != "":
		v.Status, v.Failure = "failed", p.Problem
	case !p.HasMatches || p.Pending:
		v.Status, v.ShowProgress = "running", true
	default:
		v.Status = "complete"
	}
	if !p.Reading {
		switch v.Status {
		case "running":
			v.Action, v.WaitForHits = "cancel", p.Indexed && !p.HasMatches
		case "failed", "canceled":
			v.Action = "retry"
		}
	}
	return v
}
func CheckLocateAction(status, available, action string, reading bool) *feature.Rejection {
	if reading {
		return ReadNotReady()
	}
	if action == "cancel" || action == "retry" {
		if action != available {
			return &feature.Rejection{Code: "invalid_arguments", Message: "定位状态已变化"}
		}
		return nil
	}
	switch status {
	case "inactive":
		return &feature.Rejection{Code: "locate_disabled", Message: "尚未启用定位"}
	case "invalid":
		return &feature.Rejection{Code: "search_invalid", Message: "请先补全定位表达式"}
	case "canceled":
		return &feature.Rejection{Code: "search_canceled", Message: "定位已取消，请重试或修改定位条件"}
	case "failed":
		return &feature.Rejection{Code: "search_failed", Message: "定位失败，请重试或修改定位条件"}
	}
	return nil
}

// CheckEdit guards both keyboard and in-panel filter changes.
func (v FilterStatus) CheckEdit() error {
	if !v.Editable {
		return ReadNotReady()
	}
	return nil
}

// PageConditions derives availability from the last successful traversal
// and the independent edit state. A comparison can display a table without
// becoming a searchable history page.
func (s State) PageConditions(kind pagekind.Kind, comparison, restoring, busy bool, status FilterStatus) Conditions {
	list := kind.Traits().List == pagekind.Commits
	return Conditions{History: list, Table: list || comparison, File: kind == pagekind.File, Search: kind == pagekind.Search, Dynamic: s.PageReferences(kind), Restoring: restoring, Busy: busy, Reading: status.Reading, Editable: status.Editable, More: s.More(), Start: s.Start(), Visible: s.Visible() > 0, Searched: s.Criteria().Text != "" || s.ExactCount() > 0}
}
